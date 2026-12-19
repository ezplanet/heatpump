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

# Viessman Vitocal 100A, Rinnai Shimanto, Thermocold MEX Vsx, Maxa i-32V5 - Heatpump Telemetry

## Purpose
Heatpump telemetry for makes/models: Viessmann Vitocal 100A, Rinnai Shimanto, Thermocold MEX Vsx, Maxa i-32V5 series is decoded to json and posted to a mosquitto topic

## Description
This service reads the MODBUS communications between a Viessmann Remote Touch Controller (master) and a Vitocal 100A heatpump (slave) and posts heatpump data in json format to an MQTT topic.
A Remote Touch Controller (RTC) is essential because this service only reads MODBUS data, it does not query the heatpump directly. The Remote Touch Controller is the MODBUS master that initiates the communications with a Vitocal 100A heatpump and queries its telemetry.
It could be possible to reproduce the queries sent by the RTC, however this service was designed to be read only in order to avoid the risk of sending unwanted configuration changes to the heatpump. 

## Note
Viessmann, Rinnai, Thermocold MODBUS data packets are undocumented (The Manufacturers do not provide documentation), they have been decoded by observing the heatpump behaviour and patterns and thus in some cases they might be inaccurate or incorrect.

## Decoding
Four query/response records have been decoded, each are identified by their length 
### MODBUS Read Registers Records
A Vitocal 100A response record looks as follows:
```
+--------------------------------+
| AA FF SZ VVVV1 VVVV2 VVVx CKSM |
+--------------------------------+
AA = Modbus Address, 1 Byte (default = 1)
FF = Modbus Function, 1 Byte (read registers = 3)
SZ = Data registers size in bytes (1 register = 2 bytes), 1 Byte
VVV1 = Register 1
VVV2 = Register 2
VVVx = Register x
CKSM = Checksum (inverted bytes)
```
Four response types have been identified: STATES, MACHINE, TEMPERATURES, ERRORS.
The record type is indentified by its size which is fixed for each type
```
STATES       = 27 bytes
MACHINE      = 11 bytes
TEMPERATURES = 100 bytes
ERRORS       = 15 bytes
```
The data payload size for each type is its size less 5 bytes (1 byte for the address, 1 byte for function, 1 byte for payload size, 2 bytes for checksum), thus the validity of a response record is verified by checking that the value of the third byte (payload size) is equal the total record size less five.

See RECORDS.md for MODBUS telemetry decoding 

### SQLite data capture

SQLite sampling is independent of MQTT publication. The decoder continues polling at its normal rate but stores only complete four-block cycles, using `RUNNING_THROTTLE_SECONDS` while active and `STANDBY_THROTTLE_SECONDS` in standby. State/error transitions and analogue changes (1.0 °C for temperatures; 1.0 bar for suction/condensation pressure) trigger an immediate complete snapshot. Operating hours and speed/frequency fields are sampled by the routine interval, not used as event triggers. Modbus communication errors are diagnostic only and do not trigger telemetry capture. See [ARCHITECTURE.md](ARCHITECTURE.md#sqlite-telemetry-capture-policy) for the full policy.

### MQTT JSON telemetry data

The service publishes periodic MQTT snapshots. `STANDBY_THROTTLE_SECONDS`
controls standby publication; `RUNNING_THROTTLE_SECONDS` applies while the
machine is running **or whenever an active error is present**, including while
the machine is otherwise in standby.

The MQTT payload contains the interpreted telemetry fields only. Raw Modbus
register values and the register catalogue are retained internally for SQLite
recording and diagnostics; they are not included in the MQTT JSON.

The temperature field for domestic hot water is `domestic_hot_water`. The
SQLite views retain their existing `dhw_temperature_c` column name; that SQL
column is separate from the MQTT JSON schema. Errors use one common object
shape for active and historical records:

```json
{
  "temperatures": {
    "water_in": "18.7",
    "water_out": "17.9",
    "domestic_hot_water": "48.2",
    "external": "15.6",
    "compressor_in": "17.0",
    "compressor_out": "50.5"
  },
  "errors": {
    "active": null,
    "historical": null
  }
}
```

An active error has `index`, `code` and `timestamp_utc`; a historical error
has those same fields plus `unknown_1`, which represents word 0 of the
five-word historical record. The two error properties are JSON `null` when no
corresponding error is present. The MQTT model represents at most one active
and one historical error in a snapshot. Active errors are read from registers
970–974; if more than one slot is non-zero, the first occupied slot is
published and a warning is logged. SQLite still records all five slot values
and tracks each slot independently.

#### Notes
Repositories: github.com and local gitea



## Decoder architecture (current)

The decoder separates Modbus transport, register interpretation and MQTT
telemetry. `modbus` reconstructs CRC-validated RTU frames; `registers` maps
responses to their requested addresses and retains raw words. Those raw words
and frames are recorded in SQLite. They are deliberately not exposed through
the MQTT `Vitocal` structure: MQTT contains only the defined telemetry fields.

The `compressor_hz` JSON field remains an integer raw value. For example,
`462` continues to mean 46.2 Hz; consumers remain responsible for dividing by
10.

The temperature field for register 405 is `domestic_hot_water`.

### Register catalogue

See `registers/catalogue.go` for the live catalogue. Confidence is 0–5. A value of 5 means directly documented in Viessmann controller Modbus table 6192677-02; lower confidence indicates observed field mappings or unresolved details. Register 444's manual range is known but its unit is not, so no unit or conversion is asserted. Fan and pump raw output units are also left unresolved.

### Configuration

The complete configuration template is provided as [`env.example`](env.example).
Copy it to `.env` in the directory from which the service is started, then edit
the values for your installation. The application loads `.env` at startup;
variables already present in the process environment take precedence.
`HEATPUMP_DB` selects the SQLite database path (default
`./heatpump.sqlite3`). SMTP settings are optional; email alerts remain disabled
unless `SMTP_HOST`, `SMTP_FROM`, and `SMTP_TO` are all configured.

Do not put real credentials in `env.example`; keep installation-specific secrets
in the local `.env` file or the service manager's environment. The local `.env`
file is intentionally excluded from source archives and should remain untracked.

MQTT TLS uses the operating system's trusted CA certificates and verifies the
broker certificate and hostname. For a broker signed by a private CA, set
`MQTT_CA_FILE` to a PEM CA bundle; that CA is added alongside the system roots.

### Build

The project now includes `go.mod`. On a host with Go 1.25 or later and network access to the Go module proxy, run:

```sh
go mod tidy
go test ./...
go build ./...
```

The RTU framing, raw block and interpretation packages have independent tests.

### Passive write-frame limitation

FC06 requests and their Modbus RTU echo responses are byte-for-byte identical. Because the TCP bridge capture does not identify direction, an individual FC06 frame cannot be classified with certainty as the request or echo. FC16 requests carry the register values and are decoded; their shorter acknowledgements do not contain the written values. The service logs observed frames but does not transmit or acknowledge anything itself.

### Historical errors

Historical records are decoded from the five-word response beginning at
register 980. Word 0 is exposed as `unknown_1`, word 1 as `index`, word 2 as
`code`, and words 3–4 as a high-word-first unsigned Unix timestamp. The
historical error is published as `errors.historical` using the common `Error`
shape. Selector and raw-word diagnostics are not part of the MQTT model; raw
Modbus frames and register samples remain available in SQLite.

## SQLite history and SQL views

A durable SQLite database is enabled by default (`./heatpump.sqlite3`). Set
`HEATPUMP_DB=/absolute/path/heatpump.sqlite3` to select another file. SQLite
uses WAL mode, foreign keys, a busy timeout and transactional cycle inserts.
The database is opened once and closed on process shutdown; existing rows are
never replaced when the process restarts.

Tables:

- `poll_cycles`: one row for each complete four-block telemetry cycle selected by the SQLite capture policy, with a
  single UTC RFC3339-nanosecond `timestamp_utc`.
- `register_samples`: every raw register word in those blocks, keyed by its
  actual address. This is the authoritative record, including registers whose
  meaning is not yet known.
- `modbus_frames`: CRC-validated frames observed during the cycle, including
  raw bytes, function code, observed direction classification and available
  address/count metadata. FC06 frames are labelled `write_or_echo` because the
  passive bridge stream cannot distinguish a request from its identical echo.
- `historical_errors`: RTC history records read from register 980, with all
  five raw words and the decoded UTC event time. The legacy `selector` and
  `selector_known` columns remain for compatibility with the existing schema;
  the current decoder does not populate them (`NULL` and `0`, respectively).
- `active_error_events`: transitions inferred from non-zero values in the
  five active-error words (970–974). Each slot/code has first-seen, last-seen
  and cleared timestamps. The raw per-cycle values remain in
  `register_samples`; `v_heatpump_active_errors` presents the five slots.

The complete standalone DDL is also supplied as **`schema.sql`** in the
project root. The Go application applies the same schema automatically when
it opens the database; the SQL file is provided for inspection, manual
provisioning and use by other SQLite tools. To create an empty database
manually:

```sh
sqlite3 heatpump.sqlite3 < schema.sql
```

All statements use `IF NOT EXISTS`, so the script can safely be re-run against
an existing database without dropping its data. It creates tables, indexes and
all human-readable views; it does not contain application configuration.

Useful views include `v_heatpump_telemetry`, `v_heatpump_temperatures`,
`v_heatpump_pressures`, `v_heatpump_electrical`, `v_heatpump_outputs`,
`v_heatpump_status`, `v_heatpump_errors`, `v_heatpump_active_errors`, and
`v_heatpump_unknown_registers`. For example:

```sql
SELECT timestamp_utc, water_inlet_temperature_c,
       water_outlet_temperature_c, water_temperature_delta_c,
       compressor_frequency_hz, high_pressure_bar, low_pressure_bar
FROM v_heatpump_telemetry
ORDER BY timestamp_utc DESC LIMIT 100;

SELECT * FROM active_error_events ORDER BY first_seen_utc DESC;
SELECT * FROM historical_errors ORDER BY event_timestamp_utc DESC;
```

A zero active-error word closes an open event in that slot; a changed non-zero
code closes the previous event and starts a new one. The application does not
assume that every undocumented field in the active-error block has a richer
meaning than its observed slot/value. Historical records and instantaneous
active-error words are deliberately stored separately. Database recording is
passive and issues no Modbus traffic.

The SQLite driver is `github.com/mattn/go-sqlite3` and requires CGO plus a C
compiler/SQLite development library on Linux. Run `go mod tidy`, then
`CGO_ENABLED=1 go test ./...` and `CGO_ENABLED=1 go build ./...`.


## Architecture, persistence and alerts

See [ARCHITECTURE.md](ARCHITECTURE.md) for the capture/worker model, queue and failure policies, active-error lifecycle, SMTP configuration and shutdown behaviour. See [SCHEMA.md](SCHEMA.md) for the SQLite tables, keys, indexes and views. SMTP alert configuration is optional and is read from `.env`; leave `SMTP_USERNAME` and `SMTP_PASSWORD` empty when using an unauthenticated trusted LAN relay.
