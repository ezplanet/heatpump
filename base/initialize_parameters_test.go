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
