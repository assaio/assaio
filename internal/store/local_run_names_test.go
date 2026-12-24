package store

import (
	"testing"
	"time"

	"github.com/assaio/assaio/internal/usage"
)

// TestNamesSettleTheSameInEveryOrder: which carrier the walk reaches first is an accident of file
// names, so it may not decide a turn's model, project or branch. The stale row is what an older
// build stored; a carrier whose directory is gone offers no project. The partial passes leave that
// carrier out: a guess that created the row looks like any other name until a rebuild.
func TestNamesSettleTheSameInEveryOrder(t *testing.T) {
	named := func(session, model, project, subpath, key, branch, skill string) usage.Record {
		r := carrier{session, 1, 1}.record()
		r.Model, r.Project, r.Subpath, r.RepoKey = model, project, subpath, key
		r.GitBranch, r.Skill, r.Entrypoint = branch, skill, "cli"
		return r
	}
	guessed := named("s3", "", "zzz-gone", "", "", "", "")
	guessed.ProjectGuessed = true
	recs := []usage.Record{
		named("s1", "m1", "api", "cmd", "k1", "main", ""),
		named("s2", "m1", "api", "", "", "topic", "review"),
		guessed,
	}
	recs[1].Timestamp = recs[0].Timestamp.Add(time.Minute)
	stale := named("s1", "zz-old", "zz-old", "old", "k9", "zz-old", "zz-old")

	every := [][]int{{0, 1, 2}, {0, 2, 1}, {1, 0, 2}, {1, 2, 0}, {2, 0, 1}, {2, 1, 0}}
	for _, pass := range []struct {
		name    string
		orders  [][]int
		rebuild bool
		stale   []usage.Record
	}{
		{"a rebuild over a stale row", every, true, []usage.Record{stale}},
		{"a rebuild into an empty store", every, true, nil},
		{"partial passes, one file each", [][]int{{0, 1}, {1, 0}}, false, nil},
	} {
		t.Run(pass.name, func(t *testing.T) {
			var want watchedRow
			for i, order := range pass.orders {
				st := openTempStore(t)
				offerAll(t, st, true, pass.stale...)
				var offers []usage.Record
				for _, at := range order {
					offers = append(offers, recs[at])
				}
				if pass.rebuild {
					offerAll(t, st, true, offers...)
				} else {
					for _, r := range offers {
						offerAll(t, st, false, r)
					}
				}
				got := readWatched(t, st, "k1")
				if i == 0 {
					want = got
					if got.project != "api" || got.model != "m1" || got.branch != "topic" || got.skill != "review" || got.subpath != "cmd" {
						t.Fatalf("settled at %+v", got)
					}
				}
				if got != want {
					t.Errorf("order %v settles at %+v, order 0 at %+v", order, got, want)
				}
			}
		})
	}
}

// TestAnUnchangedRebuildReportsNothing: two carriers that disagree on every watched column, read
// again with nothing changed on disk.
func TestAnUnchangedRebuildReportsNothing(t *testing.T) {
	a := carrier{"s1", 4, 3}.record()
	a.Project, a.GitBranch, a.Entrypoint, a.Skill = "api", "main", "cli", "review"
	b := carrier{"s2", 1, 0}.record()
	b.Project, b.GitBranch, b.Entrypoint, b.Model = "web", "topic", "sdk-py", "m2"
	b.Timestamp = a.Timestamp.Add(time.Minute)
	for _, order := range [][]usage.Record{{a, b}, {b, a}} {
		st := openTempStore(t)
		offerAll(t, st, true, order...)
		for _, again := range [][]usage.Record{order, {order[1], order[0]}} {
			if w := offerAll(t, st, true, again...); w != (Restated{}) {
				t.Errorf("an unchanged rebuild reports %+v", w)
			}
		}
	}
}

// TestANewCarrierIsReportedWhateverItsPlace: a change a later file of the pass makes to a row the
// store already held is as real as one the first file makes.
func TestANewCarrierIsReportedWhateverItsPlace(t *testing.T) {
	a := carrier{"s1", 4, 3}.record()
	a.GitBranch = "main"
	b := carrier{"s2", 4, 0}.record()
	b.GitBranch = "topic"
	for _, order := range [][]usage.Record{{a, b}, {b, a}} {
		st := openTempStore(t)
		offerAll(t, st, true, a)
		if w := offerAll(t, st, true, order...); w.Lowered != 0 || w.Identity != (IdentityChanges{Rows: 1, Branch: 1}) {
			t.Errorf("restated = %+v, want one changed branch", w)
		}
	}
}

// TestOtherSourcesReplaceTheirNamesAndCountersInAnyPass: a Cline task that is still running can get a
// new model name from its sidecar, and only that task's own files carry the turn.
func TestOtherSourcesReplaceTheirNamesAndCountersInAnyPass(t *testing.T) {
	st := openTempStore(t)
	r := carrier{"s1", 4, 3}.record()
	r.Tool, r.Model = "cline", "z-model"
	offerAll(t, st, true, r)
	r.Model, r.LinesAdded = "a-model", 1
	if w := offerAll(t, st, false, r); w.Identity.Model != 1 || w.Lowered != 1 {
		t.Errorf("restated = %+v, want one changed model and one lowered row", w)
	}
	if got := readWatched(t, st, "k1").model; got != "a-model" {
		t.Errorf("model = %q, want the sidecar's current a-model", got)
	}
	if _, _, lines := storedTurn(t, st); lines != 1 {
		t.Errorf("lines = %d, want the re-read's 1", lines)
	}
}
