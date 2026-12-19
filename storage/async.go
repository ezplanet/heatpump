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
	"sync"
	"time"

	"heatpump/domain/vitocal"
)

type job struct {
	cycle      *cycleJob
	historical *historicalJob
}
type cycleJob struct {
	at         time.Time
	raw        map[string]uint16
	frames     [][]byte
	onComplete func(error)
}
type historicalJob struct {
	event vitocal.Error
	at    time.Time
}

type AsyncWriter struct {
	store *Store
	queue chan job
	done  chan struct{}
	once  sync.Once
}

// NewAsyncWriter starts the sole SQLite writer. Queue capacity is deliberately
// bounded; enqueue never waits for disk I/O, but reports saturation rather than
// silently discarding telemetry.
func NewAsyncWriter(store *Store, capacity int) *AsyncWriter {
	if capacity < 1 {
		capacity = 256
	}
	w := &AsyncWriter{store: store, queue: make(chan job, capacity), done: make(chan struct{})}
	go w.run()
	return w
}
func (w *AsyncWriter) RecordCycle(at time.Time, raw map[string]uint16, frames [][]byte, onComplete func(error)) error {
	j := cycleJob{at: at, raw: make(map[string]uint16, len(raw)), frames: make([][]byte, len(frames)), onComplete: onComplete}
	for k, v := range raw {
		j.raw[k] = v
	}
	for i, f := range frames {
		j.frames[i] = append([]byte(nil), f...)
	}
	select {
	case w.queue <- job{cycle: &j}:
		return nil
	default:
		return fmt.Errorf("SQLite queue full (%d pending); refusing to drop cycle", len(w.queue))
	}
}
func (w *AsyncWriter) RecordHistorical(e vitocal.Error, at time.Time) error {
	j := historicalJob{event: e, at: at}
	select {
	case w.queue <- job{historical: &j}:
		return nil
	default:
		return fmt.Errorf("SQLite queue full (%d pending); refusing to drop historical error", len(w.queue))
	}
}
func (w *AsyncWriter) run() {
	defer close(w.done)
	for j := range w.queue {
		var err error
		if j.cycle != nil {
			err = w.store.RecordCycle(j.cycle.at, j.cycle.raw, j.cycle.frames)
		} else if j.historical != nil {
			err = w.store.RecordHistorical(j.historical.event, j.historical.at)
		}
		for attempt := 0; err != nil && attempt < 4; attempt++ {
			fmt.Printf("ERROR SQLite writer attempt %d: %v\n", attempt+1, err)
			time.Sleep(time.Duration(attempt+1) * time.Second)
			if j.cycle != nil {
				err = w.store.RecordCycle(j.cycle.at, j.cycle.raw, j.cycle.frames)
			} else if j.historical != nil {
				err = w.store.RecordHistorical(j.historical.event, j.historical.at)
			}
		}
		if err != nil {
			fmt.Printf("FATAL SQLite job failed after retries: %v\n", err)
		}
		if j.cycle != nil && j.cycle.onComplete != nil {
			j.cycle.onComplete(err)
		}
	}
}
func (w *AsyncWriter) Close()          { w.once.Do(func() { close(w.queue); <-w.done }) }
func (w *AsyncWriter) QueueDepth() int { return len(w.queue) }
