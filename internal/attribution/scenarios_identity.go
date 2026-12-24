package attribution

import "time"

// A teammate whose commits reach this clone, and the address a squash of theirs is written under.
const (
	teammate        = "Bob <bob@assaio.test>"
	teammateNoreply = "Bob <67890+bob@users.noreply.github.com>"
)

// identityScenarios are what the clone's configured identity can say about a commit and what it
// cannot: another address on a commit someone wrote is not this clone's work, an address a forge
// chose says nothing, and two commits under the configured address are no closer to one answer.
var identityScenarios = []Scenario{
	{
		Name: "teammate-commit-in-window",
		Defends: "a teammate's commit pulled into the same window is not this clone's work; the " +
			"configured identity separates what time cannot, and the session keeps its own commit",
		Commits: []commitSpec{
			srcCommit("c1", hour+5*time.Minute),
			{Tag: "theirs", Files: []string{"internal/app/theirs.go"}, At: hour + 6*time.Minute, Author: teammate},
		},
		Sessions: []sessionSpec{work("s1")},
		Expect:   map[string]Expectation{"s1": {Candidates: []string{"c1"}}},
	},
	{
		Name: "teammate-commits-only",
		Defends: "a session with only a teammate's commits in reach stays unattributed, even when one " +
			"was written while it ran",
		Commits: []commitSpec{
			srcCommit("base", -day),
			{Tag: "theirs", Files: []string{"internal/app/theirs.go"}, At: 30 * time.Minute, Author: teammate},
		},
		Sessions: []sessionSpec{work("s1")},
		Expect:   map[string]Expectation{"s1": {}},
	},
	{
		Name: "teammate-rebase-merge",
		Defends: "a commit the forge replays keeps the author who wrote it, so a teammate's rebase " +
			"merge written during a session is still not that session's work",
		Commits: []commitSpec{
			srcCommit("base", -day),
			{Tag: "theirs", Branch: "feat", Files: []string{"internal/app/feat.go"}, At: 30 * time.Minute, Author: teammate},
			{Tag: "rb", Lands: "rebase", From: "theirs", Forge: true, At: 3 * day},
		},
		Sessions: []sessionSpec{work("s1")},
		Expect:   map[string]Expectation{"s1": {}},
	},
	{
		Name: "shared-identity",
		Defends: "two people committing under one address are one identity to git; their commits stay " +
			"ambiguous, because identity removes candidates and never chooses between the ones left",
		Commits: []commitSpec{
			{Tag: "c1", Files: []string{"internal/app/one.go"}, At: hour + 5*time.Minute, Author: "Alice <" + corpusAddress + ">"},
			{Tag: "c2", Files: []string{"internal/app/two.go"}, At: hour + 6*time.Minute, Author: "Carol <" + corpusAddress + ">"},
		},
		Sessions: []sessionSpec{work("s1"), work("s2")},
		Expect: map[string]Expectation{
			"s1": {Candidates: []string{"c1", "c2"}, Ambiguous: true},
			"s2": {Candidates: []string{"c1", "c2"}, Ambiguous: true},
		},
	},
	{
		Name: "squash-under-a-forge-chosen-address",
		Defends: "a forge writes a squash under an address taken from an account, which need not be the " +
			"one its author commits with; one under another address stays a candidate beside the " +
			"squash that carries the configured one",
		Commits: []commitSpec{
			srcCommit("base", -day),
			{Tag: "a1", Branch: "feat-a", Files: []string{"internal/app/a.go"}, At: 20 * time.Minute},
			{Tag: "b1", Branch: "feat-b", Files: []string{"internal/app/b.go"}, At: 40 * time.Minute, Author: teammate},
			{Tag: "sq-a", Lands: "squash", From: "feat-a", Forge: true, At: hour + 5*time.Minute, Author: corpusIdentity},
			{Tag: "sq-b", Lands: "squash", From: "feat-b", Forge: true, At: hour + 6*time.Minute, Author: teammateNoreply},
		},
		Sessions: []sessionSpec{work("s1")},
		Expect:   map[string]Expectation{"s1": {Candidates: []string{"sq-a", "sq-b"}, Ambiguous: true}},
	},
	{
		Name: "teammate-commit-replayed-into-own-change",
		Defends: "a teammate's commit this clone replayed onto its own branch is made here and still " +
			"written by them; the session keeps its own commit and the pull request both belong to",
		Commits: []commitSpec{
			srcCommit("base", -day),
			{Tag: "c1", Branch: "feat", Files: []string{"internal/app/one.go"}, At: hour + 5*time.Minute},
			{Tag: "theirs", Branch: "feat", Files: []string{"internal/app/two.go"}, At: hour + 6*time.Minute, Author: teammate},
			{Tag: "sq", Lands: "squash", From: "feat", Forge: true, At: 3 * day},
		},
		Sessions: []sessionSpec{work("s1")},
		Changes:  []changeSpec{{Tag: "P1", Number: 1, Lists: []string{"c1", "theirs"}, Merge: "sq"}},
		Expect:   map[string]Expectation{"s1": {Candidates: []string{"c1"}, Change: "P1"}},
	},
}
