package attribution

import (
	"slices"
	"testing"
)

// identityBlind is the engine before a clone's identity was read: every commit judged alike.
func identityBlind(f *Fixture) Links {
	results := Match(fixtureSessions(f), f.Commits, f.Confirmed, epoch.Add(7*day), Authorship{})
	if f.Changes != nil {
		LinkChanges(results, f.Commits, f.Changes)
	}
	return linksFrom(results)
}

// everyOtherAddressIsATeammate drops every commit not under the configured address, including the
// ones a forge wrote under an address it chose.
func everyOtherAddressIsATeammate(f *Fixture) Links {
	return identityEngine(f, func(c *Candidate) bool { return c.Identity == authorConfigured })
}

// ownOutranksUnknown keeps a forge-landed commit under another address only while no candidate
// carries the configured one: it lets identity choose between the candidates left.
func ownOutranksUnknown(f *Fixture) Links {
	results := Match(fixtureSessions(f), f.Commits, f.Confirmed, epoch.Add(7*day), f.Authorship)
	for i := range results {
		own := slices.ContainsFunc(results[i].Candidates, func(c Candidate) bool { return c.Identity == authorConfigured })
		if own {
			results[i].Candidates = slices.DeleteFunc(results[i].Candidates, func(c Candidate) bool { return c.Identity != authorConfigured })
			results[i].Ambiguous = len(results[i].Candidates) > 1
		}
	}
	return linksFrom(results)
}

func identityEngine(f *Fixture, keep func(*Candidate) bool) Links {
	results := Match(fixtureSessions(f), f.Commits, f.Confirmed, epoch.Add(7*day), f.Authorship)
	for i := range results {
		results[i].Candidates = slices.DeleteFunc(results[i].Candidates, func(c Candidate) bool { return !keep(&c) })
		results[i].Ambiguous = len(results[i].Candidates) > 1
	}
	return linksFrom(results)
}

// Each stand-in gets one thing about identity wrong: ignoring it, trusting an address a forge
// chose, or letting it rank. If one ever passes the scenario written against it, that scenario has
// stopped defending anything.
func TestEnginesThatMisreadIdentityFailTheIdentityScenarios(t *testing.T) {
	for _, tt := range []struct {
		scenario, engine string
		run              func(*Fixture) Links
	}{
		{"teammate-commit-in-window", "no identity", identityBlind},
		{"teammate-commits-only", "no identity", identityBlind},
		{"teammate-rebase-merge", "no identity", identityBlind},
		{"teammate-commit-replayed-into-own-change", "no identity", identityBlind},
		{"squash-landed-after-the-session", "every other address as a teammate", everyOtherAddressIsATeammate},
		{"squash-under-a-forge-chosen-address", "every other address as a teammate", everyOtherAddressIsATeammate},
		{"squash-under-a-forge-chosen-address", "the configured address as a ranking", ownOutranksUnknown},
	} {
		t.Run(tt.scenario+"/"+tt.engine, func(t *testing.T) {
			s, ok := Get(tt.scenario)
			if !ok {
				t.Fatalf("scenario %q is missing", tt.scenario)
			}
			f := buildOrSkip(t, &s)
			if len(Check(&s, &f, tt.run(&f))) == 0 {
				t.Fatalf("an engine reading %s passed a scenario written to defeat it", tt.engine)
			}
		})
	}
}

// A fixture that says it has no configured identity must reach the engine that way, or the two
// scenarios resting on it would pass for a reason other than the one they state.
func TestTheFixturesCarryTheIdentityTheyClaim(t *testing.T) {
	for _, tt := range []struct {
		scenario, basis string
		own, other      []string
	}{
		{"overlapping-users", IdentityNotConfigured, nil, nil},
		{"two-authors-one-change", IdentityNotConfigured, nil, nil},
		{"teammate-commit-in-window", IdentityConfigured, []string{"c1"}, []string{"theirs"}},
		{"shared-identity", IdentityConfigured, []string{"c1", "c2"}, nil},
		{"squash-under-a-forge-chosen-address", IdentityConfigured, []string{"sq-a"}, []string{"sq-b"}},
		{"squash-landed-after-the-session", IdentityConfigured, nil, []string{"sq"}},
	} {
		t.Run(tt.scenario, func(t *testing.T) {
			s, ok := Get(tt.scenario)
			if !ok {
				t.Fatalf("scenario %q is missing", tt.scenario)
			}
			f := buildOrSkip(t, &s)
			if f.Authorship.Basis != tt.basis {
				t.Fatalf("basis = %q, want %q", f.Authorship.Basis, tt.basis)
			}
			for _, tag := range tt.own {
				if !f.Authorship.Own[f.Hash(tag)] {
					t.Errorf("%s is not under the configured identity", tag)
				}
			}
			for _, tag := range tt.other {
				if f.Authorship.Own[f.Hash(tag)] {
					t.Errorf("%s is under the configured identity", tag)
				}
			}
		})
	}
}
