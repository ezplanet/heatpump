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

## Heat Pump MODBUS telemetry data 

#### TEMPERATURES
Record Size = 100 - Values Size = 95
```
 +--- Always equal to value in index 2
 |  +--- Water Temperature IN
 |  |  +--- Water Temperature OUT                                     +--- Compressor Temperature IN
 |  |  |                                                              |
 |  |  |              +---Condensation Pressure                       |                 +--- External Air Temperature
 |  |  |              |                       +--- Suction Pressure   |                 |              +--- Compressor Temperature OUT
 |  |  |              |                       |                       |                 |              |                    
 0  1  2  3  4  5  6  7  8  9 10 11 12 13 14 15 16 17 18 19 20 21 22 23 24 25 26 27 28 29 30 31 32 33 34 35 36 37 38 39 40 41 42 43 44 45 46 47
          X  X  X  X     X  X  X  X  X  X  X     X  X  X  X  X  X  X     X  X  X  X  X     X  X  X  X     X  X  X  X  X  X  X  X  X  X  X  X  X
 ```         
- X = 7ffe (always)
- Temperature values are in C * 10 
- Pressure Values are in bar * 100

#### STATES
Record Size = 27 - Values Size = 22
```
 +--- Vitocal Modbus Address
 |  +--- MODBUS read = 3
 |  |  +--- Data Size = 22 (2 bytes)    +--+--- Compressor speed
 |  |  |  +-- Compressor                |  |  +--+--- Fans RPM                                 
 |  |  |  |  +--- Control Mode          |  |  |  |  +--+--- Circulation Pump Speed % 
 |  |  |  |  |        +---Heat/Cool     |  |  |  |  |  |  +--+--- Hours     +--+--- Checksum (2 bytes inverted)   
 |  |  |  |  |        |                 |  |  |  |  |  |  |  |              |  |
 0  1  2  3  4  5  6  7  8  9 10 11 12 13 14 15 16 17 18 19 20 21 22 23 24 25 26
01 03 22 
```
Byte 3 -
Compressor Status: 0x02 = STANDBY; 0x10 = REQUIRED; 0x30 = DEFROST STARTING; 0x50 DEFROST ACTIVE
bitmap:
```
X X X X X X X X
  | | |     | |      
  | | |     | +- 0 = OFF; 1 = Auto
  | | |     +- 0 = Compressor required; 1 = Standby
  | | +- 0 Compressor OFF; 1 = Compressor Required
  | +- 1 = Defrost starting
  +- 1 = Defrost Active
```
byte 4 -
Mode: 0x00 = OFF; 0x01 = COOL; 0x02 = HEAT
bitmap:
```
X X X X X X X X
            | |      
            | +- 1 = COOL
            +- 1 = HEAT
```

The state block begins at register 7214. Register 7222 is the RTC operating-hours counter exposed in this block; the project records it as an unsigned 16-bit hour count (confidence 3; width/rollover not verified). Register 7215 is retained raw because its bit meanings have not been established.

#### MACHINE
Record Size = 11 - Values Size = 6
```
 +--- Vitocal Modbus Address
 |  +--- MODBUS read = 3
 |  |  +--- Data Size = 6 (2 bytes words)
 |  |  |  +-- Comp. status  +--+--- Checksum (2 bytes inverted)
 |  |  |  |                 |  | 
 0  1  2  3  4  5  6  7  8  9 10
01 03 06     |        |  |
             |        +--+--- Circulation Pump + Compressor
             +--- Circulation Pump + Compressor status           
```
Byte 3 -
Compressor status: 0x00 = OFF; 0x01 = RUNNING; 0x10 = ALWAYS; 0x80 CRANKCASE HEATER ON
bitmap:
```
X X X X X X X X
|     |       |      
|     |       +- Compressor ON 
|     + Always ON
+- Oil Heater ON
```
Byte 4 -
Circulation Pump + Compressor status: 0x40 = Circulation Pump ON; 0x04 Compressor running; Thrust = 0x08
bitmap:
```
X X X X X X X X
  |     | |   |
  |     | |   + Compressor starting/ready
  |     | +- Compressor running
  |     +- Thrust (getting to temperature)  
  +- Circulation Pump ON
```
Byte 7 and 8 -
Machine Active: 0x0000 = OFF; 0x0001 = ON
Circulation Pump: 0x0000 = OFF; 0x0200 = VENTING; 0x0600 = ON;
Compressor: 0x0000 = OFF; 0x8000 = ON
bitmap:
```
X X X X  X X X X  X X X X  X X X X
|          | |                   |        
|          | |                   +--- Machine Active
|          | +--- Circulation Pump ON
|          +--- Machine Active
+--- Compressor ON  
```
#### ERRORS

## Register address correlation and interpretation layer

An FC03 response does not contain its starting register address. The passive decoder therefore pairs each observed FC03 request (start address + quantity) with its corresponding response. This is necessary to assign actual register addresses rather than relying solely on response length. If a request is missing, no register address is guessed from the response length; the response is logged and skipped at the interpreted-block stage.

The `registers.Block` layer preserves every 16-bit word by address. The separate `interpretation` layer applies definitions from `registers/catalogue.go` for diagnostic use. Raw register values and frames are persisted in SQLite; neither raw nor catalogue register maps are exposed in the MQTT payload.

Known addresses in the polled 399–448 block include the documented temperatures 400, 401, 405, 422, 428, 433, 434, 435, 437, 438, 440, 443 and 447; pressures 406 and 414; and flow-rate register 444. Register 444's unit is not specified in the source table and is deliberately not guessed.

The existing `compressor_hz` JSON field is intentionally unchanged: it is still an integer raw register value (e.g. 462), not a floating-point Hz value. Existing clients remain responsible for dividing it by 10.

The temperature field for register 405 is `domestic_hot_water`. The MQTT error object contains nullable `active` and `historical` properties, both using the common `Error` structure. A historical error additionally includes `unknown_1` from word 0 of the historical record.

### Historical error records (experimental)

The RTC reads a five-word historical-error record beginning at register 980.
The response is distinct from active errors at 970–974 and is interpreted only
when its matching FC03 request identifies start address 980 and quantity 5.
The current decoder does not associate a write to register 981 with this
response; selector metadata is not part of the current error model.

| Word | Interpretation | Confidence |
|---:|---|---:|
| 0 | Unknown field; raw value retained without assigning a meaning | 0 |
| 1 | Historical record index | 4 |
| 2 | Error code | 4 |
| 3–4 | Unsigned 32-bit Unix timestamp, high word first | 4 |

This layout is experimentally observed on this controller; it is not part of
the published register table. The MQTT `errors.historical` property uses the
common `Error` structure: `index`, `code`, `timestamp_utc`, and `unknown_1`.
Raw frames and register samples remain available in SQLite. Active error
registers 970–974 populate `errors.active` with the first non-zero slot. If
multiple active slots are non-zero, the decoder logs a warning; the database
continues to preserve and track all five slots independently.

## Error persistence distinction

The RTC historical log is read from register 980 (five words). These records
are stored in `historical_errors` and are not conflated with current faults.
The existing SQLite `selector` and `selector_known` columns are legacy schema
fields; the current decoder stores `NULL` and `0` in them and does not expose a
selector in MQTT.

The instantaneous active-error block is registers 970–974. Every stored complete
polling cycle persists all five raw words in `register_samples`, even when the
value is zero. `v_heatpump_active_errors` provides one row per stored cycle with
human-readable slot names. `active_error_events` is a derived transition log:
a non-zero value starts an event, subsequent identical samples update
`last_seen_utc`, and a zero or changed code closes the event. The five slot
values are retained exactly as observed; no undocumented slot semantics are
assumed.
