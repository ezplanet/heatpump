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

package base

import "testing"

func TestStringOrDefault(t *testing.T) {
	tests := []struct {
		name, value, fallback, want string
	}{
		{"configured", "custom", "default", "custom"},
		{"empty", "", "default", "default"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := stringOrDefault(tt.value, tt.fallback); got != tt.want {
				t.Fatalf("stringOrDefault() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestLogOutputOrDefaultPreservesFilePathCase(t *testing.T) {
	tests := []struct{ input, want string }{
		{"", "stderr"},
		{"STDOUT", "stdout"},
		{"StDeRr", "stderr"},
		{"/var/log/HeatPump/Service.LOG", "/var/log/HeatPump/Service.LOG"},
	}
	for _, tt := range tests {
		if got := logOutputOrDefault(tt.input, "stderr"); got != tt.want {
			t.Errorf("logOutputOrDefault(%q) = %q, want %q", tt.input, got, tt.want)
		}
	}
}
