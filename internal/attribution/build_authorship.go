package attribution

import (
	"context"

	"github.com/assaio/assaio/internal/event"
	"github.com/assaio/assaio/internal/vcs"
)

// readAuthorship asks git which of the fixture's commits carry the clone's configured identity.
func readAuthorship(ctx context.Context, dir string, f *Fixture) (Authorship, error) {
	hashes := make([]string, 0, len(f.Commits)+len(f.Fetched))
	for _, events := range [][]event.Event{f.Commits, f.Fetched} {
		for i := range events {
			hashes = append(hashes, events[i].ID)
		}
	}
	got, err := vcs.ConfiguredAuthor(ctx, dir, hashes)
	if err != nil {
		return Authorship{}, err
	}
	if !got.Configured {
		return Authorship{Basis: IdentityNotConfigured}, nil
	}
	return Authorship{Basis: IdentityConfigured, Own: got.Own}, nil
}
