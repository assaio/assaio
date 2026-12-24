// Package snapshot renders the stored records of a window as one versioned NDJSON document an
// outside program can total for itself: a manifest line, then allow-listed records. The JSON
// tags in this file are the public contract; the store types behind them are not.
package snapshot

import "github.com/assaio/assaio/internal/layer"

// Schema names the document's contract. A change that moves or re-means a field gets a new one.
const Schema = "assaio.snapshot/v1"

// OneStore is the only Manifest.Scope: the document describes what one local store recorded. Files
// from several stores carry nothing that says whose activity each one is, so joining them into a
// per-person table is not a use the contract supports.
const OneStore = "one-store"

// Manifest is the first line: what the document covers, what its sources can answer, and the
// size of every population a total leaves out.
type Manifest struct {
	Type        string     `json:"type"`
	Schema      string     `json:"schema"`
	Scope       string     `json:"scope"`
	Build       string     `json:"build"`
	GeneratedAt string     `json:"generatedAt"`
	Window      Window     `json:"window"`
	Grain       string     `json:"grain"`
	PriceTable  PriceTable `json:"priceTable"`
	CostBasis   string     `json:"costBasis"`
	Semantics   Semantics  `json:"semantics"`
	// Layers is the measurement layer of every figure in Counts and on a usage, session or step line,
	// by line type and field path. PriceTable and each source's LastRun describe the prices and the
	// reading rather than the usage, and have none.
	Layers  map[string]layer.Layer `json:"layers"`
	Sources []Source               `json:"sources"`
	Counts  Counts                 `json:"counts"`
	Steps   StepScope              `json:"steps"`
}

// Window is the span read. Since is an inclusive floor. Until is when the store was read, not a
// filter: `report` applies no upper bound either, so a record stamped ahead of the clock is in both.
type Window struct {
	Since string `json:"since"`
	Until string `json:"until"`
}

// PriceTable identifies the prices behind every cost. Retained counts the models priced only at
// the last list price of an entry the table no longer publishes; Models excludes them.
type PriceTable struct {
	SnapshotDate string `json:"snapshotDate"`
	Models       int    `json:"models"`
	Retained     int    `json:"retained"`
}

// Semantics tells a consumer how two documents combine: the later one of a window replaces the
// earlier, because a re-read may have corrected or removed any row in it.
type Semantics struct {
	Snapshot    string `json:"snapshot"`
	Corrections string `json:"corrections"`
}

// Source is one tool's declared capability. Tier is null for a tool the depth registry does not
// describe, and Answers then holds only what the parser-plugin protocol guarantees.
type Source struct {
	Tool    string   `json:"tool"`
	Tier    *string  `json:"tier"`
	Answers []string `json:"answers"`
	LastRun *Run     `json:"lastRun"`
}

// Run is a source's most recent ingest pass. Skipped is what it read and refused.
type Run struct {
	RanAt      string `json:"ranAt"`
	Discovered int    `json:"discovered"`
	Parsed     int    `json:"parsed"`
	Records    int    `json:"records"`
	Skipped    int    `json:"skipped"`
	ZeroToken  int    `json:"zeroToken"`
}

// Counts sizes the document and its excluded populations, in usage records unless named
// otherwise. UnpricedUsage includes UntokenedUsage: a record with no token counter has nothing
// to price. LineBlindUsage is the records whose source records no lines, which a line total leaves
// out. Steps is null when the document carries none by request.
type Counts struct {
	Usage          int              `json:"usage"`
	Sessions       int              `json:"sessions"`
	Steps          *int             `json:"steps"`
	UnpricedUsage  int              `json:"unpricedUsage"`
	UnpricedTokens int64            `json:"unpricedTokens"`
	UntokenedUsage int              `json:"untokenedUsage"`
	LineBlindUsage int              `json:"lineBlindUsage"`
	Repository     RepositoryCounts `json:"repository"`
}

// RepositoryCounts splits the usage records by how far their repository identity is known.
type RepositoryCounts struct {
	Resolved   int `json:"resolved"`
	Unresolved int `json:"unresolved"`
	Ambiguous  int `json:"ambiguous"`
}

// StepScope says whether steps are included and how far back the store holds any. Horizon is
// null for a store with no steps.
type StepScope struct {
	Included bool    `json:"included"`
	Horizon  *string `json:"horizon"`
}

// Repository is a record's identity claim. Ref is local to one document: it tells repositories
// sharing a project name apart and joins nothing outside it.
type Repository struct {
	Status string  `json:"status"`
	Ref    *string `json:"ref"`
}

// The closed vocabulary of Repository.Status.
const (
	Resolved   = "resolved"
	Unresolved = "unresolved"
	Ambiguous  = "ambiguous"
)
