package i18n

// Dashboard is the Assay page's static UI chrome: the eyebrows, headers, labels, and
// footer lines that read the same on every render, independent of the queried data.
//
// Not every visible string routes through here. Three connector words are CSS `content:`
// values in dashboard.html.tmpl's <style> block (the "How to read — ", "Note — ", and
// "— " prefixes on .entry__howto/.entry__caveat/.entry__takeaway): they render from
// static stylesheet text, not from template data, so this seam does not reach them. The
// inline theme-toggle <script>'s own two aria-label strings are the same kind of
// exception, in JS rather than CSS. Both are deliberate, narrow carve-outs, not gaps.
type Dashboard struct {
	ReportEyebrow   string // masthead: "<ReportEyebrow> · <window>"
	StatusChip      string // masthead: local/offline status pill
	ToggleDarkLabel string // masthead: theme toggle button's initial (light-mode) aria-label
	VerdictLabel    string // "Assay verdict" panel label and faceplate aria-label
	ProvLabel       string // faceplate cell / ledger entry: the "Prov." caveat-present stamp
	LayerHint       string // ledger entry: tooltip on the measurement-layer label
	ConfidenceLabel string // ledger entry: prefix for what a verdict rests on
	ReadsSuffix     string // panel label: "<n> <ReadsSuffix>"
	// The lead section: the few findings worth a week's attention, the rule that ordered
	// them, and what a window with none of them says instead.
	WorthAttentionLabel   string
	OfSuffix              string
	RankingRule           string
	NothingWorthAttention string
	DimensionsSuffix      string // faceplate aria-label: "<n> <DimensionsSuffix>"
	AssayLabel            string // "Assay" -- all-projects panel label and drilldown title
	AllProjects           string // all-projects panel label
	ProjectsSuffix        string // panel label: "<n> <ProjectsSuffix>"
	SessionsLabel         string // a column label and the team list's unit
	EverySessionLabel     string // unit of a session count over the whole window, beside figures read over fewer
	ProjectSessionsLabel  string // unit of the drilldown's session count, which leaves out sessions that span projects
	ActiveDaysSuffix      string // panel label: "<n> <ActiveDaysSuffix>"
	NoBarsInWindow        string // a ledger entry's Bars section, present but empty
	DrillSubtitle         string // drilldown section's one-line description
	AILinesLabel          string // a stat label and a subpath table column header
	SubpathBreakdown      string // subpath table eyebrow
	ScrollHint            string // subpath table's horizontal-scroll affordance hint
	SubpathColumn         string // subpath table's first column header
	NoSubpathData         string // subpath table empty state
	SubpathAbsentNote     string // under the subpath table, only when it withholds a line count
	TotalRow              string // subpath table's footer row label
	CostBasisPrefix       string // footnote, before the computed cost-basis value
	CostBasisSuffix       string // footnote's fixed tagline, after the value
	DirectionalCaveat     string // colophon line: the directional/privacy-posture note
	LineCoverageCaveat    string // colophon line: which tools contribute AI-line counts
	QualityCaveat         string // colophon line: what no figure on the page measures
	AnonymizedCaveat      string // colophon line, shown only when project names are pseudonymized
	TeamPanelLabel        string // Team section's panel-label title, present only on a central store
	MembersSuffix         string // panel label: "<n> <MembersSuffix>"
	TeamCaption           string // Team section's one-line honesty caption
	TeamSuppressedCaption string // Team section's explanation for a narrow cohort
	TeamBandsLabel        string // Team section's aggregate session-band label
	TeamTotalPrefix       string // Team section: prefix for the whole-team lines and cost
}

var enDashboard = Dashboard{
	ReportEyebrow:   "Assay report",
	StatusChip:      "Local · Offline",
	ToggleDarkLabel: "Switch to dark theme",
	VerdictLabel:    "Assay verdict",
	ProvLabel:       "Prov.",
	LayerHint:       "Which measurement layer this verdict rests on: activity (what happened), output (what was produced), outcome (whether it held) or impact (value delivered). assaio never relabels one as another.",
	ConfidenceLabel: "Confidence",
	ReadsSuffix:     "reads",

	WorthAttentionLabel:   "Worth a week's attention",
	OfSuffix:              "of",
	RankingRule:           "Order is these reasons, not a score; findings whose reasons match are ordered by name. Every read is below.",
	NothingWorthAttention: "Nothing this window. Every read is either fine, withheld, or resting on too little to act on — so nothing is promoted rather than leading with the least weak one.",
	DimensionsSuffix:      "dimensions",
	AssayLabel:            "Assay",
	AllProjects:           "all projects",
	ProjectsSuffix:        "projects",
	SessionsLabel:         "sessions",
	EverySessionLabel:     "sessions, scripted runs included",
	ProjectSessionsLabel:  "sessions recorded in this project alone, scripted runs included",
	ActiveDaysSuffix:      "active days",
	NoBarsInWindow:        "(none in this window)",
	DrillSubtitle:         "One project, broken down by repository subpath.",
	AILinesLabel:          "AI lines",
	SubpathBreakdown:      "Subpath breakdown",
	ScrollHint:            "· scrolls →",
	SubpathColumn:         "Subpath",
	NoSubpathData:         "No subpath breakdown available.",
	SubpathAbsentNote:     "— means no line count can be stated there. A source used in that subpath does not record changed lines. The missing count is not zero. The total includes only recorded lines.",
	TotalRow:              "Total",
	CostBasisPrefix:       "Cost basis",
	CostBasisSuffix:       "the denominator, not the grade.",
	DirectionalCaveat:     "Directional assay -- aggregate and pseudonymized by default; per-person requires an explicit opt-in (team mode).",
	LineCoverageCaveat:    "AI-line signals come only from sources that record changed lines; the rest contribute cost but no line counts -- run `assaio-agent signals coverage`.",
	QualityCaveat:         "No built-in figure on this page measures quality. None shows whether the lines survived in the main branch or caused bugs.",
	AnonymizedCaveat:      "Project names pseudonymized for sharing -- run with --no-anonymize for real names.",
	TeamPanelLabel:        "Team",
	MembersSuffix:         "members",
	TeamCaption:           "Team adoption shows AI use by sessions. With fewer than five distinct synced members in the selected window, it shows session bands instead of member rows. Otherwise, it lists pseudonymous members alphabetically, never ranked. --no-anonymize reveals project names, never people. Lines and cost are for the whole team, never a member. This panel is not a scoreboard.",
	TeamSuppressedCaption: "Fewer than five distinct synced members in this window: member rows are hidden. This session distribution is aggregate.",
	TeamBandsLabel:        "Members by session band",
	TeamTotalPrefix:       "Together:",
}
