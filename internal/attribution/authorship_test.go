package attribution

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/assaio/assaio/internal/event"
)

func configured(own ...string) Authorship {
	a := Authorship{Basis: IdentityConfigured, Own: map[string]bool{}}
	for _, id := range own {
		a.Own[id] = true
	}
	return a
}

func TestIdentityRules(t *testing.T) {
	session := Session{ID: "s1", Project: "repo", StartedAt: epoch, EndedAt: epoch.Add(hour)}
	inside, after := epoch.Add(30*time.Minute), epoch.Add(2*hour)
	tests := []struct {
		name                       string
		commits                    []event.Event
		authorship                 Authorship
		status, confidence, reason string
		candidates, alternatives   map[string]string
	}{
		{
			"another identity's commit inside the session is set aside, not matched",
			[]event.Event{commitEvent("theirs", inside)},
			configured(),
			statusUnmatched, confidenceInsufficient, ReasonOtherIdentityOnly,
			nil,
			map[string]string{"theirs": authorOther},
		},
		{
			"the session keeps its own commit and the teammate's stays visible",
			[]event.Event{commitEvent("mine", after), commitEvent("theirs", after.Add(time.Minute))},
			configured("mine"),
			statusMatched, confidenceLow, "",
			map[string]string{"mine": authorConfigured},
			map[string]string{"theirs": authorOther},
		},
		{
			"a configured address never raises confidence: an overlap stays medium",
			[]event.Event{commitEvent("mine", inside)},
			configured("mine"),
			statusMatched, confidenceMedium, "",
			map[string]string{"mine": authorConfigured},
			nil,
		},
		{
			"two commits under the configured address stay ambiguous",
			[]event.Event{commitEvent("a", after), commitEvent("b", after.Add(time.Minute))},
			configured("a", "b"),
			statusAmbiguous, confidenceInsufficient, "competing-following-commit-candidates",
			map[string]string{"a": authorConfigured, "b": authorConfigured},
			nil,
		},
		{
			"a squash under another address is unknown and stays a candidate",
			[]event.Event{forgeCommit("sq", after, after, 1)},
			configured(),
			statusMatched, confidenceLow, "",
			map[string]string{"sq": authorUnknown},
			nil,
		},
		{
			"a squash under another address still competes with a commit under the configured one",
			[]event.Event{commitEvent("mine", after), forgeCommit("sq", after.Add(time.Minute), after.Add(time.Minute), 1)},
			configured("mine"),
			statusAmbiguous, confidenceInsufficient, "competing-following-commit-candidates",
			map[string]string{"mine": authorConfigured, "sq": authorUnknown},
			nil,
		},
		{
			"a rebase merge keeps its author, so another identity's is set aside",
			[]event.Event{forgeCommit("rb", inside, epoch.Add(3*day), 1)},
			configured(),
			statusUnmatched, confidenceInsufficient, ReasonOtherIdentityOnly,
			nil,
			map[string]string{"rb": authorOther},
		},
		{
			"with no configured identity every commit is judged alike and none is marked",
			[]event.Event{commitEvent("a", after), commitEvent("b", after.Add(time.Minute))},
			Authorship{Basis: IdentityNotConfigured},
			statusAmbiguous, confidenceInsufficient, "competing-following-commit-candidates",
			map[string]string{"a": "", "b": ""},
			nil,
		},
		{
			"a disabled comparison ignores what git would have said",
			[]event.Event{commitEvent("theirs", inside)},
			Authorship{Basis: IdentityDisabled, Own: map[string]bool{}},
			statusMatched, confidenceMedium, "",
			map[string]string{"theirs": ""},
			nil,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := Match([]Session{session}, tt.commits, nil, epoch.Add(10*day), tt.authorship)[0]
			if r.Status != tt.status || r.Confidence != tt.confidence || r.Reason != tt.reason {
				t.Fatalf("status=%s confidence=%s reason=%q, want %s %s %q", r.Status, r.Confidence, r.Reason,
					tt.status, tt.confidence, tt.reason)
			}
			for label, part := range map[string]struct {
				got  []Candidate
				want map[string]string
			}{"candidates": {r.Candidates, tt.candidates}, "alternatives": {r.Alternatives, tt.alternatives}} {
				if len(part.got) != len(part.want) {
					t.Fatalf("%s = %v, want %v", label, candidateIDs(part.got), part.want)
				}
				for i := range part.got {
					if want, ok := part.want[part.got[i].CommitID]; !ok || part.got[i].Identity != want {
						t.Errorf("%s: %s author=%q, want %q", label, part.got[i].CommitID, part.got[i].Identity, want)
					}
				}
			}
		})
	}
}

func TestAnotherIdentityIsNotTheReasonWhileSomethingElseExplainsMore(t *testing.T) {
	session := Session{ID: "s1", Project: "repo", StartedAt: epoch, EndedAt: epoch.Add(hour)}
	theirs := commitEvent("theirs", epoch.Add(30*time.Minute))

	open := Match([]Session{session}, []event.Event{theirs}, nil, epoch.Add(2*hour), configured())[0]
	if open.Reason != "no-candidate-window-still-open" {
		t.Errorf("reason = %q while the session's own commit may still come", open.Reason)
	}
	landing := forgeCommit("sq", epoch.Add(4*day), epoch.Add(4*day), 1)
	later := Match([]Session{session}, []event.Event{theirs, landing}, nil, epoch.Add(10*day), configured())[0]
	if later.Reason != ReasonLaterLanding {
		t.Errorf("reason = %q with a forge landing beyond the following window", later.Reason)
	}
	for _, r := range []Result{open, later} {
		if len(r.Alternatives) != 1 || r.Alternatives[0].Identity != authorOther {
			t.Errorf("the commit set aside is not shown: %+v", r.Alternatives)
		}
	}
}

func TestAConfirmedCommitWinsOverIdentity(t *testing.T) {
	session := Session{ID: "s1", Project: "repo", StartedAt: epoch, EndedAt: epoch.Add(hour)}
	commits := []event.Event{commitEvent("mine", epoch.Add(2*hour)), commitEvent("theirs", epoch.Add(30*time.Minute))}
	r := Match([]Session{session}, commits, map[string]string{"s1": "theirs"}, epoch.Add(10*day), configured("mine"))[0]
	if r.Method != methodConfirmed || len(r.Candidates) != 1 || r.Candidates[0].CommitID != "theirs" ||
		r.Candidates[0].Identity != authorOther {
		t.Fatalf("confirmed result = %+v", r)
	}
	if len(r.Alternatives) != 1 || r.Alternatives[0].CommitID != "mine" {
		t.Fatalf("alternatives = %v, want the commit the confirmation outranked", candidateIDs(r.Alternatives))
	}
}

func TestAListedCommitNobodyCanReadOutranksAnotherIdentityAsTheReason(t *testing.T) {
	session := Session{ID: "s1", Project: "repo", StartedAt: epoch, EndedAt: epoch.Add(hour)}
	commits := []event.Event{commitEvent(hashOf("a"), epoch.Add(30*time.Minute))}
	prs := &PullRequests{
		Requests: []event.Event{pullRequest(1, event.ChangeOpen, epoch.Add(2*hour), "", 1, 1)},
		Listings: []event.Event{listed(1, hashOf("b"))},
		NotLocal: []string{hashOf("b")}, ObservedAt: epoch.Add(10 * day),
	}
	results := Match([]Session{session}, commits, nil, epoch.Add(10*day), configured())
	LinkChanges(results, commits, prs)
	if results[0].Reason != ReasonListedUnreadable {
		t.Fatalf("reason = %q, want the unreadable listing: the session's own commit may be the one not read", results[0].Reason)
	}
}

func TestConfiguredIdentityCountsOnlyWhatTheComparisonLeftOpen(t *testing.T) {
	session := Session{ID: "s1", Project: "repo", StartedAt: epoch, EndedAt: epoch.Add(hour)}
	lonely := Session{ID: "s2", Project: "repo", StartedAt: epoch.Add(5 * day), EndedAt: epoch.Add(5*day + hour)}
	// Its own commit may still come, so the teammate's commit set aside is not why it is unmatched.
	open := Session{ID: "s3", Project: "repo", StartedAt: epoch.Add(9 * day), EndedAt: epoch.Add(9*day + hour)}
	commits := []event.Event{
		commitEvent("mine", epoch.Add(2*hour)),
		commitEvent("theirs", epoch.Add(3*hour)),
		commitEvent("theirs-open", epoch.Add(9*day+30*time.Minute)),
		commitEvent("theirs-later", epoch.Add(5*day+30*time.Minute)),
		forgeCommit("sq", epoch.Add(4*hour), epoch.Add(4*hour), 1),
		forgeCommit("merge", epoch.Add(4*hour), epoch.Add(4*hour), 2),
	}
	authorship := configured("mine")
	results := Match([]Session{session, lonely, open}, commits, nil, epoch.Add(10*day), authorship)
	got := ConfiguredIdentityOf(commits, results, &authorship)
	want := IdentityCounts{UnknownCommits: 1, OtherOnlySessions: 1}
	if got.Basis != IdentityConfigured || got.Applied == nil || *got.Applied != want {
		t.Fatalf("identity = %+v %+v, want %+v", got, got.Applied, want)
	}
	data, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	const shape = `{"basis":"git-config-user-email","applied":{"unknownForgeLandedCommits":1,"sessionsWithOtherIdentityCommitsOnly":1}}`
	if string(data) != shape {
		t.Errorf("JSON = %s, want %s: a total under either identity is a commit count per person", data, shape)
	}

	for _, basis := range []string{"", IdentityNotConfigured, IdentityDisabled} {
		none := Authorship{Basis: basis}
		got := ConfiguredIdentityOf(commits, Match([]Session{session}, commits, nil, epoch.Add(10*day), none), &none)
		data, err := json.Marshal(got)
		if err != nil {
			t.Fatal(err)
		}
		if got.Applied != nil || !strings.Contains(string(data), `"applied":null`) || got.Basis == "" {
			t.Errorf("basis %q: %s, want a named basis and no counts", basis, data)
		}
	}
}

func TestTextStatesTheIdentityComparisonEitherWay(t *testing.T) {
	session := Session{ID: "s1", Project: "repo", StartedAt: epoch, EndedAt: epoch.Add(hour)}
	commits := []event.Event{commitEvent("mine", epoch.Add(2*hour)), commitEvent("theirs", epoch.Add(3*hour))}
	for _, tt := range []struct {
		authorship Authorship
		want       []string
		absent     string
	}{
		{configured("mine"), []string{
			"configured identity (git-config-user-email): applied · 0 commit(s) GitHub landed under another address (authorship unknown, still candidates) · 0 session(s) unmatched",
			"A squash or merge another forge landed under another address counts as another identity rather than unknown authorship",
			"from this same clone and identity setting", "· identity=configured ·", "· identity=other ·",
		}, "under the configured address"},
		{Authorship{Basis: IdentityNotConfigured}, []string{"configured identity (not-configured): not applied", "from this same clone and identity setting"}, "identity="},
		{Authorship{Basis: IdentityDisabled}, []string{"configured identity (disabled): not applied", "from this same clone and identity setting"}, "identity="},
	} {
		results := Match([]Session{session}, commits, nil, epoch.Add(10*day), tt.authorship)
		doc := Document{Summary: Summarize(results), Results: results, ConfiguredIdentity: ConfiguredIdentityOf(commits, results, &tt.authorship)}
		var out strings.Builder
		if err := RenderText(&out, &doc); err != nil {
			t.Fatal(err)
		}
		for _, want := range tt.want {
			if !strings.Contains(out.String(), want) {
				t.Errorf("basis %s: text missing %q:\n%s", tt.authorship.Basis, want, out.String())
			}
		}
		if strings.Contains(out.String(), tt.absent) {
			t.Errorf("basis %s: text contains %q:\n%s", tt.authorship.Basis, tt.absent, out.String())
		}
	}
}

// TestPullRequestCoverageIsComparedOnOneIdentityBasis: a document built without the comparison and
// one built with it share an algorithm id, so the id alone does not make two coverages comparable.
func TestPullRequestCoverageIsComparedOnOneIdentityBasis(t *testing.T) {
	for _, basis := range []string{IdentityConfigured, IdentityNotConfigured, IdentityDisabled} {
		t.Run(basis, func(t *testing.T) {
			doc := Document{ConfiguredIdentity: ConfiguredIdentity{Basis: basis}, Changes: &Changes{}}
			var out strings.Builder
			if err := RenderText(&out, &doc); err != nil {
				t.Fatal(err)
			}
			want := "compare it only with another " + AlgorithmChanges + " document from this same clone and identity setting (" + basis + ")."
			if !strings.Contains(out.String(), want) {
				t.Errorf("text missing %q:\n%s", want, out.String())
			}
		})
	}
}
