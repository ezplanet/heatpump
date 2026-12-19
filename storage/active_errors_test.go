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
	"path/filepath"
	"testing"
	"time"
)

func TestActiveErrorSamplesAndClearEdge(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "errors.sqlite3"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	base := time.Date(2026, 12, 16, 10, 0, 0, 0, time.UTC)
	cycles := []map[string]uint16{
		{"970": 881, "971": 0, "972": 0, "973": 0, "974": 0},
		{"970": 881, "971": 0, "972": 0, "973": 0, "974": 0},
		{"970": 0, "971": 0, "972": 0, "973": 0, "974": 0},
		{"970": 0, "971": 0, "972": 0, "973": 0, "974": 0},
		{"970": 882, "971": 0, "972": 0, "973": 0, "974": 0},
	}
	for i, raw := range cycles {
		if err := s.RecordCycle(base.Add(time.Duration(i)*time.Minute), raw, nil); err != nil {
			t.Fatalf("cycle %d: %v", i, err)
		}
	}
	var samples, active, cleared, events, outbox int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM active_error_samples`).Scan(&samples); err != nil {
		t.Fatal(err)
	}
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM active_error_samples WHERE transition='active'`).Scan(&active); err != nil {
		t.Fatal(err)
	}
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM active_error_samples WHERE transition='cleared' AND error_code=0`).Scan(&cleared); err != nil {
		t.Fatal(err)
	}
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM active_error_events`).Scan(&events); err != nil {
		t.Fatal(err)
	}
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM notification_outbox`).Scan(&outbox); err != nil {
		t.Fatal(err)
	}
	if samples != 3 || active != 2 || cleared != 1 || events != 2 || outbox != 3 {
		t.Fatalf("unexpected transition counts samples=%d active=%d cleared=%d events=%d outbox=%d", samples, active, cleared, events, outbox)
	}
	// All five active-error registers, including zero values, must be stored
	// for every cycle; active_error_samples is only the transition log.
	var rawErrorRows int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM register_samples WHERE address BETWEEN 970 AND 974`).Scan(&rawErrorRows); err != nil {
		t.Fatal(err)
	}
	if rawErrorRows != len(cycles)*5 {
		t.Fatalf("expected %d raw error-register samples, got %d", len(cycles)*5, rawErrorRows)
	}
	var zeroSamples int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM register_samples WHERE address=970 AND raw_value=0`).Scan(&zeroSamples); err != nil {
		t.Fatal(err)
	}
	if zeroSamples != 2 {
		t.Fatalf("expected both zero observations to be retained as raw data, got %d", zeroSamples)
	}

	var firstSeen, lastSeen, cleared string
	var occurrences int
	if err := s.db.QueryRow(`SELECT first_seen_utc,last_seen_utc,cleared_utc,occurrence_count FROM active_error_events WHERE slot=1 AND error_code=881`).Scan(&firstSeen, &lastSeen, &cleared, &occurrences); err != nil {
		t.Fatal(err)
	}
	if firstSeen != base.Format(time.RFC3339Nano) || lastSeen != base.Add(time.Minute).Format(time.RFC3339Nano) || cleared != base.Add(2*time.Minute).Format(time.RFC3339Nano) || occurrences != 2 {
		t.Fatalf("incorrect 881 event timestamps/count: first=%s last=%s cleared=%s occurrences=%d", firstSeen, lastSeen, cleared, occurrences)
	}
	var raisedAt, clearedAt string
	if err := s.db.QueryRow(`SELECT error_timestamp_utc FROM notification_outbox WHERE slot=1 AND error_code=881 AND event_type='raised'`).Scan(&raisedAt); err != nil {
		t.Fatal(err)
	}
	if err := s.db.QueryRow(`SELECT error_timestamp_utc FROM notification_outbox WHERE slot=1 AND error_code=881 AND event_type='cleared'`).Scan(&clearedAt); err != nil {
		t.Fatal(err)
	}
	if raisedAt != firstSeen || clearedAt != cleared {
		t.Fatalf("notification timestamps do not match transitions: raised=%s cleared=%s", raisedAt, clearedAt)
	}
}
