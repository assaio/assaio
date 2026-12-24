package snapshot

import (
	"maps"
	"slices"
	"strconv"

	"github.com/assaio/assaio/internal/store"
)

// repositories numbers the repositories one document mentions. The ordinals replace the store's
// row ids, whose gaps would say how many repositories the store holds outside the window.
type repositories struct {
	refs map[int64]string
	// ambiguous holds the sessions whose rows leave more than one repository standing.
	ambiguous map[string]bool
}

func newRepositories(rows []store.SnapshotRecord) *repositories {
	ids := map[int64]struct{}{}
	first := map[string]int64{}
	r := &repositories{refs: map[int64]string{}, ambiguous: map[string]bool{}}
	for i := range rows {
		row := &rows[i]
		if row.Ambiguous {
			r.ambiguous[row.SessionID] = true
		}
		if row.RepoID == 0 {
			continue
		}
		ids[row.RepoID] = struct{}{}
		if seen, ok := first[row.SessionID]; !ok {
			first[row.SessionID] = row.RepoID
		} else if seen != row.RepoID {
			r.ambiguous[row.SessionID] = true
		}
	}
	for i, id := range slices.Sorted(maps.Keys(ids)) {
		r.refs[id] = "r" + strconv.Itoa(i+1)
	}
	return r
}

func (r *repositories) ofRecord(row *store.SnapshotRecord) Repository {
	return r.claim(row.RepoID, row.Ambiguous)
}

// ofSession follows the store: a session belongs to the one repository its rows resolved to, and
// a row that could not be placed does not take that away. The store reports none and several
// alike, so which of the two it was comes from the rows.
func (r *repositories) ofSession(row *store.SessionRow) Repository {
	return r.claim(row.RepoID, row.RepoID == 0 && r.ambiguous[row.SessionID])
}

func (r *repositories) claim(id int64, ambiguous bool) Repository {
	if ambiguous {
		return Repository{Status: Ambiguous}
	}
	if ref, ok := r.refs[id]; ok {
		return Repository{Status: Resolved, Ref: &ref}
	}
	return Repository{Status: Unresolved}
}
