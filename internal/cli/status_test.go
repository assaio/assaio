package cli

import (
	"bytes"
	"context"
	"strings"
	"testing"
	"time"

	"github.com/assaio/assaio/internal/paths"
	"github.com/assaio/assaio/internal/store"
	"github.com/assaio/assaio/internal/usage"
)

func TestStatusEmptyStore(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	root := NewRootCmd()
	var out bytes.Buffer
	root.SetOut(&out)
	root.SetErr(&out)
	root.SetArgs([]string{"status"})
	if err := root.Execute(); err != nil {
		t.Fatal(err)
	}
	s := out.String()
	if !strings.Contains(s, "0 record") {
		t.Fatalf("status output = %q", s)
	}
	if !strings.Contains(s, "No usage yet") || !strings.Contains(s, "backfill") {
		t.Fatalf("empty store must show the rich backfill hint: %q", s)
	}
}

func TestStatusDashboardWithData(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())

	dbPath, err := paths.DBPath()
	if err != nil {
		t.Fatal(err)
	}
	if err := ensureParent(dbPath); err != nil {
		t.Fatal(err)
	}
	st, err := store.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	_, err = st.Insert(context.Background(), []usage.Record{
		{
			Tool: "claude-code", SessionID: "s1", Timestamp: now, Model: "claude-opus-4-5",
			InputTokens: 1000, OutputTokens: 500, Project: "web", DedupeKey: "1", LinesAdded: 100,
		},
		{
			Tool: "codex", SessionID: "s2", Timestamp: now.AddDate(0, 0, -20), Model: "claude-opus-4-5",
			InputTokens: 300, OutputTokens: 150, Project: "infra", DedupeKey: "2", LinesAdded: 30,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}

	root := NewRootCmd()
	var out bytes.Buffer
	root.SetOut(&out)
	root.SetErr(&out)
	root.SetArgs([]string{"status"})
	if err := root.Execute(); err != nil {
		t.Fatal(err)
	}
	s := out.String()
	for _, want := range []string{
		"2 record", "projects", "days of history",
		"Hot", "web",
		"Going stale", "infra",
		"directional", "never a per-person metric",
		"rework:", "thrash proxy", "within-session",
		"Sessions", "2 sessions", "turns", "active work", "peak context",
		"produced code", "conversational", "active day",
	} {
		if !strings.Contains(s, want) {
			t.Fatalf("status dashboard missing %q: %s", want, s)
		}
	}
}

// TestStatusReadsSessionsOverTheScopeAnalyzeUses: a scripted one-shot run has no second turn and
// no edit, so it may not enter a session figure, and the line says how much was left out.
func TestStatusReadsSessionsOverTheScopeAnalyzeUses(t *testing.T) {
	now := time.Now().UTC()
	turn := func(key, session, entrypoint string) usage.Record {
		return usage.Record{
			Tool: "claude-code", SessionID: session, Timestamp: now, Model: "claude-opus-4-5", Entrypoint: entrypoint,
			InputTokens: 10, OutputTokens: 5, Project: "web", DedupeKey: key, Edits: 1, Granularity: "turn",
		}
	}
	scripted := []usage.Record{turn("a", "sdk1", "sdk-py"), turn("b", "sdk2", "sdk-py"), turn("c", "ide", "vscode")}
	for _, tc := range []struct {
		name         string
		records      []usage.Record
		want, absent []string
	}{
		{
			"terminal beside scripted",
			append([]usage.Record{turn("1", "person", "cli"), turn("2", "person", "cli"), turn("3", "person", "cli")}, scripted...),
			[]string{"1 terminal sessions · median 3 turns", "1 of 4 in this window. That leaves out 3 (75%)", "2 started by a script or an SDK caller", `1 with a start this build does not recognize`, `"vscode"`},
			[]string{"4 sessions"},
		},
		{
			"nothing in scope", scripted,
			[]string{"— Scope of the session figures", "0 of 3 in this window. That leaves out 3 (100%)"},
			[]string{"No sessions in this window", "median"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("XDG_DATA_HOME", t.TempDir())
			t.Setenv("XDG_CONFIG_HOME", t.TempDir())
			dbPath, err := paths.DBPath()
			if err != nil {
				t.Fatal(err)
			}
			if err := ensureParent(dbPath); err != nil {
				t.Fatal(err)
			}
			st, err := store.Open(dbPath)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := st.Insert(context.Background(), tc.records); err != nil {
				t.Fatal(err)
			}
			if err := st.Close(); err != nil {
				t.Fatal(err)
			}
			root := NewRootCmd()
			var out bytes.Buffer
			root.SetOut(&out)
			root.SetErr(&out)
			root.SetArgs([]string{"status"})
			if err := root.Execute(); err != nil {
				t.Fatal(err)
			}
			for _, want := range tc.want {
				if !strings.Contains(out.String(), want) {
					t.Errorf("status misses %q:\n%s", want, out.String())
				}
			}
			for _, absent := range tc.absent {
				if strings.Contains(out.String(), absent) {
					t.Errorf("status says %q:\n%s", absent, out.String())
				}
			}
		})
	}
}
