package decoder

import (
	"encoding/json"
	"testing"
	"time"

	"heatpump/base"
	"heatpump/domain"
	"heatpump/domain/vitocal"
	"heatpump/registers"
)

func TestDecodeHistoricalError(t *testing.T) {
	values := []uint16{154, 3, 881, 27411, 55072}
	event, ok := decodeHistoricalError(values)
	if !ok {
		t.Fatal("expected five-word record to decode")
	}
	if event.Unknown1 == nil || *event.Unknown1 != 154 || event.Index != 3 || event.Code != 881 {
		t.Fatalf("unexpected decoded fields: %+v", event)
	}
	want := time.Date(2026, 12, 5, 9, 19, 28, 0, time.UTC)
	if !event.TimestampUTC.Equal(want) {
		t.Fatalf("timestamp = %s, want %s", event.TimestampUTC, want)
	}
}

func TestDecodeHistoricalErrorRejectsWrongLength(t *testing.T) {
	if _, ok := decodeHistoricalError([]uint16{154, 3, 881, 27411}); ok {
		t.Fatal("expected wrong-length record to be rejected")
	}
}

func TestErrorsJSONShape(t *testing.T) {
	noErrors, err := json.Marshal(domain.Vitocal{}.Errors)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := string(noErrors), `{"active":null,"historical":null}`; got != want {
		t.Fatalf("no-error JSON = %s, want %s", got, want)
	}

	active := vitocal.Error{Index: 2, Code: 1234, TimestampUTC: time.Date(2026, 12, 19, 9, 15, 0, 0, time.UTC)}
	activeJSON, err := json.Marshal(vitocal.Errors{Active: &active})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := string(activeJSON), `{"active":{"index":2,"code":1234,"timestamp_utc":"2026-12-19T09:15:00Z"},"historical":null}`; got != want {
		t.Fatalf("active-error JSON = %s, want %s", got, want)
	}

	unknown1 := uint16(0)
	historical := vitocal.Error{Index: 3, Code: 1234, TimestampUTC: time.Date(2026, 12, 18, 16, 42, 0, 0, time.UTC), Unknown1: &unknown1}
	historicalJSON, err := json.Marshal(vitocal.Errors{Historical: &historical})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := string(historicalJSON), `{"active":null,"historical":{"index":3,"code":1234,"timestamp_utc":"2026-12-18T16:42:00Z","unknown_1":0}}`; got != want {
		t.Fatalf("historical-error JSON = %s, want %s", got, want)
	}
}

func TestTelemetryThrottleUsesRunningIntervalForActiveError(t *testing.T) {
	active := vitocal.Error{Index: 1, Code: 881, TimestampUTC: time.Now().UTC()}
	cases := []struct {
		name string
		v    domain.Vitocal
		want float64
	}{
		{name: "standby without error", v: domain.Vitocal{}, want: base.StandbyThrottleSeconds},
		{name: "running", v: domain.Vitocal{Status: domain.ON}, want: base.RunningThrottleSeconds},
		{name: "standby with active error", v: domain.Vitocal{Errors: vitocal.Errors{Active: &active}}, want: base.RunningThrottleSeconds},
		{name: "running with active error", v: domain.Vitocal{Status: domain.ON, Errors: vitocal.Errors{Active: &active}}, want: base.RunningThrottleSeconds},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := telemetryThrottleSeconds(&tc.v); got != tc.want {
				t.Fatalf("throttle = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestTemperatureJSONUsesDomesticHotWater(t *testing.T) {
	data, err := json.Marshal(vitocal.Temperatures{DomesticHotWater: "48.2"})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := string(data), `{"water_in":"","water_out":"","domestic_hot_water":"48.2","external":"","compressor_in":"","compressor_out":""}`; got != want {
		t.Fatalf("temperature JSON = %s, want %s", got, want)
	}
}

func TestDecodeActiveErrorUsesFirstNonZeroRegister(t *testing.T) {
	at := time.Date(2026, 12, 19, 9, 15, 0, 0, time.UTC)
	block := &registers.Block{Start: 970, Count: 5, Timestamp: at, Values: []uint16{0, 1234, 0, 0, 0}}
	var v domain.Vitocal
	decodeErrors(&v, block)
	if v.Errors.Active == nil {
		t.Fatal("expected active error")
	}
	if v.Errors.Active.Index != 2 || v.Errors.Active.Code != 1234 || !v.Errors.Active.TimestampUTC.Equal(at) {
		t.Fatalf("unexpected active error: %+v", v.Errors.Active)
	}
	if v.Errors.Active.Unknown1 != nil {
		t.Fatalf("active error must not contain unknown_1: %+v", v.Errors.Active)
	}
}
