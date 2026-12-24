package digest

import "testing"

func TestASmallChangeKeepsItsDirection(t *testing.T) {
	tests := []struct {
		name     string
		was, now float64
		want     string
	}{
		{"a fall too small to round", 1000, 999, "-<1%"},
		{"a rise too small to round", 1000, 1001, "+<1%"},
		{"an exact half percent", 200, 199, "-<1%"},
		{"no change", 50, 50, "0%"},
		{"the smallest fall with a size", 1000, 994, "-1%"},
		{"the smallest rise with a size", 1000, 1006, "+1%"},
		{"to nothing", 50, 0, "-100%"},
		{"from nothing", 0, 50, "up from 0"},
		{"nothing on either side", 0, 0, "—"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := relativeFloat(tt.was, tt.now); got != tt.want {
				t.Errorf("relativeFloat(%v, %v) = %q, want %q", tt.was, tt.now, got, tt.want)
			}
		})
	}
}
