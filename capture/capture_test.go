package capture

import (
	"bufio"
	"encoding/json"
	"io"
	"net"
	"os"
	"path/filepath"
	"testing"
)

func TestWrapRecordsBytesWithoutChangingStream(t *testing.T) {
	dir := t.TempDir()
	server, client := net.Pipe()
	defer server.Close()

	wrapped, err := Wrap(client, Config{Directory: dir})
	if err != nil {
		t.Fatal(err)
	}
	payload := []byte{0x01, 0x03, 0x02, 0x12, 0x34, 0x79, 0x84}
	go func() { _, _ = server.Write(payload) }()
	got := make([]byte, len(payload))
	if _, err := io.ReadFull(wrapped, got); err != nil {
		t.Fatal(err)
	}
	if string(got) != string(payload) {
		t.Fatalf("stream changed: got %x want %x", got, payload)
	}
	if err := wrapped.Close(); err != nil {
		t.Fatal(err)
	}

	files, err := filepath.Glob(filepath.Join(dir, "*.jsonl"))
	if err != nil || len(files) != 1 {
		t.Fatalf("expected one capture file, files=%v err=%v", files, err)
	}
	f, err := os.Open(files[0])
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	s := bufio.NewScanner(f)
	var events []record
	for s.Scan() {
		var r record
		if err := json.Unmarshal(s.Bytes(), &r); err != nil {
			t.Fatal(err)
		}
		events = append(events, r)
	}
	if err := s.Err(); err != nil {
		t.Fatal(err)
	}
	if len(events) != 3 || events[1].Event != "data" || events[1].BytesHex != "01030212347984" || events[1].StreamOffset != 0 {
		t.Fatalf("unexpected capture records: %+v", events)
	}
}
