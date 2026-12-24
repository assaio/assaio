package snapshot_test

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/assaio/assaio/internal/snapshot"
	"github.com/assaio/assaio/internal/store"
	"github.com/assaio/assaio/internal/usage"
)

// allowed is every path a line of each type may carry. A new field is added here on purpose or
// not at all.
var allowed = map[string]string{
	"manifest": `type schema scope layers build generatedAt window window.since window.until grain
		priceTable priceTable.snapshotDate priceTable.models priceTable.retained costBasis
		semantics semantics.snapshot semantics.corrections
		sources sources.tool sources.tier sources.answers sources.lastRun sources.lastRun.ranAt
		sources.lastRun.discovered sources.lastRun.parsed sources.lastRun.records
		sources.lastRun.skipped sources.lastRun.zeroToken
		counts counts.usage counts.sessions counts.steps counts.unpricedUsage counts.unpricedTokens
		counts.untokenedUsage counts.lineBlindUsage counts.repository counts.repository.resolved
		counts.repository.unresolved counts.repository.ambiguous
		steps steps.included steps.horizon`,
	"usage": `type key ts tool model granularity entrypoint session sidechain project
		repository repository.status repository.ref
		tokens tokens.input tokens.output tokens.cacheRead tokens.cacheWrite tokens.cacheWrite1h
		tokens.reasoning
		activity activity.linesAdded activity.linesRemoved activity.edits activity.toolCalls
		activity.toolReads activity.toolSearches activity.toolCommands activity.toolWrites
		activity.toolOther activity.toolErrors activity.rejected activity.compactions
		activity.reworkLines
		labels labels.skill labels.agent labels.cacheMissReason
		cost cost.usd cost.priced cost.priceModel cost.retained state`,
	"session": `type session tool startClass model project repository repository.status repository.ref
		firstTs lastTs turns activeMinutes outputTokens peakContextTokens edits compactions`,
	"step": `type session timeline seq ts kind outcome target`,
}

func rawLines(t *testing.T, doc []byte) []map[string]any {
	t.Helper()
	var out []map[string]any
	for line := range bytes.Lines(doc) {
		var v map[string]any
		if err := json.Unmarshal(line, &v); err != nil {
			t.Fatalf("line is not one JSON object: %v\n%s", err, line)
		}
		out = append(out, v)
	}
	return out
}

func fieldPaths(prefix string, v any, visit func(string)) {
	switch v := v.(type) {
	case map[string]any:
		for k, child := range v {
			visit(prefix + k)
			if prefix+k == "layers" {
				continue // its keys are the paths themselves, held to the contract by their own test
			}
			fieldPaths(prefix+k+".", child, visit)
		}
	case []any:
		for _, child := range v {
			fieldPaths(prefix, child, visit)
		}
	}
}

func TestOnlyAllowListedFieldsLeaveTheStore(t *testing.T) {
	st := fixtureStore(t)
	doc := export(t, st, true)
	seen := map[string]bool{}
	for i, line := range rawLines(t, doc) {
		kind, _ := line["type"].(string)
		if (i == 0) != (kind == "manifest") {
			t.Fatalf("line %d has type %q; the manifest is the first line and only that", i, kind)
		}
		fields := strings.Fields(allowed[kind])
		fieldPaths("", line, func(path string) {
			seen[kind+" "+path] = true
			if !slices.Contains(fields, path) {
				t.Errorf("%s line carries %q, which is not allow-listed", kind, path)
			}
		})
	}
	for kind, fields := range allowed {
		for _, path := range strings.Fields(fields) {
			if !seen[kind+" "+path] {
				t.Errorf("%s line never carries %q; the fixture or the allow-list is stale", kind, path)
			}
		}
	}

	salt, err := st.RepositorySalt(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range append(forbidden(), hex.EncodeToString(salt)) {
		if bytes.Contains(doc, []byte(secret)) {
			t.Errorf("the document carries %q", secret)
		}
	}
}

func TestTheManifestStatesEachSource(t *testing.T) {
	c := exportConsumed(t, fixtureStore(t))
	got := map[string]string{}
	for _, s := range c.Manifest.Sources {
		tier, skipped := "null", "null"
		if s.Tier != nil {
			tier = *s.Tier
		}
		if s.LastRun != nil {
			skipped = strconv.Itoa(s.LastRun.Skipped)
		}
		got[s.Tool] = fmt.Sprintf("%s/%s/%t", tier, skipped, slices.Contains(s.Answers, "ai.tokens.total"))
	}
	want := map[string]string{
		"agy": "activity-only/null/false", "claude-code": "deep/3/true", "codex": "standard/null/true",
		"gemini-cli": "standard/0/true", "plugin:mine": "null/null/true",
	}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("sources (tier/skipped/tokens) = %v, want %v", got, want)
	}
}

func TestStepsAreIncludedOnlyOnRequest(t *testing.T) {
	st := fixtureStore(t)
	without := rawLines(t, export(t, st, false))
	if got := lookup(without[0], "counts.steps"); got != nil {
		t.Errorf("counts.steps without --steps = %v, want null", got)
	}
	with := rawLines(t, export(t, st, true))
	if got := lookup(with[0], "counts.steps"); got != 3.0 {
		t.Errorf("counts.steps = %v, want 3", got)
	}
	var got []string
	for _, l := range with {
		if l["type"] == "step" {
			got = append(got, fmt.Sprint(l["timeline"], l["seq"], l["kind"], l["outcome"], l["target"]))
		}
	}
	want := []string{
		fmt.Sprint(0.0, 1.0, "assistant", nil, nil), fmt.Sprint(0.0, 2.0, "edit", "ok", 1.0),
		fmt.Sprint(1.0, 1.0, "read", "error", 2.0),
	}
	if !slices.Equal(got, want) {
		t.Errorf("steps = %q, want %q", got, want)
	}
}

func TestTheSameStoreAndClockGiveTheSameBytes(t *testing.T) {
	st := fixtureStore(t)
	if first, second := export(t, st, true), export(t, st, true); !bytes.Equal(first, second) {
		t.Error("two exports of one store differ")
	}
}

func TestAPooledStoreIsRefused(t *testing.T) {
	st := fixtureStore(t)
	member := claudeTurn("s-member", "alice:raw-1", "", 0)
	member.Member, member.Timestamp = "alice", since.AddDate(0, 0, -90)
	if _, err := st.InsertSynced(context.Background(), []usage.Record{member}); err != nil {
		t.Fatal(err)
	}
	_, err := snapshot.Take(context.Background(), st, &snapshot.Options{Since: since, Now: clock})
	if !errors.Is(err, store.ErrMemberRows) {
		t.Fatalf("err = %v, want ErrMemberRows for a member row outside the window", err)
	}
}
