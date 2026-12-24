package claude

// compactBoundary is Claude Code's subtype marking a context overflow. Named once because both
// readings of the transcript -- records and steps -- must agree on what a compaction is.
const compactBoundary = "compact_boundary"

// markCompaction reports whether the line is one of Claude Code's two markers for a context
// overflow that got summarized -- subtype "compact_boundary", or isCompactSummary true -- and
// whether it is an event not counted yet, which it then attributes to the last assistant record.
// A compaction before any assistant record has nothing to attribute to and is dropped.
//
// The two markers are one event. The summary answers its boundary directly or after lines of
// other kinds, as long as no record came between; markers that touch are one event in either
// order; a marker that arrives alone still counts. Counting per marker reports every compaction
// twice, with nothing outside the parser to check it against.
func (st *parseState) markCompaction(isCompactSummary bool, subtype string) (marker, counted bool) {
	boundary := subtype == compactBoundary
	if !isCompactSummary && !boundary {
		st.inCompaction = false
		return false, false
	}
	touching := st.inCompaction
	answers := isCompactSummary && st.awaitingSummary == len(st.out)+1
	st.inCompaction = true
	switch {
	case isCompactSummary:
		st.awaitingSummary = 0
	case !touching:
		st.awaitingSummary = len(st.out) + 1
	}
	if touching || answers || st.last < 0 {
		return true, false
	}
	st.out[st.last].Compactions++
	return true, true
}
