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
