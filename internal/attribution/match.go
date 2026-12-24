package attribution

import (
	"sort"
	"time"

	"github.com/assaio/assaio/internal/event"
)

// reasonNoCandidate is an unmatched session's reason when nothing else explains it.
const reasonNoCandidate = "no-commit-candidate"

// DefaultMaxGap keeps the delayed-commit conformance case without pretending that
// temporal proximity remains meaningful without a bound.
const DefaultMaxGap = 48 * time.Hour

// Match derives session-to-commit results without storing either observations or edges. A commit
// authorship places under another identity is never a candidate: it stays an alternative, so the
// reader sees what was set aside. Authorship removes candidates and never ranks the ones left.
func Match(sessions []Session, commits []event.Event, confirmed map[string]string, observedAt time.Time, authorship Authorship) []Result {
	orderedSessions := append([]Session(nil), sessions...)
	sort.Slice(orderedSessions, func(i, j int) bool {
		if orderedSessions[i].ID != orderedSessions[j].ID {
			return orderedSessions[i].ID < orderedSessions[j].ID
		}
		return orderedSessions[i].StartedAt.Before(orderedSessions[j].StartedAt)
	})
	orderedCommits := commitObservations(commits)
	results := make([]Result, 0, len(orderedSessions))
	for i := range orderedSessions {
		results = append(results, matchSession(&orderedSessions[i], orderedCommits, confirmed, observedAt, &authorship))
	}
	return results
}

func matchSession(session *Session, commits []event.Event, confirmed map[string]string, observedAt time.Time, authorship *Authorship) Result {
	result := emptyResult(session)
	if session.ID == "" || session.Project == "" {
		result.Reason = "project-or-session-unavailable"
		return result
	}
	if session.StartedAt.IsZero() || session.EndedAt.Before(session.StartedAt) {
		result.Reason = "invalid-session-window"
		return result
	}

	plausible, others := candidatesFor(session, commits, authorship)
	if commitID := confirmed[session.ID]; commitID != "" {
		applyConfirmation(&result, commits, append(plausible, others...), commitID, authorship)
		return result
	}
	overlaps, following := splitCandidates(plausible)
	switch {
	case len(overlaps) > 0:
		result.Status = statusMatched
		result.Method = methodOverlap
		result.Confidence = confidenceMedium
		result.Candidates = overlaps
		result.Alternatives = following
	case len(following) == 1:
		result.Status = statusMatched
		result.Method = methodFollowing
		if following[0].Relation == relationLanded {
			result.Method = methodLanded
		}
		result.Confidence = confidenceLow
		result.Candidates = following
	case len(following) > 1:
		result.Status = statusAmbiguous
		result.Method = methodFollowing
		result.Ambiguous = true
		result.Reason = "competing-following-commit-candidates"
		result.Candidates = following
	default:
		switch {
		case observedAt.Before(session.EndedAt.Add(DefaultMaxGap)):
			result.Reason = "no-candidate-window-still-open"
		case landedLater(session, commits):
			result.Reason = ReasonLaterLanding
		case len(others) > 0:
			result.Reason = ReasonOtherIdentityOnly
		default:
			result.Reason = reasonNoCandidate
		}
	}
	result.Alternatives = append(result.Alternatives, others...)
	return result
}

func emptyResult(session *Session) Result {
	return Result{
		Session: *session, Status: statusUnmatched, Method: methodNone,
		Confidence: confidenceInsufficient, Provenance: event.Derived,
		Candidates: []Candidate{}, Alternatives: []Candidate{},
	}
}

func applyConfirmation(result *Result, commits []event.Event, plausible []Candidate, commitID string, authorship *Authorship) {
	for i := range commits {
		if commits[i].ID != commitID {
			continue
		}
		relation, judged := relationConfirmed(&commits[i], &result.Session)
		winner := candidateFrom(&commits[i], &result.Session, relation, judged,
			authorship.authorOf(&commits[i], evidenceOf(&commits[i])))
		result.Status = statusMatched
		result.Method = methodConfirmed
		result.Confidence = confidenceHigh
		result.Provenance = event.Manual
		result.Candidates = []Candidate{winner}
		for i := range plausible {
			candidate := &plausible[i]
			if candidate.CommitID != commitID {
				result.Alternatives = append(result.Alternatives, *candidate)
			}
		}
		return
	}
	result.Reason = "confirmed-commit-unobserved"
}
