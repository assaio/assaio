package github

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/assaio/assaio/internal/event"
)

func TestCapturedDismissalsRetainActualTransitionsAndFilteredPopulations(t *testing.T) {
	body, err := os.ReadFile("testdata/b232/production-dismissals.json")
	if err != nil {
		t.Fatal(err)
	}
	var response struct {
		Data map[string]map[string]node `json:"data"`
	}
	if err := json.Unmarshal(body, &response); err != nil {
		t.Fatal(err)
	}
	observed := time.Date(2026, 10, 10, 21, 30, 48, 0, time.UTC)
	for _, tt := range []struct {
		repository, key, id string
		number, total       int64
	}{
		{"docs", "positive", "RDE_lADOC01lZ88AAAABVPzQjs8AAAAHmFr34w", 46200, 23},
		{"vscode", "positive1", "RDE_lADOAn8RLM8AAAABVQAy7s8AAAAHlJ3RHQ", 339957, 24},
		{"vscode", "positive2", "RDE_lADOAn8RLM8AAAABWM2Nss8AAAAHqair3w", 340803, 22},
		{"cli", "negative", "", 14640, 25},
	} {
		t.Run(tt.repository+"/"+tt.key, func(t *testing.T) {
			n := response.Data[tt.repository][tt.key]
			population, events, err := dismissalObservations(&n, event.Source{Name: sourceName}, "p", observed)
			if err != nil {
				t.Fatal(err)
			}
			if population == nil || n.Number != tt.number || population.TotalCount != tt.total || population.HasPreviousPage {
				t.Fatalf("real filtered population = %+v for PR %d", population, n.Number)
			}
			if tt.id == "" {
				if population.FilteredCount != 0 || population.PageCount != 0 || population.Listed != 0 || len(events) != 0 {
					t.Fatal("nonempty whole timeline became a nonempty dismissal selection")
				}
				return
			}
			if population.FilteredCount != 1 || population.PageCount != 1 || population.Listed != 1 || len(events) != 1 || events[0].ID != tt.id {
				t.Fatalf("real positive dismissal = %+v, %+v", population, events)
			}
			e := events[0]
			p := e.Payload.(event.ReviewDismissal)
			raw := n.ReviewDismissals.Nodes[0]
			if err := e.Validate(); err != nil {
				t.Fatal(err)
			}
			if p.PreviousState != "approved" || p.ReviewID != raw.Review.ID || p.Commit != raw.Review.Commit.OID ||
				!p.SubmittedAt.Equal(raw.Review.SubmittedAt) || !p.DismissedAt.Equal(raw.CreatedAt) ||
				!e.OccurredAt.Equal(raw.CreatedAt) || !e.ObservedAt.Equal(observed) || e.TimeSource != event.TimeStated ||
				e.Privacy != event.LocalOnly || e.Provenance != event.Parsed || e.Subject.Member != "" || e.Subject.Session != "" {
				t.Fatalf("real transition lost its source, clocks or privacy: %+v", e)
			}
		})
	}
}

func TestCapturedZeroSliceIsTruncationRatherThanAbsence(t *testing.T) {
	body, err := os.ReadFile("testdata/b232/github-docs-dismissal-truncation.json")
	if err != nil {
		t.Fatal(err)
	}
	var response struct {
		Data struct {
			Repository struct {
				PullRequest struct {
					Zero dismissalConnection `json:"zero"`
					One  dismissalConnection `json:"one"`
				} `json:"pullRequest"`
			} `json:"repository"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &response); err != nil {
		t.Fatal(err)
	}
	p := response.Data.Repository.PullRequest
	if *p.Zero.TotalCount != 23 || *p.Zero.FilteredCount != 1 || *p.Zero.PageCount != 0 ||
		!*p.Zero.PageInfo.HasPreviousPage || len(p.Zero.Nodes) != 0 || *p.One.FilteredCount != 1 ||
		*p.One.PageCount != 1 || *p.One.PageInfo.HasPreviousPage || len(p.One.Nodes) != 1 {
		t.Fatal("actual source counts do not distinguish filtered absence from a zero-sized slice")
	}
	// last:0 is an investigative source proof, not the production last:100 contract.
	if _, err := dismissalPopulation(&p.Zero); err == nil {
		t.Fatal("an investigative zero-sized slice satisfied the production read bound")
	}
}

func TestB232CaptureManifestMatchesSourceBytes(t *testing.T) {
	body, err := os.ReadFile("testdata/b232/captures.json")
	if err != nil {
		t.Fatal(err)
	}
	type digest struct {
		File, SHA256 string
	}
	var manifest struct {
		Captures []digest
		Queries  []digest
	}
	if err := json.Unmarshal(body, &manifest); err != nil {
		t.Fatal(err)
	}
	if len(manifest.Captures) != 13 || len(manifest.Queries) != 11 {
		t.Fatal("finite source corpus lost a capture or query")
	}
	for _, d := range append(manifest.Captures, manifest.Queries...) {
		content, err := os.ReadFile("testdata/b232/" + d.File)
		if err != nil {
			t.Fatal(err)
		}
		if got := fmt.Sprintf("%x", sha256.Sum256(content)); got != d.SHA256 {
			t.Fatalf("source bytes changed for %s: %s", d.File, got)
		}
	}
}

var (
	keyWord         = regexp.MustCompile(`[A-Z]?[a-z]+|[A-Z]+`)
	personOrContent = []string{"author", "actor", "login", "user", "name", "email", "body", "title", "message", "url"}
)

// forbiddenKeys returns the path of every key that holds a person or content word, so a compound
// such as bodyText or avatarUrl counts. The one exemption is structural: under an introspection
// list, name states a schema field and no value of any pull request.
func forbiddenKeys(value any, path, list string) []string {
	var found []string
	switch v := value.(type) {
	case map[string]any:
		for key, child := range v {
			at := path + "." + key
			introspection := key == "name" && (list == "fields" || list == "enumValues")
			for _, word := range keyWord.FindAllString(key, -1) {
				if !introspection && slices.Contains(personOrContent, strings.ToLower(word)) {
					found = append(found, at)
					break
				}
			}
			found = append(found, forbiddenKeys(child, at, key)...)
		}
	case []any:
		for _, child := range v {
			found = append(found, forbiddenKeys(child, path+"[]", list)...)
		}
	}
	return found
}

func TestB232CapturesHoldNoPersonOrContentField(t *testing.T) {
	files, err := filepath.Glob("testdata/b232/*.json")
	if err != nil || len(files) == 0 {
		t.Fatalf("no capture to check: %v", err)
	}
	for _, file := range files {
		t.Run(filepath.Base(file), func(t *testing.T) {
			body, err := os.ReadFile(file) //nolint:gosec // a fixed testdata path from this test's own glob
			if err != nil {
				t.Fatal(err)
			}
			var value any
			if err := json.Unmarshal(body, &value); err != nil {
				t.Fatal(err)
			}
			for _, path := range forbiddenKeys(value, "", "") {
				t.Errorf("capture holds a person or content field at %s", path)
			}
		})
	}
}

func TestPersonAndContentKeysAreFoundAtAnyDepth(t *testing.T) {
	for _, tt := range []struct {
		name, body string
		want       int
	}{
		{"nested in lists", `{"nodes":[{"review":{"author":{"login":"x"}}}]}`, 2},
		{"compound", `{"bodyText":"x","avatarUrl":"x","headRefName":"x","dismissalMessage":"x","messageHeadline":"x"}`, 5},
		{"named entity", `{"data":{"repository":{"name":"x"}}}`, 1},
		{"schema field", `{"fields":[{"name":"author"}],"enumValues":[{"name":"x"}]}`, 0},
		{"content beside a schema field", `{"fields":[{"name":"x","body":"x"}]}`, 1},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var value any
			if err := json.Unmarshal([]byte(tt.body), &value); err != nil {
				t.Fatal(err)
			}
			if got := forbiddenKeys(value, "", ""); len(got) != tt.want {
				t.Fatalf("found %v, want %d", got, tt.want)
			}
		})
	}
}
