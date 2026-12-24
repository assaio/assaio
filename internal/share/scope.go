package share

import "github.com/assaio/assaio/internal/humanize"

// sessionCount is the card's session count with the population it is a count of, or "" when no
// session of the window is in scope: a zero would claim nobody ran one. Tokens, lines and cost
// are not narrowed by how a session started, so it never shares a line with one of them.
func sessionCount(f *facts) string {
	if f.sessions == 0 {
		return ""
	}
	return humanize.Int(f.sessions) + " " + f.scope.Noun()
}

// scopeLimit is the short form of the session scope, for the line every frame carries. "" for a
// window with no session, which has no session figure to limit.
func scopeLimit(f *facts) string {
	switch {
	case f.scope.Total() == 0:
		return ""
	case f.sessions == 0:
		return "no session figure: none is " + f.scope.FromTerminal()
	}
	return "session figures: " + scopeClause(f)
}

// scopeClause is who the session figures cover, the share of the window they leave out, and that
// the figures beside them are not narrowed by how a session started.
func scopeClause(f *facts) string {
	line := "terminal sessions only"
	if !f.scope.Terminal() {
		line = "only sessions with no start this build could read, which may include scripted runs"
	}
	if f.scope.Excluded() == 0 {
		return line
	}
	return line + ", " + f.scope.LeftOutShare() + " of sessions left out · all launch methods: recorded tokens and lines, cost where priced"
}

// withheldShares says why a session share the report prints can be missing here. It is true of
// every window, so it is printed whether or not this one lost a share.
const withheldShares = "The card omits a session share if any counted session lacks a value or the report withholds its verdict, usually because too few sessions qualify. For start-time shares, too few sessions with recorded focused time can rule them out even with enough starts. These shares also require both the window start and the store's earliest record to be at least seven days ago."

// scopeFine is the small print of the session figures. It never names a recorded start: a source
// may write any text there, and this page is made to be posted.
func scopeFine(f *facts) []string {
	if f.scope.Total() == 0 {
		return nil
	}
	return []string{f.scope.PublicCaveat("the session figures"), withheldShares}
}

// scopedCount is the bare session count, "—" when the window's sessions are all out of scope.
func scopedCount(f *facts) string {
	if f.sessions == 0 && f.scope.Total() > 0 {
		return "—"
	}
	return humanize.Int(f.sessions)
}
