package reconcile

import "testing"

func TestParseDay(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
		ok   bool
	}{
		{"plain date", "2026-08-09", "2026-08-09", true},
		{"rfc3339 normalizes to UTC", "2026-08-09T23:30:00-05:00", "2026-08-10", true},
		{"space separated", "2026-08-09 14:00:00", "2026-08-09", true},
		{"slashes", "2026/08/09", "2026-08-09", true},
		{"padded", "  2026-08-09  ", "2026-08-09", true},
		{"an unrecognized shape is skipped, never guessed", "09/08/2026", "", false},
		{"empty", "", "", false},
		{"not a date", "yesterday", "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := parseDay(tt.in)
			if got != tt.want || ok != tt.ok {
				t.Fatalf("parseDay(%q) = %q, %v; want %q, %v", tt.in, got, ok, tt.want, tt.ok)
			}
		})
	}
}

func TestParseMoney(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want float64
		ok   bool
	}{
		{"plain", "4.72", 4.72, true},
		{"dollar sign", "$4.72", 4.72, true},
		{"thousands", "$107,640.12", 107640.12, true},
		{"trailing currency", "4.72 USD", 4.72, true},
		{"parenthesised credit is negative", "(12.50)", -12.5, true},
		{"leading minus", "-12.50", -12.5, true},
		{"grouped credit", "($1,234.50)", -1234.5, true},
		{"grouped with a leading minus", "-1,234", -1234, true},
		{"several groups", "1,234,567", 1234567, true},
		{"exponent", "1.2e-05", 1.2e-05, true},
		{"a decimal comma is not a thousands separator", "12,50", 0, false},
		{"three decimals after a zero", "0,500", 0, false},
		{"point groups with a decimal comma", "1.234,50", 0, false},
		{"four digits before the first comma", "1234,567", 0, false},
		{"a short last group", "1,234,5", 0, false},
		{"a trailing comma", "1,234,", 0, false},
		{"NaN is not an amount", "NaN", 0, false},
		{"infinity is not an amount", "Inf", 0, false},
		{"negative infinity", "-Infinity", 0, false},
		{"infinity as a credit", "(Inf)", 0, false},
		{"empty", "", 0, false},
		{"not a number", "n/a", 0, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := parseMoney(tt.in)
			if got != tt.want || ok != tt.ok {
				t.Fatalf("parseMoney(%q) = %v, %v; want %v, %v", tt.in, got, ok, tt.want, tt.ok)
			}
		})
	}
}

func TestParseCount(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want int64
		ok   bool
	}{
		{"plain", "16400", 16400, true},
		{"thousands", "1,657,000", 1657000, true},
		{"whole float", "16400.0", 16400, true},
		{"a fractional count is not a count", "16400.5", 0, false},
		{"a decimal comma is not a thousands separator", "12,5", 0, false},
		{"NaN is not a count", "NaN", 0, false},
		{"empty means the export stated none", "", 0, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := parseCount(tt.in)
			if got != tt.want || ok != tt.ok {
				t.Fatalf("parseCount(%q) = %v, %v; want %v, %v", tt.in, got, ok, tt.want, tt.ok)
			}
		})
	}
}
