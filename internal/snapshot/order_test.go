package snapshot_test

import (
	"cmp"
	"context"
	"slices"
	"testing"

	"github.com/assaio/assaio/internal/snapshot"
)

func TestRecordsAreOrderedByTheirPublishedFields(t *testing.T) {
	st := fixtureStore(t)
	// Same instant as the first fixture turn, so tool and key decide.
	tie := claudeTurn("s-tie", "raw-tie-1", keyFirst, 0)
	reread(t, st, tie, claudeTurn("s-tie", "raw-tie-2", keyFirst, 0))
	snap, err := snapshot.Take(context.Background(), st, &snapshot.Options{Since: since, Now: clock})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.IsSortedFunc(snap.Usage, func(a, b snapshot.Usage) int {
		return cmp.Or(cmp.Compare(a.Ts, b.Ts), cmp.Compare(a.Tool, b.Tool), cmp.Compare(a.Key, b.Key))
	}) {
		t.Error("usage records are not in (ts, tool, key) order")
	}
	if !slices.IsSortedFunc(snap.Sessions, func(a, b snapshot.Session) int {
		return cmp.Or(cmp.Compare(a.FirstTs, b.FirstTs), cmp.Compare(a.Tool, b.Tool), cmp.Compare(a.Session, b.Session))
	}) {
		t.Error("sessions are not in (firstTs, tool, session) order")
	}
}

func TestChosenNamesPassThroughTheRenamers(t *testing.T) {
	mark := func(kind string) func(string) string { return func(s string) string { return kind + ":" + s } }
	snap, err := snapshot.Take(context.Background(), fixtureStore(t), &snapshot.Options{
		Since: since, Now: clock, Project: mark("p"), Label: mark("l"),
	})
	if err != nil {
		t.Fatal(err)
	}
	names := map[string]string{}
	for i := range snap.Usage {
		u := &snap.Usage[i]
		names[u.Session] = deref(u.Project) + "|" + deref(u.Labels.Skill) + "|" + deref(u.Labels.Agent)
	}
	for session, want := range map[string]string{
		"s-first": "p:api|l:code-review|null", "s-second": "p:api (2)|null|null",
		"s-shared": "p:api (?)|null|l:explorer", "s-agy": "null|null|null",
	} {
		if names[session] != want {
			t.Errorf("%s names = %q, want %q", session, names[session], want)
		}
	}
	for i := range snap.Sessions {
		if s := &snap.Sessions[i]; s.Session == "s-first" && deref(s.Project) != "p:api" {
			t.Errorf("session project = %q, want it renamed", deref(s.Project))
		}
	}
}

func deref(s *string) string {
	if s == nil {
		return "null"
	}
	return *s
}
