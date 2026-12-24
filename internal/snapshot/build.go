package snapshot

import (
	"context"
	"time"

	"github.com/assaio/assaio/internal/pricing"
	"github.com/assaio/assaio/internal/store"
)

// Options is what a caller decides about one snapshot.
type Options struct {
	// Since is the window's inclusive floor; Now is the clock every stamp in the document reads.
	Since, Now time.Time
	// Build is the version of the program writing it.
	Build string
	// Steps includes the stored step sequences.
	Steps bool
	// Project and Label rename a project, and a skill or sub-agent type, for a reader who must
	// not see the real one. Nil keeps the name as stored.
	Project, Label func(string) string
}

// Snapshot is a whole document, in the order Write emits it.
type Snapshot struct {
	Manifest Manifest
	Usage    []Usage
	Sessions []Session
	Steps    []Step
}

// Take reads st and builds the document. It returns store.ErrMemberRows for a pooled store.
func Take(ctx context.Context, st *store.Store, o *Options) (*Snapshot, error) {
	table, err := pricing.Load()
	if err != nil {
		return nil, err
	}
	rows, err := st.Snapshot(ctx, o.Since, o.Steps)
	if err != nil {
		return nil, err
	}
	prices, err := priceTable()
	if err != nil {
		return nil, err
	}
	refs := newRepositories(rows.Usage)
	s := &Snapshot{
		Usage:    buildUsage(rows.Usage, table, refs, o),
		Sessions: buildSessions(rows.Sessions, refs, o),
		Steps:    buildSteps(rows.Steps),
	}
	s.Manifest = newManifest(s, o)
	s.Manifest.PriceTable = prices
	s.Manifest.Sources = buildSources(rows.Usage, rows.LastRuns)
	s.Manifest.Steps.Horizon = stampOrNil(rows.OldestStep)
	return s, nil
}

func priceTable() (PriceTable, error) {
	models, retained, date, err := pricing.Info()
	return PriceTable{SnapshotDate: date, Models: models, Retained: retained}, err
}

func stamp(t time.Time) string { return t.UTC().Format(time.RFC3339) }

func stampOrNil(t time.Time) *string {
	if t.IsZero() {
		return nil
	}
	return new(stamp(t))
}

// text is a stored string, null when the store holds none.
func text(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// renamed is text passed through rename, which never sees an absent name.
func renamed(rename func(string) string, s string) *string {
	if s != "" && rename != nil {
		s = rename(s)
	}
	return text(s)
}
