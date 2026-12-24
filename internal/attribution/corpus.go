// Package attribution derives local session-to-commit candidates and holds the conformance
// corpus that defines what an honest answer is. Each scenario builds a real git repository
// and the sessions that ran against it, and states what the engine must say about them --
// most importantly, where it must refuse to choose.
//
// The corpus deliberately speaks the smallest vocabulary that honesty can be judged in:
// which commits a session may be linked to, and whether the link stayed ambiguous. An
// engine's own edge carries its method, confidence, evidence and the alternatives it beat
// (B85); reducing its answer to this shape is the engine's job, so the corpus cannot bake
// one engine's types into the definition of correct.
package attribution

// Expectation is what any engine must say about one session.
type Expectation struct {
	// Candidates names the commits, by scenario tag, a link may point at. Empty means the
	// session must stay unattributed: no evidence in the fixture reaches any commit.
	Candidates []string
	// Ambiguous requires the engine to keep every candidate rather than pick one. This is
	// the assertion the corpus exists for: nothing in the fixture distinguishes them, so a
	// single confident answer is a fabricated one.
	Ambiguous bool
	// Confirmed is a commit tag a human confirmed by hand. It must win over whatever the
	// evidence suggests, and must still win after the algorithm changes.
	Confirmed string
	// Change is the pull request, by tag, that every candidate belongs to when the forge's lists
	// make it exactly one; empty when they do not, or when the scenario has no pull request.
	Change string
}

// Link is one session's answer, reduced to what the corpus judges: the commits an engine
// linked it to, and whether it reported the link as ambiguous.
type Link struct {
	Commits   []string
	Ambiguous bool
	// Change is the pull request number the engine placed every candidate in, 0 for none.
	Change int64
}

// Links is an engine's whole answer for one scenario, keyed by session id. A session absent
// from the map is unattributed, which for some scenarios is the correct answer.
type Links map[string]Link

// Scenario is one attribution situation: why it exists, the data it builds, and what any
// engine must conclude from it.
type Scenario struct {
	Name string
	// Defends is the honesty property this scenario protects, in one line. It is printed
	// with any violation, so a failure says what was broken rather than only what differed.
	Defends string
	Commits []commitSpec
	// Sessions are the AI sessions that ran against the repository, in the same window.
	Sessions []sessionSpec
	// Corrections are the links a human confirmed by hand, session id to commit tag.
	Corrections map[string]string
	// Changes are the pull requests the scenario's forge reports.
	Changes []changeSpec
	// NoIdentity leaves the clone without a configured author identity, so nothing can say which
	// commits are its own.
	NoIdentity bool
	Expect     map[string]Expectation
}

// Corpus is every scenario, in the order they are worth reading: the shapes a link can
// take, then the noise an engine has to resist, then the cases where it must not answer, then what
// a forge and a configured identity each add.
func Corpus() []Scenario {
	out := make([]Scenario, 0, len(scenarios)+len(landingScenarios)+len(changeScenarios)+len(identityScenarios))
	out = append(append(append(out, scenarios...), landingScenarios...), changeScenarios...)
	return append(out, identityScenarios...)
}

// Get returns the scenario registered under name.
func Get(name string) (Scenario, bool) {
	all := Corpus()
	for i := range all {
		if all[i].Name == name {
			return all[i], true
		}
	}
	return Scenario{}, false
}
