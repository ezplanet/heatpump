# Heat-pump monitor architecture

## Purpose and safety boundary

The program is a passive observer of the TCP stream between the RTC controller and the Vitocal heat pump. The RTC remains the Modbus RTU master. The monitor reconstructs and decodes frames already present in the stream; it MUST NOT send Modbus requests, acknowledgements, writes, or other application data to the TCP connection.

## Architecture diagram

The diagram shows the separation between passive capture, asynchronous outputs, and the independent daily maintenance worker. The capture path never waits for database, MQTT, or SMTP network I/O.

```mermaid
flowchart LR
    RTC[RTC controller<br/>Modbus RTU master] <-->|TCP side| BRIDGE[Serial-to-TCP bridge]
    BRIDGE <-->|RS-485 / Modbus RTU| HP[Vitocal heat pump<br/>Modbus slave]
    subgraph APP[Heat-pump monitor process]
        CAP[TCP capture and<br/>Modbus decoder]
        SNAP[Complete cycle snapshot<br/>raw registers and frames]
        DBQ[Bounded SQLite queue]
        MQ[Bounded MQTT queue]
        DBW[SQLite writer]
        PUB[MQTT publisher]
        OUT[Persistent notification outbox]
        SMTPW[SMTP outbox worker]
        CLEAN[Daily Go retention timer<br/>first run after 24 hours]
        CAP --> SNAP
        SNAP --> DBQ --> DBW
        SNAP --> MQ --> PUB
        DBW --> OUT --> SMTPW
        CLEAN --> SQLITE
    end
    BRIDGE -. mirrored existing TCP payload .-> CAP
    PUB --> BROKER[MQTT broker]
    SMTPW --> MAIL[SMTP relay]
    DBW --> SQLITE[(SQLite database<br/>WAL mode)]
    OUT -. persisted in .-> SQLITE
    CLEAN -. transactional cleanup .-> SQLITE
    style CAP fill:#e8f1ff,stroke:#3766a3
    style CLEAN fill:#fff3d6,stroke:#a87516
    style SQLITE fill:#e8f5e9,stroke:#39834a
```


## Runtime components

1. **TCP capture / Modbus decoder (main goroutine)** reads the stream, reconstructs frames, validates CRC, correlates FC03 responses with the preceding requests, decodes register blocks and builds immutable snapshots. It does not perform SQLite, MQTT or SMTP I/O.
2. **SQLite writer (one goroutine)** consumes a bounded FIFO queue. It owns all telemetry and historical-error writes and executes each complete polling cycle transactionally. The queue capacity defaults to 512 jobs.
3. **MQTT publisher (one goroutine)** consumes a separate bounded FIFO queue (default 512). It owns broker connection/reconnection and publishes telemetry. It retries a failed message up to five times with increasing delays. MQTT congestion cannot hold up the decoder.
4. **SMTP outbox worker (one goroutine)** polls `notification_outbox` every five seconds, sends pending messages and marks successful deliveries. Failed messages remain pending, with attempts and the last error recorded, and are retried on later polls. Outbox rows are committed in the same SQLite transaction as the error transition, so process restarts do not lose pending notifications.

## Data flow

At each complete polling cycle, the decoder submits a copied register map and copied Modbus frames to the SQLite queue and a separately marshalled JSON payload to the MQTT queue. The SQLite and MQTT queues are independent. Historical-error records are submitted to the SQLite queue when decoded. The SQLite worker preserves FIFO order across cycles and historical events.

The queue APIs are non-blocking. If a queue is full, enqueue returns an explicit error. The decoder logs the failure and reconnects rather than silently pretending the data was persisted or published. A bounded in-memory queue cannot guarantee indefinite capture through an arbitrarily long storage outage; a durable disk spool would be required for that stronger guarantee. The current implementation deliberately does not silently drop a database job.

## Active error lifecycle

The five active-error slots are registers 970–974. Slot identity is one-based (1–5); error identity is `(slot, error_code)`.

- Every completed polling cycle stores every raw register value in `register_samples`, including all five active-error registers (970–974) and their zero values. These raw samples are never suppressed.
- The first non-zero observation in a slot opens an `active_error_events` interval, writes one `active` transition row in `active_error_samples`, and creates one `raised` notification-outbox row.
- Further observations of the same code in the same slot remain present in `register_samples` and update the interval's last-seen timestamp and occurrence count. They do not create duplicate transition rows or alert emails.
- When the slot first reports zero while an error is open, the zero is stored in `register_samples`, one `error_code=0, transition='cleared'` transition row is written, the interval is closed, and one `cleared` notification is queued. Further zero observations are still stored as raw register samples but create no additional event or email.
- A different non-zero code in an occupied slot closes the previous interval, writes one zero/cleared transition marker for the old occurrence, queues its clearance email, and opens a new interval with a raised email. Both transitions use the observation timestamp of that poll.

Every polling-cycle register sample and every error transition has a UTC timestamp. The email's timestamp is the observation time of the raised or cleared transition.

## Historical error index

Register 981 selects a history position; register 980 returns the five-word record. The index is a temporary position, not a stable event identifier. It is retained for diagnostics only. Historical deduplication uses the decoded error code, event Unix timestamp and complete raw words, not the selector/index alone. The raw record and capture timestamp are retained.

## SMTP configuration

SMTP is configured through `.env`:

- `SMTP_HOST`, `SMTP_PORT`, `SMTP_FROM`, `SMTP_TO`
- `SMTP_USERNAME` and `SMTP_PASSWORD` are optional, but must either both be empty or both be set.
- `SMTP_TLS` is `none`, `starttls` or `tls`.

For an unauthenticated trusted LAN relay, leave username and password empty and set `SMTP_TLS=none` (or `starttls` if the relay requires it). Alerting is disabled unless host, sender and recipient are configured. Credentials are not required for LAN relay use.

## Failure handling and shutdown

- SQLite jobs execute in one writer goroutine and each cycle is committed transactionally. A failed job is retried up to four additional times with increasing one-second backoff; exhausted failures are logged as fatal for that job.
- SMTP failures do not delete outbox rows; the worker retries them. SMTP is never called by the decoder. Delivery is at-least-once: a process crash after the SMTP server accepts a message but before `sent_at_utc` is committed can result in a duplicate on restart; SMTP does not provide a general exactly-once transaction with SQLite.
- MQTT is independent of database and SMTP operations. MQTT publish failures are retried up to five times; after that the failure is logged.
- SIGINT/SIGTERM closes the active TCP connection to release the decoder, then deferred shutdown drains the SQLite and MQTT queues and gives the SMTP worker time to observe the final outbox rows before stopping it and closing SQLite.
- The SQLite writer must be drained before the database is closed.

## Queue sizing and observability

The default capacities are 512 jobs for SQLite and 512 telemetry messages for MQTT. They are in-memory buffers, not durable queues. Queue saturation is an explicit error and should be monitored in logs. If future measurements show persistent saturation, increase capacity or implement a disk-backed spool; do not make queues unbounded.

## Non-goals

This application does not control heat-pump operation, modify RTC configuration, issue Modbus reads, or write Modbus registers. It does not infer a manufacturer's undocumented register meanings beyond the documented/experimentally supported catalogue.

## Daily SQLite retention cleanup

A dedicated Go timer runs one retention pass every 24 hours (the first pass is 24 hours after startup). It is independent of the Modbus decoder and never transmits Modbus traffic. The three policy values are read from `.env`: `FULL_RAW_HISTORY_RETENTION_DAYS` (default 30), `OLDER_RUNNING_INTERVAL_MINUTES` (default 5), and `OLDER_IDLE_INTERVAL_MINUTES` (default 15). See `SCHEMA.md` for the database model, tables, views, and precise retention rules.

Cleanup is transactional and repeatable. It preserves complete polling cycles and their Modbus frames in error windows, compacts older ordinary cycles by UTC time bucket and operating state, and removes zero-valued 970–974 raw samples outside protected error windows. Event, transition, historical-error and notification-outbox tables are not subject to telemetry cleanup.
