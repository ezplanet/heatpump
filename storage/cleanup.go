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
	"fmt"
	"time"
)

// CleanupStats describes one retention pass.
type CleanupStats struct {
	CutoffUTC              time.Time
	CyclesDeleted          int64
	FramesDeleted          int64
	ZeroErrorSamplesPruned int64
	CyclesKeptRunning      int64
	CyclesKeptIdle         int64
	ProtectedErrorWindows  int
}

// Cleanup compacts complete polling cycles older than retentionDays. It keeps
// every cycle in error windows, then one cycle per configured UTC time bucket
// for ordinary running/idle operation. Zero-valued active-error registers are
// removed outside error windows even from otherwise retained sample cycles.
// Selection is set-based in SQLite to avoid loading a potentially large history
// into application memory on the first cleanup run.
func (s *Store) Cleanup(retentionDays, runningMinutes, idleMinutes int, now time.Time) (stats CleanupStats, err error) {
	if retentionDays < 1 || runningMinutes < 1 || idleMinutes < 1 {
		return stats, fmt.Errorf("retention days and sampling intervals must all be positive")
	}
	cutoff := now.UTC().Add(-time.Duration(retentionDays) * 24 * time.Hour)
	stats.CutoffUTC = cutoff
	tx, err := s.db.Begin()
	if err != nil {
		return stats, err
	}
	defer tx.Rollback()

	if err = tx.QueryRow(`SELECT count(*) FROM active_error_events`).Scan(&stats.ProtectedErrorWindows); err != nil {
		return stats, err
	}
	if _, err = tx.Exec(`CREATE TEMP TABLE IF NOT EXISTS cleanup_keep_cycles(
 cycle_id INTEGER PRIMARY KEY, running INTEGER NOT NULL, protected INTEGER NOT NULL)`); err != nil {
		return stats, err
	}
	if _, err = tx.Exec(`DELETE FROM cleanup_keep_cycles`); err != nil {
		return stats, err
	}

	// A cycle is considered running if the compressor, circulation pump, or
	// defrost is active. Missing state words are conservatively treated as running.
	const selectKeep = `WITH cycle_state AS (
 SELECT p.cycle_id,p.timestamp_utc,
  COALESCE(MAX(CASE WHEN r.address=480 THEN r.raw_value END),-1) AS raw480,
  COALESCE(MAX(CASE WHEN r.address=482 THEN r.raw_value END),-1) AS raw482,
  COALESCE(MAX(CASE WHEN r.address=7214 THEN r.raw_value END),-1) AS raw7214
 FROM poll_cycles p LEFT JOIN register_samples r USING(cycle_id)
 WHERE julianday(p.timestamp_utc) < julianday(?)
 GROUP BY p.cycle_id
), classified AS (
 SELECT cycle_id,timestamp_utc,
  CASE WHEN raw480<0 OR raw482<0 OR raw7214<0
    OR ((raw480 >> 8) & 1) != 0
    OR (raw482 & 1536)=1536 OR (raw482 & 512)=512
    OR (((raw7214 >> 8) & 48)=48 OR ((raw7214 >> 8) & 80)=80)
   THEN 1 ELSE 0 END AS running,
  CASE WHEN EXISTS (SELECT 1 FROM active_error_events e
    WHERE julianday(cycle_state.timestamp_utc) BETWEEN
      julianday(e.first_seen_utc)-5.0/1440.0
      AND julianday(COALESCE(e.cleared_utc,?))+5.0/1440.0)
   THEN 1 ELSE 0 END AS protected
 FROM cycle_state
), ranked AS (
 SELECT cycle_id,running,protected,
  ROW_NUMBER() OVER (
   PARTITION BY running,
    CAST(strftime('%s',timestamp_utc) AS INTEGER) /
      (CASE WHEN running=1 THEN ? ELSE ? END * 60)
   ORDER BY timestamp_utc,cycle_id
  ) AS bucket_row
 FROM classified
)
INSERT INTO cleanup_keep_cycles(cycle_id,running,protected)
SELECT cycle_id,running,protected FROM ranked WHERE protected=1 OR bucket_row=1`
	if _, err = tx.Exec(selectKeep,
		cutoff.Format(time.RFC3339Nano), now.UTC().Format(time.RFC3339Nano), runningMinutes, idleMinutes); err != nil {
		return stats, fmt.Errorf("select retained polling cycles: %w", err)
	}
	if err = tx.QueryRow(`SELECT COALESCE(SUM(CASE WHEN running=1 THEN 1 ELSE 0 END),0),
 COALESCE(SUM(CASE WHEN running=0 THEN 1 ELSE 0 END),0) FROM cleanup_keep_cycles`).Scan(
		&stats.CyclesKeptRunning, &stats.CyclesKeptIdle); err != nil {
		return stats, err
	}

	// Frames carry the exact parent cycle timestamp. Delete them before deleting
	// cycles; keep a timestamp if any cycle at that timestamp is retained.
	res, err := tx.Exec(`DELETE FROM modbus_frames
 WHERE julianday(observed_at_utc) < julianday(?)
 AND EXISTS (SELECT 1 FROM poll_cycles p WHERE p.timestamp_utc=modbus_frames.observed_at_utc)
 AND NOT EXISTS (SELECT 1 FROM poll_cycles p JOIN cleanup_keep_cycles k USING(cycle_id)
                 WHERE p.timestamp_utc=modbus_frames.observed_at_utc)`, cutoff.Format(time.RFC3339Nano))
	if err != nil {
		return stats, err
	}
	stats.FramesDeleted, _ = res.RowsAffected()

	res, err = tx.Exec(`DELETE FROM poll_cycles WHERE julianday(timestamp_utc) < julianday(?)
 AND cycle_id NOT IN (SELECT cycle_id FROM cleanup_keep_cycles)`, cutoff.Format(time.RFC3339Nano))
	if err != nil {
		return stats, err
	}
	stats.CyclesDeleted, _ = res.RowsAffected()

	// Keep all non-zero values. Zero values in 970-974 are retained only when
	// the cycle lies in an error's five-minute-before/after protection window.
	res, err = tx.Exec(`DELETE FROM register_samples
 WHERE address BETWEEN 970 AND 974 AND raw_value=0
 AND cycle_id IN (SELECT cycle_id FROM poll_cycles WHERE julianday(timestamp_utc) < julianday(?))
 AND NOT EXISTS (SELECT 1 FROM poll_cycles p JOIN active_error_events e
   ON julianday(p.timestamp_utc) BETWEEN julianday(e.first_seen_utc)-5.0/1440.0
      AND julianday(COALESCE(e.cleared_utc,?))+5.0/1440.0
   WHERE p.cycle_id=register_samples.cycle_id)`, cutoff.Format(time.RFC3339Nano), now.UTC().Format(time.RFC3339Nano))
	if err != nil {
		return stats, err
	}
	stats.ZeroErrorSamplesPruned, _ = res.RowsAffected()
	if err = tx.Commit(); err != nil {
		return stats, err
	}
	return stats, nil
}

// Retain the helper as a small, directly testable expression of the raw state
// bits used by the set-based SQL above.
func classifyRunning(raw480, raw482, raw7214 int) bool {
	if raw480 < 0 || raw482 < 0 || raw7214 < 0 {
		return true
	}
	compressor := byte(raw480>>8)&0x01 != 0
	pumpWord := uint16(raw482)
	pump := pumpWord&0x0600 == 0x0600 || pumpWord&0x0200 == 0x0200
	statusFirst := byte(uint16(raw7214) >> 8)
	defrost := statusFirst&0x30 == 0x30 || statusFirst&0x50 == 0x50
	return compressor || pump || defrost
}
