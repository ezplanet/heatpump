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

func TestSQLiteCaptureThrottleAndEvents(t *testing.T) {
	baseTime := time.Date(2026, 12, 19, 10, 0, 0, 0, time.UTC)
	capture := telemetryCapture{}
	standby := domain.Vitocal{}
	if !capture.shouldRecord(&standby, nil, baseTime) {
		t.Fatal("first complete snapshot must be recorded")
	}
	capture.markRecorded(&standby, nil, baseTime, 0)
	if capture.shouldRecord(&standby, nil, baseTime.Add(29*time.Second)) {
		t.Fatal("standby snapshot recorded before 30-second interval")
	}
	if !capture.shouldRecord(&standby, nil, baseTime.Add(30*time.Second)) {
		t.Fatal("standby snapshot not recorded at 30-second interval")
	}

	running := standby
	running.Status = domain.ON
	if !capture.shouldRecord(&running, nil, baseTime.Add(time.Second)) {
		t.Fatal("status transition must trigger immediate capture")
	}
	capture.markRecorded(&running, nil, baseTime.Add(time.Second), 0)
	if !capture.shouldRecord(&running, nil, baseTime.Add(2*time.Second)) {
		t.Fatal("running snapshot must use one-second interval")
	}
}

func TestSQLiteCaptureStateAndActiveErrorTransitions(t *testing.T) {
	at := time.Now().UTC()
	capture := telemetryCapture{}
	v := domain.Vitocal{}
	capture.markRecorded(&v, nil, at, 0)

	changed := v
	changed.ControlMode = domain.CONTROL_MODE_HEAT
	if !capture.shouldRecord(&changed, nil, at.Add(time.Millisecond)) {
		t.Fatal("control-mode change must trigger capture")
	}

	active := vitocal.Error{Index: 2, Code: 881, TimestampUTC: at}
	changed = v
	changed.Errors.Active = &active
	if !capture.shouldRecord(&changed, nil, at.Add(time.Millisecond)) {
		t.Fatal("new active error must trigger capture")
	}
	capture.markRecorded(&changed, nil, at, 0)
	active.TimestampUTC = at.Add(time.Second)
	changed.Errors.Active = &active
	if capture.shouldRecord(&changed, nil, at.Add(time.Second)) {
		t.Fatal("active-error observation timestamp alone must not trigger capture")
	}
	active.Code++
	changed.Errors.Active = &active
	if !capture.shouldRecord(&changed, nil, at.Add(time.Second)) {
		t.Fatal("active-error code change must trigger capture")
	}
}

func TestSQLiteCaptureAnalogueThresholdsAndExcludedFields(t *testing.T) {
	at := time.Now().UTC()
	capture := telemetryCapture{}
	v := domain.Vitocal{Temperatures: vitocal.Temperatures{WaterIn: "20.0"}, PressureSuction: 300, PressureCondensation: 1200, Hours: 100, CompressorHz: 400, PumpSpeed: 50, FanSpeed: 60}
	capture.markRecorded(&v, nil, at, 0)

	changed := v
	changed.Temperatures.WaterIn = "20.9"
	changed.Hours++
	changed.CompressorHz++
	changed.PumpSpeed++
	changed.FanSpeed++
	if capture.shouldRecord(&changed, nil, at.Add(time.Second)) {
		t.Fatal("sub-threshold temperature and excluded counters/speeds must not trigger capture")
	}
	changed.Temperatures.WaterIn = "21.0"
	if !capture.shouldRecord(&changed, nil, at.Add(time.Second)) {
		t.Fatal("one-degree temperature change must trigger capture")
	}
	changed = v
	changed.PressureSuction += 99
	if capture.shouldRecord(&changed, nil, at.Add(time.Second)) {
		t.Fatal("pressure change below one bar must not trigger capture")
	}
	changed.PressureSuction++
	if !capture.shouldRecord(&changed, nil, at.Add(time.Second)) {
		t.Fatal("one-bar pressure change must trigger capture")
	}
}

func TestNewHistoricalErrorForcesCapture(t *testing.T) {
	at := time.Now().UTC()
	capture := telemetryCapture{}
	v := domain.Vitocal{}
	capture.markRecorded(&v, nil, at, 0)
	capture.noteHistorical()
	if !capture.shouldRecord(&v, nil, at.Add(time.Millisecond)) {
		t.Fatal("new historical heat-pump error must trigger capture")
	}
}

func TestSQLiteCaptureDetectsEveryActiveErrorSlot(t *testing.T) {
	at := time.Now().UTC()
	capture := telemetryCapture{}
	v := domain.Vitocal{}
	baseline := map[string]uint16{"970": 881}
	capture.markRecorded(&v, baseline, at, 0)
	changedSlots := map[string]uint16{"970": 881, "971": 992}
	if !capture.shouldRecord(&v, changedSlots, at.Add(time.Millisecond)) {
		t.Fatal("change in a secondary active-error slot must trigger capture")
	}
}

func TestHistoricalErrorArrivingDuringSQLiteWriteRemainsPending(t *testing.T) {
	at := time.Now().UTC()
	capture := telemetryCapture{}
	v := domain.Vitocal{}
	capture.markRecorded(&v, nil, at, 0)
	capture.noteHistorical()
	generation := capture.beginWrite()
	capture.noteHistorical()
	capture.markRecorded(&v, nil, at.Add(time.Second), generation)
	if !capture.shouldRecord(&v, nil, at.Add(2*time.Second)) {
		t.Fatal("historical error arriving during an outstanding write must remain pending")
	}
}
