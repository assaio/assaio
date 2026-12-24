package snapshot

import "github.com/assaio/assaio/internal/layer"

// figureLayers is the measurement layer of every figure in the manifest's counts and on a record
// line, keyed by line type and field path. Lines are output; everything else, cost included, is
// activity: no figure here says whether the work held.
func figureLayers() map[string]layer.Layer {
	out := map[string]layer.Layer{}
	for _, path := range []string{
		"usage.activity.linesAdded", "usage.activity.linesRemoved", "usage.activity.reworkLines",
	} {
		out[path] = layer.Output
	}
	for _, path := range []string{
		"manifest.counts.usage", "manifest.counts.sessions", "manifest.counts.steps",
		"manifest.counts.unpricedUsage", "manifest.counts.unpricedTokens",
		"manifest.counts.untokenedUsage", "manifest.counts.lineBlindUsage",
		"manifest.counts.repository.resolved", "manifest.counts.repository.unresolved",
		"manifest.counts.repository.ambiguous",
		"usage.tokens.input", "usage.tokens.output", "usage.tokens.cacheRead",
		"usage.tokens.cacheWrite", "usage.tokens.cacheWrite1h", "usage.tokens.reasoning",
		"usage.activity.edits", "usage.activity.toolCalls", "usage.activity.toolReads",
		"usage.activity.toolSearches", "usage.activity.toolCommands", "usage.activity.toolWrites",
		"usage.activity.toolOther", "usage.activity.toolErrors", "usage.activity.rejected",
		"usage.activity.compactions", "usage.cost.usd",
		"session.turns", "session.activeMinutes", "session.outputTokens",
		"session.peakContextTokens", "session.edits", "session.compactions",
		"step.outcome",
	} {
		out[path] = layer.Activity
	}
	return out
}
