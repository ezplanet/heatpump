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
	"math"
	"strconv"
	"sync"
	"time"

	"heatpump/base"
	"heatpump/domain"
	"heatpump/domain/vitocal"
)

// telemetryCapture remembers the last cycle successfully committed by SQLite.
// The baseline is not advanced for cycles that are not selected, fail to enqueue,
// or fail in the asynchronous writer after its retry attempts.
type telemetryCapture struct {
	mu                   sync.Mutex
	lastRecordedAt       time.Time
	last                 domain.Vitocal
	lastErrorSlots       [5]uint16
	haveLast             bool
	writePending         bool
	historicalPending    bool
	historicalGeneration uint64
}

func (c *telemetryCapture) shouldRecord(v *domain.Vitocal, raw map[string]uint16, at time.Time) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.writePending {
		return false
	}
	if !c.haveLast || c.historicalPending || telemetryStateChanged(&c.last, v) ||
		activeErrorChanged(c.last.Errors.Active, v.Errors.Active) ||
		activeErrorSlotsChanged(c.lastErrorSlots, raw) ||
		telemetryAnalogueChanged(&c.last, v) {
		return true
	}
	return at.Sub(c.lastRecordedAt).Seconds() >= telemetryThrottleSeconds(v)
}

// beginWrite reserves one outstanding cycle write and returns the historical-event generation included in it.
func (c *telemetryCapture) beginWrite() uint64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.writePending = true
	return c.historicalGeneration
}

func (c *telemetryCapture) recordFailed() {
	c.mu.Lock()
	c.writePending = false
	c.mu.Unlock()
}

func (c *telemetryCapture) noteHistorical() {
	c.mu.Lock()
	c.historicalPending = true
	c.historicalGeneration++
	c.mu.Unlock()
}

// markRecorded advances the baseline only after the asynchronous SQLite writer commits the snapshot.
func (c *telemetryCapture) markRecorded(v *domain.Vitocal, raw map[string]uint16, at time.Time, historicalGeneration uint64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.last = cloneTelemetry(*v)
	c.lastErrorSlots = readActiveErrorSlots(raw)
	c.lastRecordedAt = at
	c.haveLast = true
	c.writePending = false
	if c.historicalGeneration == historicalGeneration {
		c.historicalPending = false
	}
}

func cloneTelemetry(v domain.Vitocal) domain.Vitocal {
	if v.Errors.Active != nil {
		e := *v.Errors.Active
		v.Errors.Active = &e
	}
	if v.Errors.Historical != nil {
		e := *v.Errors.Historical
		v.Errors.Historical = &e
	}
	return v
}

func telemetryStateChanged(a, b *domain.Vitocal) bool {
	return a.Status != b.Status ||
		a.ControlMode != b.ControlMode ||
		a.Mode != b.Mode ||
		a.CompressorStatus != b.CompressorStatus ||
		a.PumpStatus != b.PumpStatus ||
		a.Defrost != b.Defrost ||
		a.CompressorThrust != b.CompressorThrust ||
		a.CrankcaseHeater != b.CrankcaseHeater
}

func readActiveErrorSlots(raw map[string]uint16) [5]uint16 {
	var slots [5]uint16
	for i := range slots {
		slots[i] = raw[strconv.Itoa(970+i)]
	}
	return slots
}

func activeErrorSlotsChanged(previous [5]uint16, raw map[string]uint16) bool {
	return previous != readActiveErrorSlots(raw)
}

func activeErrorChanged(a, b *vitocal.Error) bool {
	if a == nil || b == nil {
		return a != b
	}
	return a.Index != b.Index || a.Code != b.Code
}

func telemetryAnalogueChanged(a, b *domain.Vitocal) bool {
	for _, pair := range [][2]string{
		{a.Temperatures.WaterIn, b.Temperatures.WaterIn},
		{a.Temperatures.WaterOut, b.Temperatures.WaterOut},
		{a.Temperatures.DomesticHotWater, b.Temperatures.DomesticHotWater},
		{a.Temperatures.External, b.Temperatures.External},
		{a.Temperatures.CompressorIn, b.Temperatures.CompressorIn},
		{a.Temperatures.CompressorOut, b.Temperatures.CompressorOut},
	} {
		if exceedsThreshold(pair[0], pair[1], 1.0) {
			return true
		}
	}
	// Pressure fields are stored in hundredths of a bar (displayed as /100).
	if math.Abs(float64(a.PressureSuction-b.PressureSuction)) >= 100 ||
		math.Abs(float64(a.PressureCondensation-b.PressureCondensation)) >= 100 {
		return true
	}
	return false
}

func exceedsThreshold(oldValue, newValue string, threshold float64) bool {
	old, oldErr := strconv.ParseFloat(oldValue, 64)
	new, newErr := strconv.ParseFloat(newValue, 64)
	if oldErr != nil || newErr != nil {
		return oldValue != newValue
	}
	return math.Abs(new-old) >= threshold
}

func telemetryThrottleSeconds(v *domain.Vitocal) float64 {
	if v.Status == domain.ON || v.PumpStatus == domain.ON || v.Errors.Active != nil {
		return base.RunningThrottleSeconds
	}
	return base.StandbyThrottleSeconds
}
