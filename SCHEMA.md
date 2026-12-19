# SQLite database schema and views

The database is created automatically at startup. `HEATPUMP_DB` selects its path; the default is `heatpump.sqlite3`. SQLite runs in WAL mode, with foreign keys enabled, a 5-second busy timeout and one open connection. Timestamps are stored as UTC ISO-8601 text (RFC3339/RFC3339Nano).

## Database relationship diagram

This diagram distinguishes the one enforced foreign-key relationship from logical associations maintained by application code. The telemetry views are projections over the cycle and raw-register tables; they do not store duplicate telemetry.

```mermaid
erDiagram
    poll_cycles ||--o{ register_samples : "ON DELETE CASCADE"

    poll_cycles {
        INTEGER cycle_id PK
        TEXT timestamp_utc
        INTEGER complete
    }
    register_samples {
        INTEGER cycle_id PK,FK
        INTEGER address PK
        INTEGER raw_value
    }
    modbus_frames {
        INTEGER frame_id PK
        TEXT observed_at_utc
        INTEGER slave_id
        INTEGER function_code
        TEXT direction
        BLOB raw_frame
    }
    historical_errors {
        INTEGER event_id PK
        TEXT recorded_at_utc
        INTEGER selector
        INTEGER record_index
        INTEGER error_code
        TEXT event_timestamp_utc
        TEXT raw_words
    }
    active_error_events {
        INTEGER event_id PK
        INTEGER slot
        INTEGER error_code
        TEXT first_seen_utc
        TEXT last_seen_utc
        TEXT cleared_utc
        INTEGER occurrence_count
    }
    active_error_samples {
        INTEGER sample_id PK
        TEXT timestamp_utc
        INTEGER slot
        INTEGER error_code
        TEXT transition
    }
    notification_outbox {
        INTEGER notification_id PK
        TEXT created_at_utc
        INTEGER slot
        INTEGER error_code
        TEXT event_type
        TEXT error_timestamp_utc
        TEXT sent_at_utc
    }
```

**Important:** only `register_samples.cycle_id` has a declared foreign key, to `poll_cycles.cycle_id`, with cascade deletion. `modbus_frames` are correlated to cycles by observation timestamp in the cleanup logic, not by a declared foreign key. Error events, transition samples, historical records, and outbox notifications are independent durable records; their association is by slot, code, and timestamps rather than enforced foreign keys.

```mermaid
flowchart TB
    PC[poll_cycles] --> RS[register_samples]
    PC --> VT[v_heatpump_telemetry]
    RS --> VT
    VT --> V1[v_heatpump_temperatures]
    VT --> V2[v_heatpump_pressures]
    PC --> V3[v_heatpump_electrical]
    RS --> V3
    PC --> V4[v_heatpump_outputs]
    RS --> V4
    PC --> V5[v_heatpump_status]
    RS --> V5
    PC --> V6[v_heatpump_active_errors]
    RS --> V6
    HE[historical_errors] --> VE[v_heatpump_errors]
    RS --> VU[v_heatpump_unknown_registers]
    PC --> VU
    AE[active_error_events] -. logical error lifecycle .- AS[active_error_samples]
    AE -. raised or cleared transition .- NO[notification_outbox]
```


## Tables

### `poll_cycles`

One row per complete decoded polling cycle.

| Column | Meaning |
|---|---|
| `cycle_id` | Integer primary key. |
| `timestamp_utc` | UTC timestamp of cycle completion. |
| `complete` | `1` for the complete cycles currently recorded. |

Index: `ix_poll_cycles_time(timestamp_utc)`.

### `register_samples`

All raw unsigned 16-bit register values received for a completed polling cycle. This includes every address in the decoded blocks, unknown registers, and all values (including zero) from active-error registers 970–974. Primary key `(cycle_id,address)`; `cycle_id` references `poll_cycles` with cascade delete. This is the authoritative per-cycle register history.

| Column | Meaning |
|---|---|
| `cycle_id` | Parent polling cycle. |
| `address` | Actual Modbus register address. |
| `raw_value` | Raw unsigned 16-bit value (0–65535). |

### `modbus_frames`

Captured Modbus RTU frames reconstructed from the TCP stream.

| Column | Meaning |
|---|---|
| `frame_id` | Integer primary key. |
| `observed_at_utc` | UTC observation timestamp. |
| `slave_id` | Modbus slave address. |
| `function_code` | Function code. |
| `direction` | `request`, `response`, `write_or_echo`, or `observed`. |
| `start_address` | Decoded starting register, where applicable. |
| `register_count` | Decoded register count, where applicable. |
| `crc_valid` | Always 1; invalid frames are rejected by the parser. |
| `raw_frame` | Original frame bytes. |

Index: `ix_modbus_frames_time(observed_at_utc)`.

### `historical_errors`

Decoded five-word records returned from register 980. `event_timestamp_utc` is the timestamp encoded by the heat pump; `recorded_at_utc` is when this monitor received the record. The current MQTT error model does not expose a selector. The legacy selector columns remain in the SQLite schema; new records are stored with `selector=NULL` and `selector_known=0`.

| Column | Meaning |
|---|---|
| `event_id` | Integer primary key. |
| `recorded_at_utc` | Capture time in UTC. |
| `selector` / `selector_known` | Legacy diagnostic columns; current decoder writes NULL / 0. |
| `record_index` | Temporary history-list position; not a stable identity. |
| `error_code` | Decoded error code. |
| `unknown_word` | First word (`unknown_1` in the MQTT model), meaning not yet established. |
| `event_timestamp_utc` | Event time decoded from words 3–4. |
| `unix_timestamp` | Raw unsigned 32-bit Unix timestamp. |
| `timestamp_word_high`, `timestamp_word_low` | Original timestamp words. |
| `raw_words` | All five original words, comma-separated. |

The original table has a legacy uniqueness constraint involving selector/index. The application also performs content-based deduplication using `(error_code,unix_timestamp,raw_words)`; because `raw_words` includes word 1 (`record_index`), a changed record index changes this content-based key. The `ix_historical_error_identity` index supports the lookup.

### `active_error_events`

One row per continuous active interval for a `(slot,error_code)` occurrence.

| Column | Meaning |
|---|---|
| `event_id` | Integer primary key. |
| `slot` | One-based slot 1–5 (registers 970–974). |
| `error_code` | Non-zero error code. |
| `first_seen_utc` | First observation timestamp. |
| `last_seen_utc` | Most recent observation timestamp. |
| `cleared_utc` | First zero observation after the error, or NULL while active. |
| `occurrence_count` | Number of non-zero observations in the interval. |

Index: `ix_active_error_open(slot,error_code,cleared_utc)`.

### `active_error_samples`

A compact error-transition log, not a substitute for raw register history. It records only the first non-zero observation (`active`) and the single clearing transition (`cleared`) for each occurrence. Every repeated non-zero and zero observation is retained separately in `register_samples` at its polling-cycle timestamp.

| Column | Meaning |
|---|---|
| `sample_id` | Integer primary key. |
| `timestamp_utc` | UTC observation/transition time. |
| `slot` | One-based slot 1–5. |
| `error_code` | Non-zero active code, or zero for the one-time clear record. |
| `transition` | `active` or `cleared`. |

Index: `ix_active_error_samples_time(timestamp_utc,slot)`.

### `notification_outbox`

Durable email delivery queue. Raised/cleared rows are inserted in the same transaction that records the corresponding active-error transition.

| Column | Meaning |
|---|---|
| `notification_id` | Integer primary key. |
| `created_at_utc` | Outbox creation time. |
| `slot`, `error_code` | Error identity. |
| `event_type` | `raised` or `cleared`. |
| `error_timestamp_utc` | Time the error appeared or cleared. |
| `sent_at_utc` | Successful SMTP delivery time; NULL while pending. |
| `attempts` | Number of failed delivery attempts. |
| `last_error` | Most recent SMTP error, if any. |

Index: `ix_notification_outbox_pending(sent_at_utc,notification_id)`.

## Views

All views are read-only SQL projections. They do not store data and do not
replace the underlying tables. Unless stated otherwise, each cycle-oriented
view returns one row per row in `poll_cycles`; use `ORDER BY cycle_id` or
`ORDER BY timestamp_utc` when reading time series because SQL does not
promise an implicit row order. The raw `register_samples` values remain the
authoritative record of what was received.

### `v_heatpump_telemetry`

**Grain:** one row per `poll_cycles.cycle_id` (including a cycle with missing
registers, because the view uses a `LEFT JOIN`). It pivots selected register
samples into named columns.

| Column | Source register(s) | Conversion / meaning |
|---|---:|---|
| `cycle_id` | `poll_cycles.cycle_id` | Polling-cycle identifier. |
| `timestamp_utc` | `poll_cycles.timestamp_utc` | UTC timestamp recorded for the cycle. |
| `complete` | `poll_cycles.complete` | Cycle completeness flag (`1` = complete). |
| `water_inlet_temperature_c` | 400 | Signed 16-bit value divided by 10, °C. |
| `water_outlet_temperature_c` | 401 | Signed 16-bit value divided by 10, °C. |
| `water_temperature_delta_c` | 400, 401 | Outlet minus inlet, °C. Calculated from the converted values. |
| `dhw_temperature_c` | 405 | Signed 16-bit value divided by 10, °C. This is the existing SQLite view-column name; MQTT uses `temperatures.domestic_hot_water`. No sentinel filtering is currently applied. |
| `outdoor_temperature_c` | 428 | Signed 16-bit value divided by 10, °C. |
| `high_pressure_bar` | 406 | Unsigned raw value divided by 100, bar. |
| `low_pressure_bar` | 414 | Unsigned raw value divided by 100, bar. |
| `compressor_frequency_hz` | 7219 | Unsigned raw value divided by 10, Hz. |
| `operating_hours` | 7222 | Raw unsigned counter value; displayed as hours. This is the RTC state-block field used by the current poll set. It is not register 305. |
| `flow_rate_raw` | 444 | Unscaled raw register value. Units/encoding are not established here. |
| `active_error_1` … `active_error_5` | 970 … 974 | Raw unsigned values in the five active-error slots; zero means the corresponding register read as zero. |

**Important interpretation caveat:** the SQL currently converts register 405
as an ordinary signed temperature. A raw value such as `32766` therefore
appears as `3276.6 °C`. That is plainly not a physically meaningful DHW
temperature, but the exact sentinel/invalid-value meaning has not yet been
verified. Treat such a result as an unvalidated raw encoding, not as a real
temperature. The view currently does not turn it into `NULL`. Register 444 is
also exposed raw specifically because its scale/encoding has not been
established; do not treat a value such as `32766` as a measured flow rate.

Example:

```sql
SELECT cycle_id, timestamp_utc, water_inlet_temperature_c,
       water_outlet_temperature_c, water_temperature_delta_c,
       compressor_frequency_hz
FROM v_heatpump_telemetry
ORDER BY cycle_id DESC
LIMIT 20;
```

### `v_heatpump_temperatures`

**Grain:** one row per cycle. A projection of `v_heatpump_telemetry` containing
`cycle_id`, `timestamp_utc`, `water_inlet_temperature_c`,
`water_outlet_temperature_c`, `water_temperature_delta_c`,
`dhw_temperature_c`, and `outdoor_temperature_c`. The `dhw_temperature_c`
name is retained in the SQL view for database compatibility; the MQTT JSON
field is `temperatures.domestic_hot_water`. The view uses exactly the same
scaling and caveats as the parent view, including the unfiltered register-405
value.

### `v_heatpump_pressures`

**Grain:** one row per cycle. Columns are `cycle_id`, `timestamp_utc`,
`high_pressure_bar` (register 406 / 100), and `low_pressure_bar`
(register 414 / 100). Both pressure values are currently calculated as
unsigned raw values divided by 100.

### `v_heatpump_electrical`

**Grain:** one row per cycle, produced by a `LEFT JOIN` from `poll_cycles` to
`register_samples`. Columns:

| Column | Source | Conversion |
|---|---:|---|
| `cycle_id`, `timestamp_utc` | `poll_cycles` | Cycle identity and UTC time. |
| `compressor_frequency_hz` | 7219 | Raw value / 10.0, Hz. |

This view currently contains only compressor frequency; it does not calculate
power, current, voltage, or electrical energy.

### `v_heatpump_outputs`

**Grain:** one row per cycle. Columns:

| Column | Source | Conversion / meaning |
|---|---:|---|
| `cycle_id`, `timestamp_utc` | `poll_cycles` | Cycle identity and UTC time. |
| `fan_output_percent` | 7000 | Raw value / 10.0. Labelled as percent by the current decoder; confirm the device's scaling before treating it as a calibrated percentage. |
| `circulation_pump_output_percent` | 7001 | Raw value / 10.0. Labelled as percent by the current decoder; confirm the device's scaling before treating it as a calibrated percentage. |
| `flow_rate_raw` | 444 | Unscaled raw value; engineering units and sentinel handling are not yet established. |

### `v_heatpump_status`

**Grain:** one row per cycle. It presents selected status-register fields as
text labels and also exposes the raw status words so that interpretations can
be checked against the underlying values.

| Column | Source / expression | Current interpretation |
|---|---|---|
| `cycle_id`, `timestamp_utc` | `poll_cycles` | Cycle identity and UTC time. |
| `heat_pump_state` | Register 7214, bit 1 of high byte | `ON` when that bit is clear; `OFF` when set; `UNKNOWN` if register absent. This is the current SQL mapping, not a manufacturer-certified description of the bit. |
| `compressor_demand` | Register 7214, bit 4 of high byte | `YES` when set, otherwise `NO`; `UNKNOWN` if absent. |
| `defrost_state` | Register 7214, high-byte masks `0x30` and `0x50` | `STARTING` if `(byte & 0x30) = 0x30`; otherwise `ACTIVE` if `(byte & 0x50) = 0x50`; otherwise `INACTIVE`. `UNKNOWN` if absent. This is a provisional bit interpretation. |
| `control_mode` | Register 7214, low byte | `0` = `OFF`, `1` = `AUTO_COOL`, `2` = `AUTO_HEAT`; all other values = `UNKNOWN`. |
| `operating_mode` | Register 7216, high byte | `64` = `HEAT`, `128` = `COOL`; all other values = `UNKNOWN`. |
| `operating_hours` | Register 7222 | Raw unsigned counter, displayed as hours. |
| `compressor_frequency_hz` | Register 7219 | Raw value / 10.0, Hz. |
| `fan_output_raw` | Register 7220 | Unscaled raw value. |
| `circulation_pump_output_raw` | Register 7221 | Unscaled raw value. |
| `compressor_actual_state` | Register 480, bit 0 of high byte | `RUNNING` if set, otherwise `NOT RUNNING`; `UNKNOWN` if absent. |
| `crankcase_heater_state` | Register 480, bit 7 of high byte | `ON` if set, otherwise `OFF`; `UNKNOWN` if absent. |
| `circulation_pump_state` | Register 482, masks `0x0600` / `0x0200` | `ON` when `(word & 0x0600) = 0x0600`; `VENTING` when `(word & 0x0200) = 0x0200`; otherwise `OFF`; `UNKNOWN` if absent. |
| `status_word_7214_raw` | Register 7214 | Original unsigned raw word. |
| `status_word_7215_uninterpreted_raw` | Register 7215 | Original unsigned raw word; intentionally not decoded. |
| `status_word_7216_raw` | Register 7216 | Original unsigned raw word. |

The textual states are convenient interpretations of the current decoder's
bit tests. Preserve and inspect the raw columns when validating a state or
when the equipment firmware changes. In particular, register 7215 is
explicitly not interpreted by this view.

### `v_heatpump_active_errors`

**Grain:** one row per cycle. Columns are `cycle_id`, `timestamp_utc`, and
`error_1` … `error_5`, sourced directly from registers 970 … 974. Values are
raw unsigned register values; zero observations are included. This is the
per-cycle register history, not the deduplicated error-event history.

### `v_heatpump_errors`

A direct `SELECT *` projection of `historical_errors`. It exposes the same
columns and rows as that table: the received historical error records,
including raw words, decoded error code, the legacy selector columns (NULL/0
for records written by the current decoder), record index and the
heat-pump-provided event timestamp. `record_index` is a temporary position,
not a stable event identifier. See the `historical_errors` table description
above for column definitions and deduplication behaviour.

### `v_heatpump_unknown_registers`

**Grain:** one row per sampled register address/cycle for addresses not in
the SQL view's current known-address exclusion list. Columns are
`cycle_id`, `timestamp_utc`, `address`, and `raw_value`. It is a discovery aid,
not a definitive statement that every returned address is semantically
unknown: the exclusion list is maintained in the view definition and may lag
newly decoded fields. Conversely, an address on the exclusion list is omitted
even if its meaning is only partly understood. `raw_value` is the original
unsigned 16-bit value.

### View inventory

| View | Grain | Intended use |
|---|---|---|
| `v_heatpump_telemetry` | One row per cycle | Main combined telemetry time series. |
| `v_heatpump_temperatures` | One row per cycle | Temperature-only time series. |
| `v_heatpump_pressures` | One row per cycle | Pressure-only time series. |
| `v_heatpump_electrical` | One row per cycle | Compressor frequency. |
| `v_heatpump_outputs` | One row per cycle | Fan/pump output and raw flow register. |
| `v_heatpump_status` | One row per cycle | Interpreted operating states plus raw status words. |
| `v_heatpump_active_errors` | One row per cycle | All five active-error slots, including zero values. |
| `v_heatpump_errors` | One row per stored history record | Historical error records. |
| `v_heatpump_unknown_registers` | One row per selected raw sample | Register discovery and review. |


## Operational notes

- A complete cycle is inserted transactionally with every raw register sample (including zero-valued 970–974 registers) and its Modbus frames. Active-error transitions and outbox notifications are committed in the same transaction.
- Historical records are inserted independently by the SQLite writer when register 980 is decoded. The writer deduplicates on error code, event Unix timestamp and all five raw words. Because the record index is word 1 and is included in `raw_words`, a changed record index changes the deduplication key.
- Every raw register sample timestamp is the cycle completion/observation timestamp, not an inferred controller timestamp. The transition log uses that same timestamp.
- Do not interpret the temporary historical `record_index` as a persistent event ID.
- Schema creation uses `IF NOT EXISTS`; the application adds the new tables and indexes on startup. Existing databases retain their original table definitions. The content-based historical unique index is added without destructive migration.

## Continuous-recording storage estimate

A synthetic SQLite sizing run using the current table definitions and indexes measured approximately **3.76 KB per completed polling cycle** with:

- 70 raw register values per cycle (the five observed read blocks: 11 + 50 + 3 + 5 + 1 registers), including registers 970–974 even when zero;
- approximately 12 Modbus frames per cycle, matching the prior capture's observed ratio (148,191 frames / 12,325 cycles);
- the current `poll_cycles`, `register_samples` and `modbus_frames` tables and their indexes.

The 15 December capture contained 12,325 complete cycles in approximately 2 hours 24 minutes. Extrapolating that observed rate gives approximately 123,250 cycles per day.

| Recording period | Estimated database size (decimal) | Approximate GiB |
|---|---:|---:|
| 1 day | 0.46 GB | 0.43 GiB |
| 30 days | 13.9 GB | 12.95 GiB |
| 365 days | 169 GB | 157.6 GiB |

These are planning estimates, not guarantees. They are based on a synthetic 20,000-cycle SQLite database (about 75.2 MB, or 3.76 KB/cycle) and the observed capture rate. Actual size will vary with frame counts and lengths, register-block composition, SQLite page utilisation, indexes, historical events and notification volume. WAL files can temporarily increase the disk space used between checkpoints. Allow at least 20–30% additional free space for operational headroom, WAL growth, backups and maintenance.

At this recording rate, long-term retention will require a storage and retention strategy. Consider periodic database archiving or partitioned databases by month/year, and keep backups outside the live database filesystem. Do not delete raw Modbus data automatically without an explicit retention policy.

## Automated retention and cleanup

The application runs an internal Go cleanup worker once every 24 hours. It waits 24 hours after process startup before its first run; no external cron service is required. Cleanup is performed in a SQLite transaction and does not issue any Modbus requests. It uses the same SQLite database as the asynchronous writer, so SQLite serializes the short write transaction with other database writes.

The following `.env` settings control the policy (all values must be positive integers):

| Setting | Default | Meaning |
|---|---:|---|
| `FULL_RAW_HISTORY_RETENTION_DAYS` | `30` | Keep every complete polling cycle and associated Modbus frames newer than this age. |
| `OLDER_RUNNING_INTERVAL_MINUTES` | `5` | Beyond the full-detail period, keep one complete cycle per UTC time bucket while the compressor, circulation pump, or defrost is active. |
| `OLDER_IDLE_INTERVAL_MINUTES` | `15` | Beyond the full-detail period, keep one complete cycle per UTC time bucket while none of those operating conditions is active. |

For older data, all complete cycles inside an active-error protection window are retained: five minutes before `first_seen_utc` through five minutes after `cleared_utc`. For an error that is still active, the protected window extends through the cleanup time. Error events, transition samples, historical error records and notification-outbox records are not removed by this cleanup.

Outside protected error windows, zero-valued register samples for addresses 970–974 are deleted, including from otherwise retained five-/15-minute cycles. Non-zero error-register samples remain. The rest of each selected polling cycle is retained in full, including unknown raw registers. Modbus frames associated with deleted cycles are deleted; frames belonging to retained cycles remain.

Machine state for compaction is classified conservatively from the observed raw registers: compressor operation, circulation-pump operation/venting, or defrost means running; missing state registers are treated as running to avoid excessive reduction. Time buckets are aligned to UTC epoch intervals, making repeated cleanup runs deterministic. Cleanup logs counts of deleted cycles/frames/zero error samples, retained running/idle cycles, protected error windows and duration. It does not run `VACUUM` automatically; SQLite page reclamation is a separate maintenance decision.
