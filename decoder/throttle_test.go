package decoder

import (
	"testing"

	"heatpump/domain/vitocal"
)

func TestHasActiveError(t *testing.T) {
	tests := []struct {
		name string
		errs vitocal.Errors
		want bool
	}{
		{name: "no errors", want: false},
		{name: "slot 1", errs: vitocal.Errors{Error1: 1}, want: true},
		{name: "slot 2", errs: vitocal.Errors{Error2: 12}, want: true},
		{name: "slot 3", errs: vitocal.Errors{Error3: 23}, want: true},
		{name: "slot 4", errs: vitocal.Errors{Error4: 34}, want: true},
		{name: "slot 5", errs: vitocal.Errors{Error5: 45}, want: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := hasActiveError(tt.errs); got != tt.want {
				t.Fatalf("hasActiveError() = %v, want %v", got, tt.want)
			}
		})
	}
}
