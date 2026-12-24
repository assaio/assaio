package reconcile

import (
	"strings"
	"testing"
)

func TestReconcileAcceptsOnlyUSD(t *testing.T) {
	tests := []struct {
		name      string
		rows      string
		want      string
		wantNamed string
	}{
		{"every row in USD", "2026-08-01,10,USD\n2026-08-01,5,usd\n", "USD", ""},
		{"no currency stated", "2026-08-01,10,\n", "", ""},
		{"wholly foreign", "2026-08-01,10,EUR\n", "", "EUR"},
		{"a foreign row after a USD one", "2026-08-01,10,USD\n2026-08-01,100,EUR\n", "", "EUR, USD"},
		{"a foreign row after a blank one", "2026-08-01,10,\n2026-08-01,100,GBP\n", "", "GBP"},
		{"a foreign row whose amount is unreadable", "2026-08-01,10,USD\n2026-08-01,\"12,50\",EUR\n", "", "EUR, USD"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			exp, err := ReadFile(writeTemp(t, "usage.csv", "date,cost,currency\n"+tt.rows), nil)
			if err != nil {
				t.Fatalf("ReadFile: %v", err)
			}
			start, end := window("2026-08-01")
			res, err := Reconcile(exp, nil, start, end)
			if tt.wantNamed != "" {
				if err == nil || !strings.Contains(err.Error(), "export is in "+tt.wantNamed+";") {
					t.Fatalf("err = %v, want a refusal naming %s", err, tt.wantNamed)
				}
				return
			}
			if err != nil {
				t.Fatalf("Reconcile: %v", err)
			}
			if res.Currency != tt.want {
				t.Fatalf("currency = %q, want %q", res.Currency, tt.want)
			}
		})
	}
}
