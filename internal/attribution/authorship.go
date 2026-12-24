package attribution

import "github.com/assaio/assaio/internal/event"

// How an Authorship was established.
const (
	// IdentityConfigured means git compared each commit's author address with the clone's user.email.
	IdentityConfigured = "git-config-user-email"
	// IdentityNotConfigured means the clone has no user.email, so nothing could be compared.
	IdentityNotConfigured = "not-configured"
	// IdentityDisabled means the caller asked for no identity to be read.
	IdentityDisabled = "disabled"
)

// What a commit's author address is to the configured identity.
const (
	authorConfigured = "configured"
	// authorOther is a commit written under another address: a teammate's, or the user's own made
	// under an address this clone is not configured with.
	authorOther = "other"
	// authorUnknown is a forge-landed commit under another address. A forge stamps a squash, a web
	// edit or a revert with an address taken from the account behind it, which need not be the one
	// that person commits with locally, so the mismatch says nothing about whose work it is.
	authorUnknown = "unknown"
)

// ReasonOtherIdentityOnly is why a session with no candidate is not "nothing was committed": every
// commit in its reach was written under another identity, and they are kept as its alternatives.
const ReasonOtherIdentityOnly = "other-identity-commits-only"

// Authorship is what the clone's configured identity says about the commits being matched: the
// ones git found written under it. It travels beside the observations because a commit observation
// carries no person. The zero value says nothing, and every commit is then judged alike.
type Authorship struct {
	Basis string
	Own   map[string]bool
}

func (a *Authorship) applies() bool { return a.Basis == IdentityConfigured }

// authorOf places one commit against the configured identity, "" when none was applied. A commit
// the forge replayed keeps the author it was written by, so only a landed one is unknown.
func (a *Authorship) authorOf(commit *event.Event, ev evidence) string {
	switch {
	case !a.applies():
		return ""
	case a.Own[commit.ID]:
		return authorConfigured
	case ev.landed:
		return authorUnknown
	default:
		return authorOther
	}
}

// ConfiguredIdentity states whether the configured identity was applied and what it found, so "no
// commit under another identity" is never read where no identity could be compared.
type ConfiguredIdentity struct {
	Basis string `json:"basis"`
	// Applied is nil when no identity was applied: its counts do not exist then, which is not zero.
	Applied *IdentityCounts `json:"applied"`
}

// IdentityCounts are what the comparison left open: the forge-landed commits it could not place, and
// the sessions unmatched because every commit in reach was written under another identity. It holds
// no total of the commits under either identity: where two people share a repository, those are a
// commit count per person.
type IdentityCounts struct {
	UnknownCommits    int `json:"unknownForgeLandedCommits"`
	OtherOnlySessions int `json:"sessionsWithOtherIdentityCommitsOnly"`
}

// ConfiguredIdentityOf counts what authorship found among commits and what it did to results.
func ConfiguredIdentityOf(commits []event.Event, results []Result, authorship *Authorship) ConfiguredIdentity {
	out := ConfiguredIdentity{Basis: authorship.Basis}
	if out.Basis == "" {
		out.Basis = IdentityNotConfigured
	}
	if !authorship.applies() {
		return out
	}
	out.Applied = &IdentityCounts{}
	for i := range commits {
		if _, ok := commitPayload(commits[i].Payload); !ok {
			continue
		}
		ev := evidenceOf(&commits[i])
		if !ev.excluded && authorship.authorOf(&commits[i], ev) == authorUnknown {
			out.Applied.UnknownCommits++
		}
	}
	for i := range results {
		if results[i].Reason == ReasonOtherIdentityOnly {
			out.Applied.OtherOnlySessions++
		}
	}
	return out
}
