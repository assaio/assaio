package share

import (
	"fmt"
	"sort"
	"strings"

	"github.com/assaio/assaio/internal/humanize"
	"github.com/assaio/assaio/internal/store"
)

// Hashtag names what people are joining rather than the tool they installed, because a
// tag that reads as a vendor's name is a tag nobody re-uses. It is on every post and on
// the artwork: a caption is dropped when an image is re-shared, and the image is the part
// that travels.
const Hashtag = "#ProofOfPrompt"

// InstallCommand and ShareCommand are the two lines that turn a reader into the next
// poster. They are in the post itself rather than behind a link: "two commands" is only
// persuasive when both are visible and countable.
const (
	InstallCommand = "brew install assaio/tap/assaio-agent"
	ShareCommand   = "assaio-agent share"
	// Site is named in the post as well as on the artwork: a reader who wants to know what
	// produced these numbers before running anything needs somewhere to go that is not a
	// shell command.
	Site = "assaio.dev"
)

// post writes the text that travels with the image. Two halves, because a post that only
// flatters is read as an advert and a post that only confesses is read as a complaint: the
// fame half is what the window produced, the shame half is the same window's own reserve.
// It closes on the two commands and a question, which together are the whole distribution
// mechanism -- a reader who is asked for their number, and shown exactly how much work
// answering costs, is a reader who makes the next card.
func post(a *Assay, f *facts) string {
	var b strings.Builder
	fmt.Fprintf(&b, "My %s of AI, measured rather than guessed.\n\n", a.Window)
	// Em dash rather than padded columns: the destination is a proportional font, where two
	// spaces after FAME line up with nothing. Each line also stands on its own, because the
	// composers that strip blank lines on paste turn a block layout into one wall of text.
	if fame := fameLine(f); fame != "" {
		fmt.Fprintf(&b, "FAME — %s\n", fame)
	}
	fmt.Fprintf(&b, "SHAME — %s\n\n", shameLine(a, f))
	// Its own paragraph, never a clause of FAME: a direction beside the achievement half reads
	// as a result, and two directions in one clause read as a ratio nobody measured.
	if a.Trend.readable() {
		fmt.Fprintf(&b, "%s\n\n", trendPost(&a.Trend))
	}
	if hookInPost(&a.Hook) {
		fmt.Fprintf(&b, "%s\n\n", a.Hook.Line)
	}
	if limit := postScope(a, f); limit != "" {
		fmt.Fprintf(&b, "%s\n\n", limit)
	}
	b.WriteString("Counted locally from my own session logs: nothing uploaded, no account, no repository names.\n\n")
	b.WriteString("Two commands and you have yours:\n")
	// One line, unindented: leading spaces are stripped on paste, which left the second
	// command hanging under a broken indent.
	fmt.Fprintf(&b, "%s && %s\n\n", InstallCommand, ShareCommand)
	fmt.Fprintf(&b, "%s\n\n", Site)
	fmt.Fprintf(&b, "%s — what are your numbers of fame or shame? ;)", Hashtag)
	return b.String()
}

// hookInPost keeps the card's opening line out of the post when FAME already states its subject.
func hookInPost(h *Hook) bool { return h.Family != "scale" && h.Family != "money" && h.Line != "" }

// postScope is the scope of the post's session figures, "" when it states none. The post is read
// without the image, so the limit on the frames does not reach it. A line that states one exists
// only over counted sessions, so the clause always has a population to name.
func postScope(a *Assay, f *facts) string {
	stated := hookInPost(&a.Hook) && a.Hook.sessions || a.Profile.sessions || a.Profile.Line == "" && f.conversational.ok
	if !stated {
		return ""
	}
	return "Session figures: " + scopeClause(f) + "."
}

func trendPost(t *Trend) string {
	lines := []string{"Week over week, " + t.Clause + ":"}
	for _, m := range []Move{t.Tokens, t.Lines} {
		lines = append(lines, m.Label+" "+m.Value+" · "+m.Layer+" ("+m.Note+")")
	}
	return strings.Join(lines, "\n")
}

func fameLine(f *facts) string {
	var parts []string
	if f.tokensOK {
		parts = append(parts, humanize.Count(f.tokens)+" tokens")
	}
	if f.linesOK {
		parts = append(parts, humanize.Int(f.lines)+" lines")
	}
	if f.perHundred != "" && !f.lineRate.LeavesOut() {
		parts = append(parts, f.perHundred+" per 100")
	}
	return strings.Join(parts, ", ")
}

// shameLine quotes the profile's own reserve, so the post cannot praise a window the card
// is simultaneously flagging.
func shameLine(a *Assay, f *facts) string {
	if a.Profile.Line != "" {
		return a.Profile.Line
	}
	if f.conversational.ok {
		return f.conversational.text() + " of my " + f.scope.Noun() + " recorded no file edit"
	}
	return "no profile axis could be measured in this window"
}

// fine is the card's small print. Every line is a limit on what the numbers above may be
// read as, and the list is assembled from what this window actually did -- an unpriced
// window says so, a sample run says so.
func fine(f *facts, v verdicts, sample bool) []string {
	out := []string{
		"Activity and output layers. Nothing here claims the code was good, only that it was written.",
		"Cost is an estimate at public pay-as-you-go API prices, not an actual bill; flat plans bill differently.",
		"Prompts and source code were not collected. No repository, branch, path, skill or sub-agent is named.",
	}
	if sample {
		out = append([]string{"Sample data from `assaio-agent demo` — not a real machine's usage."}, out...)
	}
	out = append(out, scopeFine(f)...)
	if s := v.value("coverage", "activity coverage"); s != "" {
		out = append(out, fmt.Sprintf("Activity coverage %s, priced coverage %s, over %d active days.", s, v.value("coverage", "priced coverage"), f.activeDays))
	}
	return out
}

// publishableTool keeps a built-in tool's name and collapses everything else. An out-of-tree
// parser is stored as "plugin:<name>" where the name is a string from the user's own config
// (ADR 0003) -- "plugin:acme-internal-billing" is exactly the kind of label the redaction rule
// exists to keep off a public card, and the vendor-fact argument that licenses naming
// claude-code does not reach it.
func publishableTool(tool string) string {
	switch tool {
	case "claude-code", "codex", "gemini-cli", "copilot-cli", "cline":
		return tool
	default:
		return "a plugin source"
	}
}

// toolSlices ranks the window's tools by tokens. Naming a tool is deliberate and is the
// one dimension besides models the redaction rule permits: which coding agent ran is a
// public fact about a vendor, not about the person who ran it.
func toolSlices(rows []store.UsageRow) []Slice {
	totals := map[string]int64{}
	var all int64
	for i := range rows {
		r := &rows[i]
		n := r.In + r.Out + r.CacheRead + r.CacheWrite
		totals[publishableTool(r.Tool)] += n
		all += n
	}
	if all == 0 {
		return nil
	}
	names := make([]string, 0, len(totals))
	for name := range totals {
		names = append(names, name)
	}
	sort.Slice(names, func(i, j int) bool {
		if totals[names[i]] != totals[names[j]] {
			return totals[names[i]] > totals[names[j]]
		}
		return names[i] < names[j]
	})
	out := make([]Slice, 0, len(names))
	for i, name := range names {
		hue := 4
		if i < 4 {
			hue = i
		}
		out = append(out, Slice{
			Label: name,
			Value: humanize.PercentAt(float64(totals[name])/float64(all), 1),
			Frac:  float64(totals[name]) / float64(all),
			Hue:   hue,
		})
	}
	return out
}
