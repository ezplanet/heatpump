package interpretation

import (
	"testing"
	"time"

	"heatpump/registers"
)

func TestSignedTemperatureAndRawPreservation(t *testing.T) {
	block := &registers.Block{Start: 428, Count: 1, Timestamp: time.Now(), Values: []uint16{0xff9c}}
	got := Interpret(block)["428"]
	if got.Raw != 0xff9c {
		t.Fatalf("raw value changed: %#x", got.Raw)
	}
	if got.Value != -10.0 || got.Unit != "°C" {
		t.Fatalf("unexpected interpretation: %+v", got)
	}
}

func TestKnownRegistersOnly(t *testing.T) {
	block := &registers.Block{Start: 399, Count: 50, Values: make([]uint16, 50)}
	for i := range block.Values {
		block.Values[i] = uint16(i)
	}
	got := Interpret(block)
	if _, ok := got["405"]; !ok {
		t.Fatal("DHW register 405 was not interpreted")
	}
	if _, ok := got["444"]; !ok {
		t.Fatal("flow register 444 was not interpreted")
	}
	if _, ok := got["406"]; !ok {
		t.Fatal("pressure register 406 was not interpreted")
	}
}
