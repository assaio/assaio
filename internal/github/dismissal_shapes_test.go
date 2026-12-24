package github

import (
	"encoding/json"
	"os"
	"testing"
	"time"

	"github.com/assaio/assaio/internal/event"
)

func capturedShape(t *testing.T, alias string) *node {
	t.Helper()
	body, err := os.ReadFile("testdata/b232/production-dismissals-2.json")
	if err != nil {
		t.Fatal(err)
	}
	var response struct {
		Data map[string]map[string]*node `json:"data"`
	}
	if err := json.Unmarshal(body, &response); err != nil {
		t.Fatal(err)
	}
	n := response.Data[alias+"Repo"][alias]
	if n == nil {
		t.Fatalf("capture holds no pull request %q", alias)
	}
	return n
}

func TestCapturedDismissalShapesKeepStatedStatesAndAbsentJoins(t *testing.T) {
	observed := time.Date(2026, 12, 23, 23, 50, 49, 0, time.UTC)
	for _, tt := range []struct {
		alias                                     string
		number                                    int64
		want                                      event.TimelinePopulation
		changesRequested, nullReviews, nullCommit int
	}{
		{"changesRequested1", 16110, event.TimelinePopulation{TotalCount: 186, FilteredCount: 1, PageCount: 1, Listed: 1}, 1, 0, 0},
		{"changesRequested2", 102726, event.TimelinePopulation{TotalCount: 217, FilteredCount: 3, PageCount: 3, Listed: 3}, 3, 0, 0},
		{"changesRequested3", 10956, event.TimelinePopulation{TotalCount: 381, FilteredCount: 1, PageCount: 1, Listed: 1}, 1, 0, 1},
		{"nullReview1", 10001, event.TimelinePopulation{TotalCount: 78, FilteredCount: 4, PageCount: 4, Listed: 4}, 0, 3, 0},
		{"nullReview2", 33344, event.TimelinePopulation{TotalCount: 960, FilteredCount: 9, PageCount: 9, Listed: 9}, 1, 2, 0},
		{"nullReview3", 20428, event.TimelinePopulation{TotalCount: 839, FilteredCount: 3, PageCount: 3, Listed: 3}, 0, 1, 0},
		{"over100_1", 18017, event.TimelinePopulation{TotalCount: 3417, FilteredCount: 1240, PageCount: 100, Listed: 100, HasPreviousPage: true}, 1, 98, 2},
		{"over100_2", 18170, event.TimelinePopulation{TotalCount: 593, FilteredCount: 412, PageCount: 100, Listed: 100, HasPreviousPage: true}, 0, 100, 0},
		{"commitNull1", 179874, event.TimelinePopulation{TotalCount: 387, FilteredCount: 7, PageCount: 7, Listed: 7}, 0, 0, 7},
	} {
		t.Run(tt.alias, func(t *testing.T) {
			n := capturedShape(t, tt.alias)
			population, events, err := dismissalObservations(n, event.Source{Name: sourceName}, "p", observed)
			if err != nil {
				t.Fatal(err)
			}
			if n.Number != tt.number || population == nil || *population != tt.want || int64(len(events)) != tt.want.Listed {
				t.Fatalf("PR %d population = %+v with %d events, want %+v", n.Number, population, len(events), tt.want)
			}
			var changesRequested, nullReviews, nullCommit int
			for i := range events {
				raw := n.ReviewDismissals.Nodes[i]
				assertCapturedDismissal(t, &events[i], raw, observed)
				if events[i].Payload.(event.ReviewDismissal).PreviousState == "changes_requested" {
					changesRequested++
				}
				switch {
				case raw.Review == nil:
					nullReviews++
				case raw.Review.Commit == nil:
					nullCommit++
				}
			}
			if changesRequested != tt.changesRequested || nullReviews != tt.nullReviews || nullCommit != tt.nullCommit {
				t.Fatalf("changes_requested %d, null reviews %d, null commits %d; want %d, %d, %d",
					changesRequested, nullReviews, nullCommit, tt.changesRequested, tt.nullReviews, tt.nullCommit)
			}
		})
	}
}

func assertCapturedDismissal(t *testing.T, e *event.Event, raw *dismissalNode, observed time.Time) {
	t.Helper()
	if err := e.Validate(); err != nil {
		t.Fatal(err)
	}
	if e.ID != raw.ID || e.Type != event.TypeReviewDismissal || !e.OccurredAt.Equal(raw.CreatedAt) || !e.ObservedAt.Equal(observed) ||
		e.TimeSource != event.TimeStated || e.Provenance != event.Parsed || e.Privacy != event.LocalOnly ||
		e.Subject.Member != "" || e.Subject.Session != "" {
		t.Fatalf("real transition lost its source, clocks or privacy: %+v", e)
	}
	p := e.Payload.(event.ReviewDismissal)
	stated := map[string]string{"APPROVED": "approved", "CHANGES_REQUESTED": "changes_requested"}[raw.PreviousReviewState]
	if stated == "" || p.PreviousState != stated || !p.DismissedAt.Equal(raw.CreatedAt) {
		t.Fatalf("previous state or dismissal time is not the stated one: %+v", p)
	}
	body, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	var rendered map[string]any
	if err := json.Unmarshal(body, &rendered); err != nil {
		t.Fatal(err)
	}
	for key, want := range map[string]bool{
		"reviewId":    raw.Review != nil,
		"submittedAt": raw.Review != nil,
		"commit":      raw.Review != nil && raw.Review.Commit != nil,
	} {
		if _, present := rendered[key]; present != want {
			t.Fatalf("%s present = %v, stated by the source = %v: %s", key, present, want, body)
		}
	}
	if raw.Review != nil && (p.ReviewID != raw.Review.ID || !p.SubmittedAt.Equal(raw.Review.SubmittedAt)) {
		t.Fatalf("review join changed: %+v", p)
	}
	if raw.Review != nil && raw.Review.Commit != nil && p.Commit != raw.Review.Commit.OID {
		t.Fatalf("reviewed commit changed: %+v", p)
	}
}

func TestCapturedTruncatedSelectionIsNeverReadAsTheWholePopulation(t *testing.T) {
	for _, alias := range []string{"over100_1", "over100_2"} {
		for _, tt := range []struct {
			name string
			edit func(*dismissalConnection)
		}{
			{"previous page denied", func(c *dismissalConnection) { *c.PageInfo.HasPreviousPage = false }},
			{"selection claimed to be the slice", func(c *dismissalConnection) { *c.FilteredCount = *c.PageCount }},
			{"slice shorter than its count", func(c *dismissalConnection) { c.Nodes = c.Nodes[1:] }},
		} {
			t.Run(alias+"/"+tt.name, func(t *testing.T) {
				c := capturedShape(t, alias).ReviewDismissals
				tt.edit(c)
				if p, err := dismissalPopulation(c); err == nil {
					t.Fatalf("contradictory truncation passed as %+v", p)
				}
			})
		}
	}
}
