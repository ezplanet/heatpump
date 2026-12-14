// Package capture records the exact byte chunks returned by the TCP bridge.
// It deliberately does not parse, buffer, split, or modify the stream.
package capture

import (
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"sync"
	"time"
)

const schemaVersion = 1

// Config controls the passive raw-stream recorder.
type Config struct {
	Directory string
}

type record struct {
	SchemaVersion int       `json:"schema_version"`
	Event         string    `json:"event"`
	TimestampUTC  time.Time `json:"timestamp_utc"`
	ConnectionID  string    `json:"connection_id,omitempty"`
	Sequence      uint64    `json:"sequence,omitempty"`
	StreamOffset  uint64    `json:"stream_offset,omitempty"`
	ByteCount     int       `json:"byte_count,omitempty"`
	BytesHex      string    `json:"bytes_hex,omitempty"`
	Direction     string    `json:"direction,omitempty"`
	RemoteAddr    string    `json:"remote_addr,omitempty"`
	LocalAddr     string    `json:"local_addr,omitempty"`
	Message       string    `json:"message,omitempty"`
}

// Conn is a transparent net.Conn wrapper. Every successful Read is recorded
// before the same bytes are returned to the existing decoder.
type Conn struct {
	net.Conn
	mu           sync.Mutex
	file         *os.File
	encoder      *json.Encoder
	connectionID string
	sequence     uint64
	offset       uint64
	closed       bool
	captureErr   error
}

// Wrap starts a capture session and returns a connection wrapper. A capture
// setup failure is returned to the caller; callers should log it and continue
// with the original connection to avoid affecting telemetry availability.
func Wrap(conn net.Conn, cfg Config) (*Conn, error) {
	if conn == nil {
		return nil, fmt.Errorf("capture: nil connection")
	}
	if cfg.Directory == "" {
		return nil, fmt.Errorf("capture: capture directory is empty")
	}
	if err := os.MkdirAll(cfg.Directory, 0750); err != nil {
		return nil, fmt.Errorf("capture: create directory: %w", err)
	}

	now := time.Now().UTC()
	id := now.Format("20060102T150405.000000000Z")
	name := fmt.Sprintf("heatpump-raw-%s-%d.jsonl", now.Format("2006-01-02"), os.Getpid())
	path := filepath.Join(cfg.Directory, name)
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0640)
	if err != nil {
		return nil, fmt.Errorf("capture: open %s: %w", path, err)
	}

	c := &Conn{Conn: conn, file: f, encoder: json.NewEncoder(f), connectionID: id}
	meta := record{
		SchemaVersion: schemaVersion,
		Event:         "connection_open",
		TimestampUTC:  now,
		ConnectionID:  id,
		RemoteAddr:    conn.RemoteAddr().String(),
		LocalAddr:     conn.LocalAddr().String(),
		Message:       "Raw TCP stream as delivered by the bridge. Read boundaries are TCP read chunks, not guaranteed Modbus RTU frame boundaries; direction is not assigned.",
	}
	if err := c.encoder.Encode(meta); err != nil {
		_ = f.Close()
		return nil, fmt.Errorf("capture: write connection metadata: %w", err)
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		return nil, fmt.Errorf("capture: sync connection metadata: %w", err)
	}
	return c, nil
}

// Read records the exact bytes returned by the underlying TCP connection.
// Capture write failures are remembered but never alter or suppress telemetry.
func (c *Conn) Read(p []byte) (int, error) {
	n, err := c.Conn.Read(p)
	if n > 0 {
		c.mu.Lock()
		if !c.closed && c.captureErr == nil {
			c.sequence++
			r := record{
				SchemaVersion: schemaVersion,
				Event:         "data",
				TimestampUTC:  time.Now().UTC(),
				ConnectionID:  c.connectionID,
				Sequence:      c.sequence,
				StreamOffset:  c.offset,
				ByteCount:     n,
				BytesHex:      hex.EncodeToString(p[:n]),
				Direction:     "unknown",
			}
			if e := c.encoder.Encode(r); e != nil {
				c.captureErr = fmt.Errorf("write capture record: %w", e)
			} else if e := c.file.Sync(); e != nil {
				c.captureErr = fmt.Errorf("sync capture record: %w", e)
			}
			c.offset += uint64(n)
		}
		c.mu.Unlock()
	}
	return n, err
}

// CaptureError reports a recorder failure without affecting the wrapped stream.
func (c *Conn) CaptureError() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.captureErr
}

// Close closes the capture file and the underlying connection.
func (c *Conn) Close() error {
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return nil
	}
	c.closed = true
	var fileErr error
	if c.file != nil {
		_ = c.encoder.Encode(record{
			SchemaVersion: schemaVersion,
			Event:         "connection_close",
			TimestampUTC:  time.Now().UTC(),
			ConnectionID:  c.connectionID,
			StreamOffset:  c.offset,
			Message:       "TCP connection closed",
		})
		fileErr = c.file.Sync()
		if closeErr := c.file.Close(); fileErr == nil {
			fileErr = closeErr
		}
	}
	c.mu.Unlock()
	connErr := c.Conn.Close()
	if fileErr != nil {
		return fileErr
	}
	return connErr
}
