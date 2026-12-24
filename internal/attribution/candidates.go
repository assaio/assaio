package attribution

import (
	"sort"
	"time"

	"github.com/assaio/assaio/internal/event"
)

func commitObservations(events []event.Event) []event.Event {
	out := make([]event.Event, 0, len(events))
	for i := range events {
		if events[i].Type == event.TypeCommit {
			if _, ok := commitPayload(events[i].Payload); ok {
				out = append(out, events[i])
			}
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].OccurredAt.Equal(out[j].OccurredAt) {
			return out[i].ID < out[j].ID
		}
		return out[i].OccurredAt.Before(out[j].OccurredAt)
	})
	return out
}

// candidatesFor returns the commits whose evidence reaches the session, parted by authorship:
// others are the ones written under another identity, which are never candidates.
func candidatesFor(session *Session, commits []event.Event, authorship *Authorship) (plausible, others []Candidate) {
	plausible = make([]Candidate, 0)
	for i := range commits {
		commit := &commits[i]
		if commit.Subject.Project != session.Project {
			continue
		}
		ev := evidenceOf(commit)
		if ev.excluded {
			continue
		}
		relation, judged, ok := relate(ev, session)
		if !ok {
			continue
		}
		candidate := candidateFrom(commit, session, relation, judged, authorship.authorOf(commit, ev))
		if candidate.Identity == authorOther {
			others = append(others, candidate)
		} else {
			plausible = append(plausible, candidate)
		}
	}
	return plausible, others
}

func candidateFrom(commit *event.Event, session *Session, relation string, judged time.Time, author string) Candidate {
	payload, _ := commitPayload(commit.Payload)
	return Candidate{
		CommitID: commit.ID, OccurredAt: commit.OccurredAt, EvidenceAt: judged, Relation: relation,
		GapSeconds: int64(max(judged.Sub(session.EndedAt), 0).Seconds()),
		Source:     commit.Source, TimeSource: commit.TimeSource, Privacy: commit.Privacy,
		Provenance: commit.Provenance, FilesChanged: payload.FilesChanged, Files: payload.Files,
		Identity: author,
	}
}

func commitPayload(payload event.Payload) (event.Commit, bool) {
	switch commit := payload.(type) {
	case event.Commit:
		return commit, true
	case *event.Commit:
		return *commit, true
	default:
		return event.Commit{}, false
	}
}

func splitCandidates(candidates []Candidate) (overlaps, following []Candidate) {
	for i := range candidates {
		candidate := &candidates[i]
		if candidate.Relation == relationOverlap {
			overlaps = append(overlaps, *candidate)
		} else {
			following = append(following, *candidate)
		}
	}
	return nonNil(overlaps), nonNil(following)
}

func nonNil(candidates []Candidate) []Candidate {
	if candidates == nil {
		return []Candidate{}
	}
	return candidates
}
