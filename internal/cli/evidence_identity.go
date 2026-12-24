package cli

import (
	"context"

	"github.com/assaio/assaio/internal/attribution"
	"github.com/assaio/assaio/internal/event"
	"github.com/assaio/assaio/internal/vcs"
)

// readAuthorship asks which of the commits being matched carry the clone's configured author
// identity. Only hashes come back: the address is read and handed to git inside vcs.
func readAuthorship(ctx context.Context, root string, commits []event.Event, disabled bool) (attribution.Authorship, error) {
	if disabled {
		return attribution.Authorship{Basis: attribution.IdentityDisabled}, nil
	}
	hashes := make([]string, 0, len(commits))
	for i := range commits {
		if commits[i].Type == event.TypeCommit {
			hashes = append(hashes, commits[i].ID)
		}
	}
	got, err := vcs.ConfiguredAuthor(ctx, root, hashes)
	if err != nil {
		return attribution.Authorship{}, err
	}
	if !got.Configured {
		return attribution.Authorship{Basis: attribution.IdentityNotConfigured}, nil
	}
	return attribution.Authorship{Basis: attribution.IdentityConfigured, Own: got.Own}, nil
}
