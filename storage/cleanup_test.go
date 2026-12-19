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

func TestCleanupRetentionAndErrorWindows(t *testing.T) {
	store, err := Open(filepath.Join(t.TempDir(), "cleanup.sqlite3"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	now := time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)
	base := now.Add(-31 * 24 * time.Hour).Truncate(15 * time.Minute)

	add := func(at time.Time, running bool) int64 {
		t.Helper()
		raw480, raw482 := uint16(0), uint16(0)
		if running {
			raw480 = 0x0100
		}
		raw := map[string]uint16{
			"399": 100, "400": 200, "401": 300,
			"480": raw480, "481": 0, "482": raw482,
			"7214": 0, "7215": 0, "7216": 0,
			"970": 0, "971": 0, "972": 0, "973": 0, "974": 0,
		}
		if err := store.RecordCycle(at, raw, [][]byte{{1, 3, 0, 0, 0, 1, 0, 0}}); err != nil {
			t.Fatal(err)
		}
		var id int64
		if err := store.db.QueryRow(`SELECT cycle_id FROM poll_cycles WHERE timestamp_utc=?`, at.UTC().Format(time.RFC3339Nano)).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}

	// Running: one retained cycle per five-minute UTC bucket.
	r1 := add(base.Add(10*time.Second), true)
	_ = add(base.Add(2*time.Minute), true)
	r2 := add(base.Add(5*time.Minute+10*time.Second), true)
	// Idle: one retained cycle per fifteen-minute UTC bucket.
	i1 := add(base.Add(20*time.Minute+10*time.Second), false)
	_ = add(base.Add(25*time.Minute), false)

	// Error starts at minute 40 and clears at minute 50. All cycles in the
	// inclusive 35..55 minute protection interval must survive.
	for minute := 35; minute <= 55; minute += 2 {
		add(base.Add(time.Duration(minute)*time.Minute), false)
	}
	if _, err := store.db.Exec(`INSERT INTO active_error_events(slot,error_code,first_seen_utc,last_seen_utc,cleared_utc,occurrence_count) VALUES(1,881,?,?,?,1)`,
		base.Add(40*time.Minute).Format(time.RFC3339Nano), base.Add(50*time.Minute).Format(time.RFC3339Nano), base.Add(50*time.Minute).Format(time.RFC3339Nano)); err != nil {
		t.Fatal(err)
	}

	stats, err := store.Cleanup(30, 5, 15, now)
	if err != nil {
		t.Fatal(err)
	}
	if stats.CyclesDeleted == 0 {
		t.Fatalf("expected old cycles to be deleted: %+v", stats)
	}
	for _, id := range []int64{r1, r2, i1} {
		var n int
		if err := store.db.QueryRow(`SELECT count(*) FROM poll_cycles WHERE cycle_id=?`, id).Scan(&n); err != nil {
			t.Fatal(err)
		}
		if n != 1 {
			t.Fatalf("expected selected cycle %d to survive", id)
		}
	}
	var protected int
	if err := store.db.QueryRow(`SELECT count(*) FROM poll_cycles p JOIN active_error_events e
	 ON julianday(p.timestamp_utc) BETWEEN julianday(e.first_seen_utc)-5.0/1440.0 AND julianday(e.cleared_utc)+5.0/1440.0`).Scan(&protected); err != nil {
		t.Fatal(err)
	}
	if protected == 0 {
		t.Fatal("expected protected error-window cycles")
	}

	// Zero error values are pruned even from sampled cycles outside error windows.
	var zeros int
	if err := store.db.QueryRow(`SELECT count(*) FROM register_samples WHERE cycle_id=? AND address BETWEEN 970 AND 974 AND raw_value=0`, r1).Scan(&zeros); err != nil {
		t.Fatal(err)
	}
	if zeros != 0 {
		t.Fatalf("expected zero error registers to be pruned from retained ordinary cycle, got %d", zeros)
	}
	// The same zero values remain inside the protected window.
	var protectedZeros int
	if err := store.db.QueryRow(`SELECT count(*) FROM register_samples r JOIN poll_cycles p USING(cycle_id)
	 WHERE address BETWEEN 970 AND 974 AND raw_value=0
	 AND julianday(p.timestamp_utc) BETWEEN julianday(?) AND julianday(?)`,
		base.Add(35*time.Minute).Format(time.RFC3339Nano), base.Add(55*time.Minute).Format(time.RFC3339Nano)).Scan(&protectedZeros); err != nil {
		t.Fatal(err)
	}
	if protectedZeros == 0 {
		t.Fatal("expected zero error values to survive in protected error window")
	}

	// A second pass must be harmless and must not remove additional selected cycles.
	before := countRows(t, store, "poll_cycles")
	if _, err := store.Cleanup(30, 5, 15, now); err != nil {
		t.Fatal(err)
	}
	after := countRows(t, store, "poll_cycles")
	if before != after {
		t.Fatalf("cleanup is not idempotent: before=%d after=%d", before, after)
	}
}

func countRows(t *testing.T, store *Store, table string) int {
	t.Helper()
	var n int
	if err := store.db.QueryRow("SELECT count(*) FROM " + table).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestClassifyRunning(t *testing.T) {
	tests := []struct {
		name  string
		w480  int
		w482  int
		w7214 int
		want  bool
	}{
		{name: "idle", w480: 0, w482: 0, w7214: 0, want: false},
		{name: "compressor", w480: 0x0100, w482: 0, w7214: 0, want: true},
		{name: "circulation pump", w480: 0, w482: 0x0600, w7214: 0, want: true},
		{name: "pump venting", w480: 0, w482: 0x0200, w7214: 0, want: true},
		{name: "defrost starting", w480: 0, w482: 0, w7214: 0x3000, want: true},
		{name: "defrost active", w480: 0, w482: 0, w7214: 0x5000, want: true},
		{name: "missing state is conservative", w480: -1, w482: 0, w7214: 0, want: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := classifyRunning(tt.w480, tt.w482, tt.w7214); got != tt.want {
				t.Fatalf("classifyRunning(%d,%d,%d)=%v, want %v", tt.w480, tt.w482, tt.w7214, got, tt.want)
			}
		})
	}
}
