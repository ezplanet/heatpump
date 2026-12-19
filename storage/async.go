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
	at     time.Time
	raw    map[string]uint16
	frames [][]byte
}
type historicalJob struct {
	event vitocal.HistoricalError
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
func (w *AsyncWriter) RecordCycle(at time.Time, raw map[string]uint16, frames [][]byte) error {
	j := cycleJob{at: at, raw: make(map[string]uint16, len(raw)), frames: make([][]byte, len(frames))}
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
func (w *AsyncWriter) RecordHistorical(e vitocal.HistoricalError, at time.Time) error {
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
	}
}
func (w *AsyncWriter) Close()          { w.once.Do(func() { close(w.queue); <-w.done }) }
func (w *AsyncWriter) QueueDepth() int { return len(w.queue) }
