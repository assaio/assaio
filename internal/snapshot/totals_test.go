package snapshot_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/assaio/assaio/internal/pricing"
	"github.com/assaio/assaio/internal/report"
	"github.com/assaio/assaio/internal/store"
)

// reported is what `report --by <dim> --format json` prints for the fixture window, read back
// from its own document.
func reported(t *testing.T, st *store.Store, dim string) (totals map[string]consumedTotal, unpriced int64) {
	t.Helper()
	rows, err := st.Usage(context.Background(), since)
	if err != nil {
		t.Fatal(err)
	}
	table, err := pricing.Load()
	if err != nil {
		t.Fatal(err)
	}
	grouped, err := report.Aggregate(report.Build(rows, table), dim)
	if err != nil {
		t.Fatal(err)
	}
	var doc bytes.Buffer
	if err := report.RenderJSON(&doc, grouped); err != nil {
		t.Fatal(err)
	}
	var printed []struct {
		Tool       string   `json:"tool"`
		Project    string   `json:"project"`
		In         *int64   `json:"in"`
		Out        *int64   `json:"out"`
		CacheRead  *int64   `json:"cache_read"`
		CacheWrite *int64   `json:"cache_write"`
		Reasoning  *int64   `json:"reasoning"`
		Cost       *float64 `json:"cost"`
		Unpriced   int64    `json:"unpriced_tokens"`
	}
	if err := json.Unmarshal(doc.Bytes(), &printed); err != nil {
		t.Fatal(err)
	}
	totals = map[string]consumedTotal{}
	for i := range printed {
		r := &printed[i]
		total := consumedTotal{
			Input: orAbsent(r.In), Output: orAbsent(r.Out), CacheRead: orAbsent(r.CacheRead),
			CacheWrite: orAbsent(r.CacheWrite), Reasoning: orAbsent(r.Reasoning),
		}
		if r.Cost != nil {
			total.Cost = *r.Cost
		}
		totals[r.Tool+r.Project] = total
		unpriced += r.Unpriced
	}
	return totals, unpriced
}

func requireSameTotals(t *testing.T, what string, got, want map[string]consumedTotal) {
	t.Helper()
	gotKeys, wantKeys := slices.Sorted(maps.Keys(got)), slices.Sorted(maps.Keys(want))
	if !slices.Equal(gotKeys, wantKeys) {
		t.Fatalf("%s: consumer groups %q, report groups %q", what, gotKeys, wantKeys)
	}
	for key, w := range want {
		g := got[key]
		// `report` prices a group's sum and a consumer sums priced records: the same products
		// in another order, so the two differ by rounding alone.
		if math.Abs(g.Cost-w.Cost) > 1e-9*math.Max(1, w.Cost) {
			t.Errorf("%s %q cost = %v, report says %v", what, key, g.Cost, w.Cost)
		}
		g.Cost, w.Cost = 0, 0
		if g != w {
			t.Errorf("%s %q = %+v, report says %+v", what, key, g, w)
		}
	}
}

// requireReproduced holds the document to everything `report` prints for the window, and its
// manifest to its own records.
func requireReproduced(t *testing.T, st *store.Store) *consumed {
	t.Helper()
	c := exportConsumed(t, st)
	byTool, unpriced := reported(t, st, "tool")
	byProject, _ := reported(t, st, "project")
	requireSameTotals(t, "tool", c.ByTool, byTool)
	requireSameTotals(t, "project", c.ByName, byProject)
	if c.Counted.UnpricedTokens != unpriced {
		t.Errorf("unpriced tokens = %d, report says %d", c.Counted.UnpricedTokens, unpriced)
	}
	if !reflect.DeepEqual(c.Manifest.Counts, c.Counted) {
		t.Errorf("manifest counts %+v, records hold %+v", c.Manifest.Counts, c.Counted)
	}
	return c
}

func TestConsumerReproducesReportFromTheBytesAlone(t *testing.T) {
	st := fixtureStore(t)
	c := requireReproduced(t, st)

	if c.Manifest.Schema != "assaio.snapshot/v1" {
		t.Errorf("schema = %q", c.Manifest.Schema)
	}
	if c.Manifest.Scope != "one-store" {
		t.Errorf("scope = %q, want the document to say it is one store's", c.Manifest.Scope)
	}
	if got, want := fmt.Sprint(c.ByStart), "map[startless:3 terminal:4]"; got != want {
		t.Errorf("sessions by start class = %s, want %s", got, want)
	}
	if got := c.ByTool["claude-code"]; got.Cost <= 0 || got.CacheWrite == 0 {
		t.Fatalf("the fixture must carry priced cache-write usage, got %+v", got)
	}
	want := consumedCounts{Usage: 7, Sessions: 7, UnpricedUsage: 2, UnpricedTokens: 1001 + 203 + 40007 + 5003, UntokenedUsage: 1, LineBlindUsage: 2}
	want.Repository.Resolved, want.Repository.Unresolved, want.Repository.Ambiguous = 3, 3, 1
	if !reflect.DeepEqual(c.Counted, want) {
		t.Errorf("populations = %+v, want %+v", c.Counted, want)
	}

	refs := map[string]string{}
	for i := range c.Lines {
		if l := &c.Lines[i]; l.Repository.Ref != nil {
			refs[l.Session] = *l.Repository.Ref
		}
	}
	if refs["s-first"] != "r1" || refs["s-second"] != "r2" || refs["s-third"] != "r3" {
		t.Errorf("refs = %v, want one per repository in registration order", refs)
	}
	if len(c.ByRef) != 3 || c.ByRef["r1"].Input != 1001 || c.ByRef["r2"].Input != 1001 {
		t.Errorf("two repositories named api merged: %+v", c.ByRef)
	}
}

func TestCorrectionReplacesTheRecordUnderItsKey(t *testing.T) {
	st := fixtureStore(t)
	before := requireReproduced(t, st)

	corrected := claudeTurn("s-first", "raw-first-1", keyFirst, 0)
	corrected.Model, corrected.LinesAdded = "claude-haiku-4-5-20251001", 4
	reread(t, st, corrected)

	after := requireReproduced(t, st)
	if b, a := before.ByTool["claude-code"].Cost, after.ByTool["claude-code"].Cost; a >= b {
		t.Errorf("cost after the correction = %v, before %v; want it lower", a, b)
	}
	old, now := usageLine(t, before, "s-first"), usageLine(t, after, "s-first")
	if old.Key != now.Key {
		t.Errorf("a corrected record changed key: %s then %s", old.Key, now.Key)
	}
	if *old.Activity["linesAdded"] != 40 || *now.Activity["linesAdded"] != 4 {
		t.Errorf("linesAdded = %d then %d, want 40 then 4", *old.Activity["linesAdded"], *now.Activity["linesAdded"])
	}
	if after.Counted.Usage != before.Counted.Usage {
		t.Errorf("a correction changed the record count: %d then %d", before.Counted.Usage, after.Counted.Usage)
	}
}

func TestARemovedRecordLeavesTheNextSnapshot(t *testing.T) {
	st := fixtureStore(t)
	before := requireReproduced(t, st)
	dropped, err := st.CoverAgents(context.Background(), "claude-code", map[string]time.Time{hiddenAgentID: at})
	if err != nil || dropped != 1 {
		t.Fatalf("covering the sub-agent dropped %d rows, err %v; want its one aggregate", dropped, err)
	}
	after := requireReproduced(t, st)
	if got, want := after.ByTool["claude-code"].Input, before.ByTool["claude-code"].Input-1001; got != want {
		t.Errorf("input after the removal = %d, want %d", got, want)
	}
}

func usageLine(t *testing.T, c *consumed, session string) *consumedLine {
	t.Helper()
	for i := range c.Lines {
		if l := &c.Lines[i]; l.Type == "usage" && l.Session == session {
			return l
		}
	}
	t.Fatalf("no usage record for %s", session)
	return nil
}
