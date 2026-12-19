//BSD 2-Clause License
//
//Copyright (c) 2026, Mauro Mozzarelli
//
//Redistribution and use in source and binary forms, with or without
//modification, are permitted provided that the following conditions are met:
//
//1. Redistributions of source code must retain the above copyright notice, this
//list of conditions and the following disclaimer.
//
//2. Redistributions in binary form must reproduce the above copyright notice,
//this list of conditions and the following disclaimer in the documentation
//and/or other materials provided with the distribution.
//
//THIS SOFTWARE IS PROVIDED BY THE COPYRIGHT HOLDERS AND CONTRIBUTORS "AS IS"
//AND ANY EXPRESS OR IMPLIED WARRANTIES, INCLUDING, BUT NOT LIMITED TO, THE
//IMPLIED WARRANTIES OF MERCHANTABILITY AND FITNESS FOR A PARTICULAR PURPOSE ARE
//DISCLAIMED. IN NO EVENT SHALL THE COPYRIGHT HOLDER OR CONTRIBUTORS BE LIABLE
//FOR ANY DIRECT, INDIRECT, INCIDENTAL, SPECIAL, EXEMPLARY, OR CONSEQUENTIAL
//DAMAGES (INCLUDING, BUT NOT LIMITED TO, PROCUREMENT OF SUBSTITUTE GOODS OR
//SERVICES; LOSS OF USE, DATA, OR PROFITS; OR BUSINESS INTERRUPTION) HOWEVER
//CAUSED AND ON ANY THEORY OF LIABILITY, WHETHER IN CONTRACT, STRICT LIABILITY,
//OR TORT (INCLUDING NEGLIGENCE OR OTHERWISE) ARISING IN ANY WAY OUT OF THE USE
//OF THIS SOFTWARE, EVEN IF ADVISED OF THE POSSIBILITY OF SUCH DAMAGE.

package storage

import (
	"database/sql"
	"encoding/binary"
	"fmt"
	"sort"
	"time"

	_ "github.com/mattn/go-sqlite3"
	"heatpump/domain/vitocal"
	"heatpump/registers"
)

type Store struct{ db *sql.DB }

func Open(path string) (*Store, error) {
	db, err := sql.Open("sqlite3", path+"?_journal_mode=WAL&_synchronous=NORMAL&_foreign_keys=on&_busy_timeout=5000")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	s := &Store{db: db}
	if err = s.schema(); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}
func (s *Store) Close() error { return s.db.Close() }
func (s *Store) schema() error {
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS poll_cycles (cycle_id INTEGER PRIMARY KEY, timestamp_utc TEXT NOT NULL, complete INTEGER NOT NULL CHECK(complete IN (0,1)))`,
		`CREATE INDEX IF NOT EXISTS ix_poll_cycles_time ON poll_cycles(timestamp_utc)`,
		`CREATE TABLE IF NOT EXISTS register_samples (cycle_id INTEGER NOT NULL REFERENCES poll_cycles(cycle_id) ON DELETE CASCADE, address INTEGER NOT NULL, raw_value INTEGER NOT NULL CHECK(raw_value BETWEEN 0 AND 65535), PRIMARY KEY(cycle_id,address))`,
		`CREATE TABLE IF NOT EXISTS modbus_frames (frame_id INTEGER PRIMARY KEY, observed_at_utc TEXT NOT NULL, slave_id INTEGER NOT NULL, function_code INTEGER NOT NULL, direction TEXT NOT NULL, start_address INTEGER, register_count INTEGER, crc_valid INTEGER NOT NULL CHECK(crc_valid=1), raw_frame BLOB NOT NULL)`,
		`CREATE INDEX IF NOT EXISTS ix_modbus_frames_time ON modbus_frames(observed_at_utc)`,
		`CREATE TABLE IF NOT EXISTS historical_errors (event_id INTEGER PRIMARY KEY, recorded_at_utc TEXT NOT NULL, selector INTEGER, selector_known INTEGER NOT NULL, record_index INTEGER NOT NULL, error_code INTEGER NOT NULL, unknown_word INTEGER NOT NULL, event_timestamp_utc TEXT NOT NULL, unix_timestamp INTEGER NOT NULL, timestamp_word_high INTEGER NOT NULL, timestamp_word_low INTEGER NOT NULL, raw_words TEXT NOT NULL, UNIQUE(selector_known,selector,record_index,error_code,unix_timestamp))`,
		`CREATE TABLE IF NOT EXISTS active_error_events (event_id INTEGER PRIMARY KEY, slot INTEGER NOT NULL, error_code INTEGER NOT NULL, first_seen_utc TEXT NOT NULL, last_seen_utc TEXT NOT NULL, cleared_utc TEXT, occurrence_count INTEGER NOT NULL DEFAULT 1, UNIQUE(slot,error_code,first_seen_utc))`,
		`CREATE INDEX IF NOT EXISTS ix_active_error_open ON active_error_events(slot,error_code,cleared_utc)`,
		`CREATE INDEX IF NOT EXISTS ix_historical_error_identity ON historical_errors(error_code,unix_timestamp,raw_words)`,
		`CREATE TABLE IF NOT EXISTS active_error_samples (sample_id INTEGER PRIMARY KEY, timestamp_utc TEXT NOT NULL, slot INTEGER NOT NULL CHECK(slot BETWEEN 1 AND 5), error_code INTEGER NOT NULL CHECK(error_code>=0), transition TEXT NOT NULL CHECK(transition IN ('active','cleared')))`,
		`CREATE INDEX IF NOT EXISTS ix_active_error_samples_time ON active_error_samples(timestamp_utc,slot)`,
		`CREATE TABLE IF NOT EXISTS notification_outbox (notification_id INTEGER PRIMARY KEY, created_at_utc TEXT NOT NULL, slot INTEGER NOT NULL, error_code INTEGER NOT NULL, event_type TEXT NOT NULL CHECK(event_type IN ('raised','cleared')), error_timestamp_utc TEXT NOT NULL, sent_at_utc TEXT, attempts INTEGER NOT NULL DEFAULT 0, last_error TEXT)`,
		`CREATE INDEX IF NOT EXISTS ix_notification_outbox_pending ON notification_outbox(sent_at_utc,notification_id)`,
	}
	for _, q := range stmts {
		if _, err := s.db.Exec(q); err != nil {
			return err
		}
	}
	// Human-readable views: raw samples remain authoritative and missing registers remain NULL.
	views := []string{
		`DROP VIEW IF EXISTS v_heatpump_telemetry`,
		`CREATE VIEW IF NOT EXISTS v_heatpump_telemetry AS SELECT p.cycle_id,p.timestamp_utc,p.complete,
 MAX(CASE WHEN r.address=400 THEN CAST(CASE WHEN r.raw_value>=32768 THEN r.raw_value-65536 ELSE r.raw_value END AS REAL)/10 END) AS water_inlet_temperature_c,
 MAX(CASE WHEN r.address=401 THEN CAST(CASE WHEN r.raw_value>=32768 THEN r.raw_value-65536 ELSE r.raw_value END AS REAL)/10 END) AS water_outlet_temperature_c,
 MAX(CASE WHEN r.address=401 THEN CAST(CASE WHEN r.raw_value>=32768 THEN r.raw_value-65536 ELSE r.raw_value END AS REAL)/10 END)-MAX(CASE WHEN r.address=400 THEN CAST(CASE WHEN r.raw_value>=32768 THEN r.raw_value-65536 ELSE r.raw_value END AS REAL)/10 END) AS water_temperature_delta_c,
 MAX(CASE WHEN r.address=405 THEN CAST(CASE WHEN r.raw_value>=32768 THEN r.raw_value-65536 ELSE r.raw_value END AS REAL)/10 END) AS dhw_temperature_c,
 MAX(CASE WHEN r.address=428 THEN CAST(CASE WHEN r.raw_value>=32768 THEN r.raw_value-65536 ELSE r.raw_value END AS REAL)/10 END) AS outdoor_temperature_c,
 MAX(CASE WHEN r.address=406 THEN r.raw_value/100.0 END) AS high_pressure_bar,
 MAX(CASE WHEN r.address=414 THEN r.raw_value/100.0 END) AS low_pressure_bar,
 MAX(CASE WHEN r.address=7219 THEN r.raw_value/10.0 END) AS compressor_frequency_hz,
 MAX(CASE WHEN r.address=7222 THEN r.raw_value END) AS operating_hours,
 MAX(CASE WHEN r.address=444 THEN r.raw_value END) AS flow_rate_raw,
 MAX(CASE WHEN r.address=970 THEN r.raw_value END) AS active_error_1,
 MAX(CASE WHEN r.address=971 THEN r.raw_value END) AS active_error_2,
 MAX(CASE WHEN r.address=972 THEN r.raw_value END) AS active_error_3,
 MAX(CASE WHEN r.address=973 THEN r.raw_value END) AS active_error_4,
 MAX(CASE WHEN r.address=974 THEN r.raw_value END) AS active_error_5
 FROM poll_cycles p LEFT JOIN register_samples r USING(cycle_id) GROUP BY p.cycle_id`,
		`CREATE VIEW IF NOT EXISTS v_heatpump_temperatures AS SELECT cycle_id,timestamp_utc,water_inlet_temperature_c,water_outlet_temperature_c,water_temperature_delta_c,dhw_temperature_c,outdoor_temperature_c FROM v_heatpump_telemetry`,
		`CREATE VIEW IF NOT EXISTS v_heatpump_pressures AS SELECT cycle_id,timestamp_utc,high_pressure_bar,low_pressure_bar FROM v_heatpump_telemetry`,
		`CREATE VIEW IF NOT EXISTS v_heatpump_electrical AS SELECT p.cycle_id,p.timestamp_utc,MAX(CASE WHEN r.address=7219 THEN r.raw_value/10.0 END) AS compressor_frequency_hz FROM poll_cycles p LEFT JOIN register_samples r USING(cycle_id) GROUP BY p.cycle_id`,
		`CREATE VIEW IF NOT EXISTS v_heatpump_outputs AS SELECT p.cycle_id,p.timestamp_utc,MAX(CASE WHEN r.address=7000 THEN r.raw_value/10.0 END) AS fan_output_percent,MAX(CASE WHEN r.address=7001 THEN r.raw_value/10.0 END) AS circulation_pump_output_percent,MAX(CASE WHEN r.address=444 THEN r.raw_value END) AS flow_rate_raw FROM poll_cycles p LEFT JOIN register_samples r USING(cycle_id) GROUP BY p.cycle_id`,
		`DROP VIEW IF EXISTS v_heatpump_status`,
		`CREATE VIEW v_heatpump_status AS
SELECT p.cycle_id, p.timestamp_utc,
 CASE WHEN MAX(CASE WHEN r.address=7214 THEN r.raw_value END) IS NULL THEN 'UNKNOWN' WHEN ((MAX(CASE WHEN r.address=7214 THEN r.raw_value END) >> 8) & 2)=0 THEN 'ON' ELSE 'OFF' END AS heat_pump_state,
 CASE WHEN MAX(CASE WHEN r.address=7214 THEN r.raw_value END) IS NULL THEN 'UNKNOWN' WHEN (((MAX(CASE WHEN r.address=7214 THEN r.raw_value END) >> 8) & 16)<>0) THEN 'YES' ELSE 'NO' END AS compressor_demand,
 CASE
   WHEN MAX(CASE WHEN r.address=7214 THEN r.raw_value END) IS NULL THEN 'UNKNOWN'
   WHEN (((MAX(CASE WHEN r.address=7214 THEN r.raw_value END) >> 8) & 48)=48) THEN 'STARTING'
   WHEN (((MAX(CASE WHEN r.address=7214 THEN r.raw_value END) >> 8) & 80)=80) THEN 'ACTIVE'
   ELSE 'INACTIVE'
 END AS defrost_state,
 CASE (MAX(CASE WHEN r.address=7214 THEN r.raw_value END) & 255)
   WHEN 0 THEN 'OFF' WHEN 1 THEN 'AUTO_COOL' WHEN 2 THEN 'AUTO_HEAT' ELSE 'UNKNOWN'
 END AS control_mode,
 CASE ((MAX(CASE WHEN r.address=7216 THEN r.raw_value END) >> 8) & 255)
   WHEN 64 THEN 'HEAT' WHEN 128 THEN 'COOL' ELSE 'UNKNOWN'
 END AS operating_mode,
 MAX(CASE WHEN r.address=7222 THEN r.raw_value END) AS operating_hours,
 MAX(CASE WHEN r.address=7219 THEN r.raw_value/10.0 END) AS compressor_frequency_hz,
 MAX(CASE WHEN r.address=7220 THEN r.raw_value END) AS fan_output_raw,
 MAX(CASE WHEN r.address=7221 THEN r.raw_value END) AS circulation_pump_output_raw,
 CASE WHEN MAX(CASE WHEN r.address=480 THEN r.raw_value END) IS NULL THEN 'UNKNOWN' WHEN ((MAX(CASE WHEN r.address=480 THEN r.raw_value END) >> 8) & 1)<>0 THEN 'RUNNING' ELSE 'NOT RUNNING' END AS compressor_actual_state,
 CASE WHEN MAX(CASE WHEN r.address=480 THEN r.raw_value END) IS NULL THEN 'UNKNOWN' WHEN ((MAX(CASE WHEN r.address=480 THEN r.raw_value END) >> 8) & 128)<>0 THEN 'ON' ELSE 'OFF' END AS crankcase_heater_state,
 CASE
   WHEN MAX(CASE WHEN r.address=482 THEN r.raw_value END) IS NULL THEN 'UNKNOWN'
   WHEN (MAX(CASE WHEN r.address=482 THEN r.raw_value END) & 1536)=1536 THEN 'ON'
   WHEN (MAX(CASE WHEN r.address=482 THEN r.raw_value END) & 512)=512 THEN 'VENTING'
   ELSE 'OFF'
 END AS circulation_pump_state,
 MAX(CASE WHEN r.address=7214 THEN r.raw_value END) AS status_word_7214_raw,
 MAX(CASE WHEN r.address=7215 THEN r.raw_value END) AS status_word_7215_uninterpreted_raw,
 MAX(CASE WHEN r.address=7216 THEN r.raw_value END) AS status_word_7216_raw
FROM poll_cycles p LEFT JOIN register_samples r USING(cycle_id)
GROUP BY p.cycle_id`,
		`DROP VIEW IF EXISTS v_heatpump_active_errors`,
		`CREATE VIEW v_heatpump_active_errors AS SELECT p.cycle_id,p.timestamp_utc,
 MAX(CASE WHEN r.address=970 THEN r.raw_value END) AS error_1,
 MAX(CASE WHEN r.address=971 THEN r.raw_value END) AS error_2,
 MAX(CASE WHEN r.address=972 THEN r.raw_value END) AS error_3,
 MAX(CASE WHEN r.address=973 THEN r.raw_value END) AS error_4,
 MAX(CASE WHEN r.address=974 THEN r.raw_value END) AS error_5
 FROM poll_cycles p LEFT JOIN register_samples r ON r.cycle_id=p.cycle_id AND r.address BETWEEN 970 AND 974 GROUP BY p.cycle_id`,
		`CREATE VIEW IF NOT EXISTS v_heatpump_errors AS SELECT * FROM historical_errors`,
		`CREATE VIEW IF NOT EXISTS v_heatpump_unknown_registers AS SELECT r.cycle_id,p.timestamp_utc,r.address,r.raw_value FROM register_samples r JOIN poll_cycles p USING(cycle_id) WHERE r.address NOT IN (253,254,305,400,401,405,406,414,422,428,433,434,435,437,438,440,443,444,447,480,481,482,950,951,952,953,954,955,956,970,971,972,973,974,1002,7000,7001,7214,7215,7216,7219,7220,7221,7222)`,
	}
	for _, q := range views {
		if _, err := s.db.Exec(q); err != nil {
			return err
		}
	}
	return nil
}
func (s *Store) RecordCycle(at time.Time, raw map[string]uint16, frames [][]byte) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	stamp := at.UTC().Format(time.RFC3339Nano)
	res, err := tx.Exec(`INSERT INTO poll_cycles(timestamp_utc,complete) VALUES(?,1)`, stamp)
	if err != nil {
		return err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return err
	}
	keys := make([]string, 0, len(raw))
	for k := range raw {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		var addr int
		fmt.Sscanf(k, "%d", &addr)
		if _, err = tx.Exec(`INSERT INTO register_samples(cycle_id,address,raw_value) VALUES(?,?,?)`, id, addr, raw[k]); err != nil {
			return err
		}
	}
	for _, f := range frames {
		if len(f) < 4 {
			continue
		}
		start, count := frameRange(f)
		direction := "observed"
		if f[1] == 3 {
			if len(f) == 8 {
				direction = "request"
			} else {
				direction = "response"
			}
		} else if f[1] == 6 || f[1] == 16 {
			direction = "write_or_echo"
		}
		if _, err = tx.Exec(`INSERT INTO modbus_frames(observed_at_utc,slave_id,function_code,direction,start_address,register_count,crc_valid,raw_frame) VALUES(?,?,?,?,?,?,1,?)`, stamp, f[0], f[1], direction, start, count, f); err != nil {
			return err
		}
	}
	// The raw 970-974 values have already been stored in register_samples for
	// every cycle. This separate table records only state transitions, so the
	// alert lifecycle is not duplicated by every repeated observation.
	for slot := 0; slot < 5; slot++ {
		code, ok := raw[fmt.Sprint(970+slot)]
		if !ok {
			continue
		}
		var openID int64
		var openCode uint16
		e := tx.QueryRow(`SELECT event_id,error_code FROM active_error_events WHERE slot=? AND cleared_utc IS NULL ORDER BY event_id DESC LIMIT 1`, slot+1).Scan(&openID, &openCode)
		if code != 0 {
			if e == nil && openCode == code {
				_, err = tx.Exec(`UPDATE active_error_events SET last_seen_utc=?,occurrence_count=occurrence_count+1 WHERE event_id=?`, stamp, openID)
			} else {
				if e == nil {
					_, err = tx.Exec(`UPDATE active_error_events SET cleared_utc=? WHERE event_id=?`, stamp, openID)
					if err != nil {
						return err
					}
					// A code replacement is also a clear edge for the previous
					// occurrence, even though the slot is already reporting its
					// next non-zero code in this same poll.
					if _, err = tx.Exec(`INSERT INTO active_error_samples(timestamp_utc,slot,error_code,transition) VALUES(?,?,0,'cleared')`, stamp, slot+1); err != nil {
						return err
					}
					if _, err = tx.Exec(`INSERT INTO notification_outbox(created_at_utc,slot,error_code,event_type,error_timestamp_utc) VALUES(?,?,?,'cleared',?)`, stamp, slot+1, openCode, stamp); err != nil {
						return err
					}
				}
				if _, err = tx.Exec(`INSERT INTO active_error_samples(timestamp_utc,slot,error_code,transition) VALUES(?,?,?,'active')`, stamp, slot+1, code); err != nil {
					return err
				}
				_, err = tx.Exec(`INSERT INTO active_error_events(slot,error_code,first_seen_utc,last_seen_utc) VALUES(?,?,?,?)`, slot+1, code, stamp, stamp)
				if err == nil {
					_, err = tx.Exec(`INSERT INTO notification_outbox(created_at_utc,slot,error_code,event_type,error_timestamp_utc) VALUES(?,?,?,'raised',?)`, stamp, slot+1, code, stamp)
				}
			}
		} else if e == nil {
			if _, err = tx.Exec(`UPDATE active_error_events SET cleared_utc=? WHERE event_id=?`, stamp, openID); err != nil {
				return err
			}
			if _, err = tx.Exec(`INSERT INTO active_error_samples(timestamp_utc,slot,error_code,transition) VALUES(?,?,0,'cleared')`, stamp, slot+1); err != nil {
				return err
			}
			if _, err = tx.Exec(`INSERT INTO notification_outbox(created_at_utc,slot,error_code,event_type,error_timestamp_utc) VALUES(?,?,?,'cleared',?)`, stamp, slot+1, openCode, stamp); err != nil {
				return err
			}
		}
		if err != nil {
			return err
		}
	}
	return tx.Commit()
}
func frameRange(f []byte) (any, any) {
	if len(f) < 8 {
		return nil, nil
	}
	switch f[1] {
	case 3:
		if len(f) == 8 {
			return int(binary.BigEndian.Uint16(f[2:4])), int(binary.BigEndian.Uint16(f[4:6]))
		}
		if len(f) > 5 {
			return nil, int(f[2]) / 2
		}
	case 6:
		return int(binary.BigEndian.Uint16(f[2:4])), 1
	case 16:
		return int(binary.BigEndian.Uint16(f[2:4])), int(binary.BigEndian.Uint16(f[4:6]))
	}
	return nil, nil
}

func (s *Store) RecordHistorical(e vitocal.Error, at time.Time) error {
	unixTimestamp := uint32(e.TimestampUTC.Unix())
	timestampHigh := uint16(unixTimestamp >> 16)
	timestampLow := uint16(unixTimestamp)
	unknown1 := uint16(0)
	if e.Unknown1 != nil {
		unknown1 = *e.Unknown1
	}
	raw := fmt.Sprintf("%d,%d,%d,%d,%d", unknown1, e.Index, e.Code, timestampHigh, timestampLow)
	var exists int
	err := s.db.QueryRow(`SELECT 1 FROM historical_errors WHERE error_code=? AND unix_timestamp=? AND raw_words=? LIMIT 1`, e.Code, unixTimestamp, raw).Scan(&exists)
	if err == nil {
		return nil
	}
	if err != sql.ErrNoRows {
		return err
	}
	_, err = s.db.Exec(`INSERT OR IGNORE INTO historical_errors(recorded_at_utc,selector,selector_known,record_index,error_code,unknown_word,event_timestamp_utc,unix_timestamp,timestamp_word_high,timestamp_word_low,raw_words) VALUES(?,NULL,0,?,?,?,?,?,?,?,?)`, at.UTC().Format(time.RFC3339Nano), e.Index, e.Code, unknown1, e.TimestampUTC.Format(time.RFC3339), unixTimestamp, timestampHigh, timestampLow, raw)
	return err
}
func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

var _ = registers.Catalogue

type Notification struct {
	ID        int64
	Slot      int
	Code      int
	Type      string
	Timestamp string
	Attempts  int
}

func (s *Store) PendingNotifications(limit int) ([]Notification, error) {
	rows, err := s.db.Query(`SELECT notification_id,slot,error_code,event_type,error_timestamp_utc,attempts FROM notification_outbox WHERE sent_at_utc IS NULL ORDER BY notification_id LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Notification{}
	for rows.Next() {
		var n Notification
		if err := rows.Scan(&n.ID, &n.Slot, &n.Code, &n.Type, &n.Timestamp, &n.Attempts); err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}
func (s *Store) MarkNotificationSent(id int64) error {
	_, err := s.db.Exec(`UPDATE notification_outbox SET sent_at_utc=?,last_error=NULL WHERE notification_id=?`, time.Now().UTC().Format(time.RFC3339Nano), id)
	return err
}
func (s *Store) MarkNotificationFailed(id int64, cause error) error {
	_, err := s.db.Exec(`UPDATE notification_outbox SET attempts=attempts+1,last_error=? WHERE notification_id=?`, cause.Error(), id)
	return err
}
func (s *Store) DB() *sql.DB { return s.db }
