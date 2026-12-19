<!--
BSD 2-Clause License

Copyright (c) 2026, Mauro Mozzarelli

Redistribution and use in source and binary forms, with or without
modification, are permitted provided that the following conditions are met:

1. Redistributions of source code must retain the above copyright notice, this
list of conditions and the following disclaimer.

2. Redistributions in binary form must reproduce the above copyright notice,
this list of conditions and the following disclaimer in the documentation
and/or other materials provided with the distribution.

THIS SOFTWARE IS PROVIDED BY THE COPYRIGHT HOLDERS AND CONTRIBUTORS "AS IS"
AND ANY EXPRESS OR IMPLIED WARRANTIES, INCLUDING, BUT NOT LIMITED TO, THE
IMPLIED WARRANTIES OF MERCHANTABILITY AND FITNESS FOR A PARTICULAR PURPOSE ARE
DISCLAIMED. IN NO EVENT SHALL THE COPYRIGHT HOLDER OR CONTRIBUTORS BE LIABLE
FOR ANY DIRECT, INDIRECT, INCIDENTAL, SPECIAL, EXEMPLARY, OR CONSEQUENTIAL
DAMAGES (INCLUDING, BUT NOT LIMITED TO, PROCUREMENT OF SUBSTITUTE GOODS OR
SERVICES; LOSS OF USE, DATA, OR PROFITS; OR BUSINESS INTERRUPTION) HOWEVER
CAUSED AND ON ANY THEORY OF LIABILITY, WHETHER IN CONTRACT, STRICT LIABILITY,
OR TORT (INCLUDING NEGLIGENCE OR OTHERWISE) ARISING IN ANY WAY OUT OF THE USE
OF THIS SOFTWARE, EVEN IF ADVISED OF THE POSSIBILITY OF SUCH DAMAGE.
-->

# Heat-pump database guide

This document is the practical query guide for the SQLite database. For the
complete table definitions, keys, indexes, view column mappings, scaling and
interpretation caveats, see [SCHEMA.md](SCHEMA.md). The SQL source of truth is
[`schema.sql`](schema.sql); the application applies the schema at startup.

## Database location

The database path is selected by `HEATPUMP_DB`. If it is unset, the default
filename is `heatpump.sqlite3`. A relative path is resolved from the process'
working directory, which may differ when the application is started by
systemd. Check the actual file from SQLite with:

```sql
PRAGMA database_list;
```

## Which objects should I query?

- Use `v_heatpump_telemetry` for the main time series of cycles selected by the SQLite capture policy; it is not a row for every Modbus poll.
- Use `v_heatpump_temperatures` or `v_heatpump_pressures` for narrower series.
- Use `v_heatpump_status` for decoded state labels; retain the raw status
  words when validating an interpretation.
- Use `v_heatpump_outputs` for fan/pump output and the unscaled flow register.
- Use `v_heatpump_active_errors` for the five active-error slots on every
  stored cycle, including zero readings.
- Use `v_heatpump_errors` for the heat pump's historical error records.
- Use `v_heatpump_unknown_registers` to review addresses not yet included in
  the view's known-register list.
- Query `poll_cycles` and `register_samples` when you need the authoritative
  cycle metadata or original raw register values.

All views are read-only projections; writes should be made through the
application, not to the views.

## Common queries

### Latest telemetry samples

```sql
SELECT cycle_id, timestamp_utc, water_inlet_temperature_c,
       water_outlet_temperature_c, water_temperature_delta_c,
       dhw_temperature_c, outdoor_temperature_c,
       high_pressure_bar, low_pressure_bar, compressor_frequency_hz
FROM v_heatpump_telemetry
ORDER BY cycle_id DESC
LIMIT 20;
```

### Latest interpreted status

```sql
SELECT *
FROM v_heatpump_status
ORDER BY cycle_id DESC
LIMIT 20;
```

### Current active-error register values

```sql
SELECT *
FROM v_heatpump_active_errors
ORDER BY cycle_id DESC
LIMIT 20;
```

### Historical error records

```sql
SELECT event_id, recorded_at_utc, error_code, event_timestamp_utc,
       selector, selector_known, record_index, unknown_word, raw_words
FROM v_heatpump_errors
ORDER BY recorded_at_utc DESC;
```

### Inspect a raw register over time

Replace `405` with the register address of interest:

```sql
SELECT p.cycle_id, p.timestamp_utc, r.address, r.raw_value
FROM poll_cycles AS p
JOIN register_samples AS r USING (cycle_id)
WHERE r.address = 405
ORDER BY p.cycle_id DESC
LIMIT 100;
```

### Confirm that collection is advancing

```sql
SELECT COUNT(*) AS cycles,
       MIN(timestamp_utc) AS first_cycle_utc,
       MAX(timestamp_utc) AS last_cycle_utc
FROM poll_cycles;

SELECT cycle_id, timestamp_utc, complete
FROM poll_cycles
ORDER BY cycle_id DESC
LIMIT 10;
```

Run the queries again after a short interval. If the count and latest
`timestamp_utc` do not advance, first check that the service is running and
that SQLite is opening the expected database file (`PRAGMA database_list`).

## Reading time series correctly

SQLite does not guarantee row order unless the query includes `ORDER BY`.
Use `ORDER BY timestamp_utc` for chronological output or `ORDER BY cycle_id`
when following insertion order. Use `DESC` with `LIMIT` to inspect the newest
samples.

## Units and raw values

The view names and column names are convenience labels, not a guarantee that
every register's engineering interpretation is fully verified. In
particular:

- `dhw_temperature_c` is the existing SQLite view-column name for register
  405. The MQTT JSON field is `temperatures.domestic_hot_water`; changing the
  MQTT field did not rename the SQL column.
- `selector` and `selector_known` in `v_heatpump_errors` are legacy SQLite
  columns. The current decoder writes `NULL` and `0`; the selector is not part
  of the current MQTT error model.
- `dhw_temperature_c` currently applies signed-16-bit / 10 scaling to
  register 405 without filtering sentinel values. A raw `32766` consequently
  appears as `3276.6`; this is not a plausible physical temperature and must
  not be interpreted as one until the raw encoding is resolved.
- `flow_rate_raw` is deliberately unscaled. Its units and special values
  have not been established.
- The status labels are based on current bit tests. The raw status words are
  retained in `v_heatpump_status` for independent verification.
- `v_heatpump_unknown_registers` uses a maintained exclusion list. It is a
  discovery aid and can include known-but-not-yet-listed addresses or omit
  addresses whose interpretation remains incomplete.

For exact source-register mapping and current caveats for every view, see the
**Views** section in [SCHEMA.md](SCHEMA.md).
