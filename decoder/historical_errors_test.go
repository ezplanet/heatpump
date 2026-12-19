package decoder

import (
	"testing"
	"time"

	"heatpump/domain/vitocal"
)

func TestDecodeHistoricalError(t *testing.T) {
	values := []uint16{154, 0, 881, 27411, 55072}
	event, ok := decodeHistoricalError(0, true, values)
	if !ok {
		t.Fatal("expected five-word record to decode")
	}
	if event.Unknown != 154 || event.Index != 0 || event.Code != 881 {
		t.Fatalf("unexpected decoded fields: %+v", event)
	}
	want := time.Date(2026, 12, 5, 9, 19, 28, 0, time.UTC)
	if !event.TimestampUTC.Equal(want) {
		t.Fatalf("timestamp = %s, want %s", event.TimestampUTC, want)
	}
	if event.UnixTimestamp != 1796462368 || event.TimestampRaw != [2]uint16{27411, 55072} {
		t.Fatalf("timestamp raw conversion incorrect: %+v", event)
	}
	if event.Raw != [5]uint16{154, 0, 881, 27411, 55072} {
		t.Fatalf("raw record not preserved: %v", event.Raw)
	}
}

func TestDecodeHistoricalErrorRejectsWrongLength(t *testing.T) {
	if _, ok := decodeHistoricalError(0, false, []uint16{154, 0, 881, 27411}); ok {
		t.Fatal("expected wrong-length record to be rejected")
	}
}

func TestAppendHistoricalErrorDeduplicates(t *testing.T) {
	e := vitocal.HistoricalError{Selector: 1, SelectorKnown: true, Index: 1, Code: 881, UnixTimestamp: 1790390166}
	got := appendHistoricalError(nil, e)
	got = appendHistoricalError(got, e)
	if len(got) != 1 {
		t.Fatalf("got %d events, want 1", len(got))
	}
	e.Selector = 2
	got = appendHistoricalError(got, e)
	if len(got) != 2 {
		t.Fatalf("different selector should be retained; got %d events", len(got))
	}
}
