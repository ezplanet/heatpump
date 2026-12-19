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

### JSON telemetry data
This service reads the modbus data stream from the heat pump and encodes it into data stream in json format that is publised to a mosquitto topic. When the heatpump is in standby, records sent to mosquitto are throttled down to one every X seconds (where X is a configurable value) to reduce network traffic.

```
{
    "timestamp":"2022-11-14T11:45:19.454544965+01:00",
    "control_mode": 2,
    "status":0,
    "mode":1,
    "compressor_required":false,
    "compressor_status":0,
    "compressor_hz":0,
    "pump_status":0,
    "pump_speed":0,
    "fan_speed":0,
    "temperatures":{
        "water_in":"18.7",
        "water_out":"17.9",
        "external":"15.6",
        "compressor_in":"17.0"
        "compressor_out":"50.5"
    },
    "pressure_high":1189,
    "pressure_low":1201,
    "hours":17,
    "errors":{
        "error_1":0,
        "error_2":0,
        "error_3":0,
        "error_4":0,
        "error_5":0
    }
```
#### Notes
Repositories: github.com and local gitea



## Decoder architecture (current)

The decoder now has two distinct data-decoding layers, preceded by RTU stream framing:

1. `modbus` reconstructs CRC-validated RTU frames from arbitrary TCP chunks. It supports the observed FC03 read requests/responses and FC06/FC16 register-write frames. The connection is passive: this service never transmits data.
2. `registers` converts an FC03 response plus its matching request into a `Block`. A block stores the actual starting address, count, timestamp, original frame and every raw 16-bit word. Unknown registers are retained.
3. `interpretation` applies the register catalogue in `registers/catalogue.go`. It handles signed versus unsigned values, scaling, units, confidence and source/provenance. Interpretations never modify the raw words.

The MQTT payload retains the existing telemetry fields. Two additive fields are included:

- `raw_registers`: raw register values keyed by decimal Modbus address.
- `registers`: documented interpretations, each including the raw word, interpreted value, unit, confidence and source.

The existing `compressor_hz` JSON field deliberately remains an **integer raw value**. For example, `462` continues to mean 46.2 Hz; existing consumers can continue dividing by 10. It has not been changed to a floating-point JSON value.

The `temperatures` object now also contains `dhw`, populated from register 405. Other documented temperature and flow registers present in the polled 399–448 block are exposed through `registers` without changing the existing fields.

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

Historical records are decoded separately from active error registers. The RTC's
FC03 request for register 980 (quantity 5) identifies a historical record; writes
to register 981 provide the selector when visible in the observed stream. The
five-word format is experimental and documented in `RECORDS.md`. Events are
published in the additive `historical_errors` JSON array and retained until a
successful MQTT publish. No Modbus requests or writes are generated by this
application.

## SQLite history and SQL views

A durable SQLite database is enabled by default (`./heatpump.sqlite3`). Set
`HEATPUMP_DB=/absolute/path/heatpump.sqlite3` to select another file. SQLite
uses WAL mode, foreign keys, a busy timeout and transactional cycle inserts.
The database is opened once and closed on process shutdown; existing rows are
never replaced when the process restarts.

Tables:

- `poll_cycles`: one row for each complete four-block telemetry cycle, with a
  single UTC RFC3339-nanosecond `timestamp_utc`.
- `register_samples`: every raw register word in those blocks, keyed by its
  actual address. This is the authoritative record, including registers whose
  meaning is not yet known.
- `modbus_frames`: CRC-validated frames observed during the cycle, including
  raw bytes, function code, observed direction classification and available
  address/count metadata. FC06 frames are labelled `write_or_echo` because the
  passive bridge stream cannot distinguish a request from its identical echo.
- `historical_errors`: RTC history records read from register 980, with the
  selector from observed writes to 981, raw words and decoded UTC event time.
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
