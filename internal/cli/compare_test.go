package cli

import (
	"bytes"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/assaio/assaio/internal/store"
	"github.com/assaio/assaio/internal/usage"
)

// TestCompareWindowIsSymmetric guards that both compared windows span exactly N
// day-buckets. The earlier off-by-one gave the recent window N+1 buckets, biasing every
// mover's Δ upward.
func TestCompareWindowIsSymmetric(t *testing.T) {
	now := time.Date(2026, 7, 20, 15, 0, 0, 0, time.UTC)
	priorStart, cutoff := compareWindow(now, 7)

	if got := priorStart.Format("2006-01-02T15:04:05Z07:00"); got != "2026-07-07T00:00:00Z" {
		t.Fatalf("priorStart = %s, want 2026-07-07T00:00:00Z (midnight of prior's first bucket)", got)
	}
	if cutoff != "2026-07-14" {
		t.Fatalf("cutoff = %s, want 2026-07-14 (recent = today-6..today)", cutoff)
	}

	// One row per calendar day across both windows: recent and prior must get 7 each.
	var rows []store.UsageRow
	for d := range 14 {
		day := now.AddDate(0, 0, -d).Format("2006-01-02")
		rows = append(rows, store.UsageRow{Day: day, LinesAdded: 1})
	}
	recent, prior := splitByDay(rows, cutoff)
	if len(recent) != 7 || len(prior) != 7 {
		t.Fatalf("split = %d recent / %d prior, want 7 / 7 (symmetric windows)", len(recent), len(prior))
	}
}

func TestReportCompareShowsMovers(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	db := filepath.Join(t.TempDir(), "u.db")
	now := time.Now().UTC()
	seedStoreAt(t, db, []usage.Record{
		{Tool: "claude-code", SessionID: "r1", Timestamp: now.AddDate(0, 0, -2), Model: "claude-opus-4-5", InputTokens: 1000, OutputTokens: 2000, Project: "web", LinesAdded: 100, DedupeKey: "r1"},
		{Tool: "claude-code", SessionID: "p1", Timestamp: now.AddDate(0, 0, -10), Model: "claude-opus-4-5", InputTokens: 100, OutputTokens: 200, Project: "web", LinesAdded: 10, DedupeKey: "p1"},
	})
	root := NewRootCmd()
	var out bytes.Buffer
	root.SetOut(&out)
	root.SetErr(&out)
	root.SetArgs([]string{"report", "--db", db, "--since", "7d", "--compare"})
	if err := root.Execute(); err != nil {
		t.Fatal(err)
	}
	got := out.String()
	for _, want := range []string{"top movers", "web", "Δ COST"} {
		if !strings.Contains(got, want) {
			t.Fatalf("report --compare output missing %q:\n%s", want, got)
		}
	}
}

// TestCompareSaysWhenTheStoreIsYoungerThanThePriorWindow: a store that begins inside the prior
// window held only part of it, so the rise from it is the store's age and is not stated.
func TestCompareSaysWhenTheStoreIsYoungerThanThePriorWindow(t *testing.T) {
	tests := []struct {
		name      string
		oldestAgo int
		withheld  bool
	}{
		{"history begins inside the prior window", 10, true},
		{"history begins on its first day", 13, false},
		{"history reaches past it", 40, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("XDG_DATA_HOME", t.TempDir())
			t.Setenv("XDG_CONFIG_HOME", t.TempDir())
			db := filepath.Join(t.TempDir(), "u.db")
			now := time.Now().UTC()
			record := func(key string, daysAgo int, lines int64) usage.Record {
				return usage.Record{
					Tool: "claude-code", SessionID: key, Timestamp: now.AddDate(0, 0, -daysAgo), Model: "claude-opus-4-5",
					InputTokens: 1000, Project: "web", LinesAdded: lines, DedupeKey: key,
				}
			}
			seedStoreAt(t, db, []usage.Record{record("recent", 2, 100), record("oldest", tt.oldestAgo, 10)})
			for _, command := range []string{"report", "effectiveness"} {
				got, err := runCLI(t, command, "--db", db, "--since", "7d", "--compare")
				if err != nil {
					t.Fatal(err)
				}
				if said := strings.Contains(got, "Changes are withheld: this store's history begins"); said != tt.withheld {
					t.Errorf("%s: withheld = %v, want %v:\n%s", command, said, tt.withheld, got)
				}
				if rises := strings.Contains(got, " +"); rises == tt.withheld {
					t.Errorf("%s: states a rise = %v, want %v:\n%s", command, rises, !tt.withheld, got)
				}
			}
		})
	}
}

// TestCompareReadsEachSourcesOwnHistory: months of one source's logs say nothing about how far
// back another's reach, so a project worked on only with the younger source states no change.
func TestCompareReadsEachSourcesOwnHistory(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	db := filepath.Join(t.TempDir(), "u.db")
	now := time.Now().UTC()
	record := func(tool, project string, daysAgo int) usage.Record {
		key := tool + project + strconv.Itoa(daysAgo)
		return usage.Record{
			Tool: tool, SessionID: key, Timestamp: now.AddDate(0, 0, -daysAgo), Model: "claude-opus-4-5",
			InputTokens: 1_000_000, Project: project, LinesAdded: 10, DedupeKey: key,
		}
	}
	seedStoreAt(t, db, []usage.Record{
		record("codex", "older", 90), record("codex", "older", 2), record("claude-code", "younger", 5),
	})
	for _, command := range []string{"report", "effectiveness"} {
		t.Run(command, func(t *testing.T) {
			got, err := runCLI(t, command, "--db", db, "--since", "7d", "--compare")
			if err != nil {
				t.Fatal(err)
			}
			for project, rises := range map[string]bool{"older": true, "younger": false} {
				for _, line := range strings.Split(got, "\n") {
					if strings.Contains(line, " "+project+" ") && strings.Contains(line, "+") != rises {
						t.Errorf("%s states a rise = %v, want %v:\n%s", project, !rises, rises, got)
					}
				}
			}
			since := "claude-code (from " + now.AddDate(0, 0, -5).Format(time.DateOnly) + ")"
			if strings.Count(got, "Changes are withheld") != 1 || !strings.Contains(got, since) {
				t.Errorf("want the reason once, naming %q:\n%s", since, got)
			}
		})
	}
}

func TestSplitByDayPartitionsAtCutoff(t *testing.T) {
	rows := []store.UsageRow{
		{Day: "2026-07-16", Project: "recent"},
		{Day: "2026-07-10", Project: "recent"},
		{Day: "2026-07-09", Project: "prior"},
		{Day: "2026-07-01", Project: "prior"},
	}
	recent, prior := splitByDay(rows, "2026-07-10")
	if len(recent) != 2 || len(prior) != 2 {
		t.Fatalf("split at cutoff 2026-07-10 = %d recent, %d prior; want 2/2", len(recent), len(prior))
	}
	for _, r := range recent {
		if r.Project != "recent" {
			t.Fatalf("recent side has a prior row: %+v", r)
		}
	}
}
