package modbus

import (
	"encoding/binary"
	"testing"
)

func withCRC(b []byte) []byte {
	crc := CRC16(b)
	out := append([]byte(nil), b...)
	var c [2]byte
	binary.LittleEndian.PutUint16(c[:], crc)
	return append(out, c[:]...)
}

func TestStreamParserHandlesSplitRequestAndResponse(t *testing.T) {
	p := NewStreamParser(1)
	req := withCRC([]byte{1, 3, 0x01, 0x8f, 0, 50})
	if got := p.Feed(req[:3]); len(got) != 0 {
		t.Fatalf("premature frame: %v", got)
	}
	frames := p.Feed(req[3:])
	if len(frames) != 1 {
		t.Fatalf("got %d request frames", len(frames))
	}
	start, qty, ok := frames[0].ReadRequest()
	if !ok || start != 399 || qty != 50 {
		t.Fatalf("unexpected request: %d %d %v", start, qty, ok)
	}
	respBody := []byte{1, 3, 2, 0x01, 0x5e}
	resp := withCRC(respBody)
	if got := p.Feed(resp[:4]); len(got) != 0 {
		t.Fatalf("premature response: %v", got)
	}
	frames = p.Feed(resp[4:])
	if len(frames) != 1 || !frames[0].IsReadResponse() {
		t.Fatalf("bad response frame: %#v", frames)
	}
}

func TestWriteMultiple(t *testing.T) {
	p := NewStreamParser(1)
	f := withCRC([]byte{1, 0x10, 0x00, 0x3a, 0x00, 0x02, 0x04, 0x00, 0x01, 0x00, 0x02})
	frames := p.Feed(f)
	if len(frames) != 1 {
		t.Fatalf("got %d frames", len(frames))
	}
	start, values, ok := frames[0].Write()
	if !ok || start != 58 || len(values) != 2 || values[0] != 1 || values[1] != 2 {
		t.Fatalf("unexpected write: %d %v %v", start, values, ok)
	}
}
