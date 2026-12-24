package snapshot

// A pointer field is null when the record's source does not record it. A zero is a measurement.

// Usage is one stored record. Key identifies it across documents without revealing the source's
// own identifier.
type Usage struct {
	Type        string     `json:"type"`
	Key         string     `json:"key"`
	Ts          string     `json:"ts"`
	Tool        string     `json:"tool"`
	Model       *string    `json:"model"`
	Granularity string     `json:"granularity"`
	Entrypoint  *string    `json:"entrypoint"`
	Session     string     `json:"session"`
	Sidechain   *bool      `json:"sidechain"`
	Project     *string    `json:"project"`
	Repository  Repository `json:"repository"`
	Tokens      Tokens     `json:"tokens"`
	Activity    Activity   `json:"activity"`
	Labels      Labels     `json:"labels"`
	Cost        Cost       `json:"cost"`
	State       string     `json:"state"`
}

// Tokens is a record's token counters. The billable total is Input, Output, CacheRead and
// CacheWrite; CacheWrite1h is a part of CacheWrite and Reasoning a part of Output.
type Tokens struct {
	Input        *int64 `json:"input"`
	Output       *int64 `json:"output"`
	CacheRead    *int64 `json:"cacheRead"`
	CacheWrite   *int64 `json:"cacheWrite"`
	CacheWrite1h *int64 `json:"cacheWrite1h"`
	Reasoning    *int64 `json:"reasoning"`
}

// Activity is what the record did. ToolReads..ToolOther split ToolCalls by purpose.
type Activity struct {
	LinesAdded   *int64 `json:"linesAdded"`
	LinesRemoved *int64 `json:"linesRemoved"`
	Edits        *int64 `json:"edits"`
	ToolCalls    *int64 `json:"toolCalls"`
	ToolReads    *int64 `json:"toolReads"`
	ToolSearches *int64 `json:"toolSearches"`
	ToolCommands *int64 `json:"toolCommands"`
	ToolWrites   *int64 `json:"toolWrites"`
	ToolOther    *int64 `json:"toolOther"`
	ToolErrors   *int64 `json:"toolErrors"`
	Rejected     *int64 `json:"rejected"`
	Compactions  *int64 `json:"compactions"`
	ReworkLines  *int64 `json:"reworkLines"`
}

// Labels are the categories the tool itself assigned, null when it assigned none.
type Labels struct {
	Skill           *string `json:"skill"`
	Agent           *string `json:"agent"`
	CacheMissReason *string `json:"cacheMissReason"`
}

// Cost is an API-equivalent estimate, never a billed amount. PriceModel is the table entry that
// priced it, which can differ from the record's model by a date or context-window suffix.
type Cost struct {
	USD        *float64 `json:"usd"`
	Priced     bool     `json:"priced"`
	PriceModel *string  `json:"priceModel"`
	Retained   bool     `json:"retained"`
}

// Session is one session's share of the window. Model is representative: a sub-agent can run
// under another one inside the same session. StartClass is how the session was started, by class and
// never by the source's own name for it: a rate over sessions of different classes measures how often
// a script ran.
type Session struct {
	Type              string     `json:"type"`
	Session           string     `json:"session"`
	Tool              string     `json:"tool"`
	StartClass        string     `json:"startClass"`
	Model             *string    `json:"model"`
	Project           *string    `json:"project"`
	Repository        Repository `json:"repository"`
	FirstTs           string     `json:"firstTs"`
	LastTs            string     `json:"lastTs"`
	Turns             *int64     `json:"turns"`
	ActiveMinutes     *float64   `json:"activeMinutes"`
	OutputTokens      *int64     `json:"outputTokens"`
	PeakContextTokens *int64     `json:"peakContextTokens"`
	Edits             *int64     `json:"edits"`
	Compactions       *int64     `json:"compactions"`
}

// Step is one position of a session's sequence. Timeline is 0 for the main loop and numbers the
// session's sub-agent sequences from 1. The store's own timeline id can carry a name somebody
// chose, so it is not exported. Target is comparable only within one timeline.
type Step struct {
	Type     string  `json:"type"`
	Session  string  `json:"session"`
	Timeline int     `json:"timeline"`
	Seq      int64   `json:"seq"`
	Ts       string  `json:"ts"`
	Kind     string  `json:"kind"`
	Outcome  *string `json:"outcome"`
	Target   *int64  `json:"target"`
}
