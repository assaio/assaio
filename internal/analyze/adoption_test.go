package analyze

import (
	"strings"
	"testing"
	"time"

	"github.com/assaio/assaio/internal/store"
)

// adoptionWindow spreads terminal usage over the projects given, with was and now tokens in the
// two weeks a trend compares and lines moving the opposite way, so a direction read off output
// would show.
func adoptionWindow(projects []string, was, now int64) Input {
	usage := []store.UsageRow{{Day: "2026-06-25", Tool: deepTool, Project: projects[0], Entrypoint: "cli", In: 1000}}
	for _, p := range projects {
		usage = append(usage,
			store.UsageRow{Day: "2026-07-01", Tool: deepTool, Project: p, Entrypoint: "cli", In: was, LinesAdded: now},
			store.UsageRow{Day: "2026-07-10", Tool: deepTool, Project: p, Entrypoint: "cli", In: now, LinesAdded: was})
	}
	sessions := startedAs("cli", 4)
	for i := range sessions {
		sessions[i].Project = projects[i%len(projects)]
	}
	return BuildInput(usage, sessions, testPrices(), validatorsTestNow, 7*24*time.Hour, Delegation{})
}

func TestAdoptionStatesBreadthAndDirectionSeparately(t *testing.T) {
	unreadable := func(in Input) Input {
		in.HistoryStart = time.Date(2026, 7, 2, 9, 0, 0, 0, time.UTC)
		return in
	}
	scripted := func(in Input, also ...string) Input {
		in.Sessions = startedAs("sdk-py", 4)
		for i := range in.Usage {
			in.Usage[i].Entrypoint = "sdk-py"
		}
		for _, entrypoint := range also {
			in.Sessions = append(in.Sessions, startedAs(entrypoint, 1)...)
		}
		return in
	}
	scriptedElsewhere := func(in Input) Input {
		for i := range in.Sessions {
			in.Sessions[i].Project = "web"
		}
		for i := range in.Usage {
			if in.Usage[i].Project == "api" {
				in.Usage[i].Entrypoint = "exec"
			}
		}
		script := startedAs("exec", 1)
		script[0].Project = "api"
		in.Sessions = append(in.Sessions, script...)
		return in
	}
	// The store leaves a session's project blank when its rows name more than one.
	inBothProjects := func(in Input) Input {
		for i := range in.Sessions {
			in.Sessions[i].Project = ""
		}
		return in
	}
	one, two, none := []string{"web"}, []string{"web", "api"}, []string{""}
	for _, tc := range []struct {
		name      string
		in        Input
		read      string
		breadth   string
		direction string
	}{
		{"one project, more tokens", adoptionWindow(one, 1000, 4000), "good", "in one project", "Token use is up"},
		{"one project, fewer tokens and more lines", adoptionWindow(one, 4000, 1000), "watch", "in one project", "Token use is down"},
		{"one project, no change", adoptionWindow(one, 2000, 2000), "watch", "in one project", "unchanged"},
		{"one project, unreadable trend", unreadable(adoptionWindow(one, 1000, 4000)), "neutral", "in one project", "direction cannot be read: store history begins Jul 2"},
		{"two projects, more tokens", adoptionWindow(two, 1000, 4000), "good", "broad across projects", "Token use is up"},
		{"two projects, unreadable trend", unreadable(adoptionWindow(two, 1000, 4000)), "good", "broad across projects", "direction cannot be read"},
		{"two projects, only scripted sessions, unreadable trend", unreadable(scripted(adoptionWindow(two, 1000, 4000))), "neutral", "no session here is recorded as run from a terminal", "direction cannot be read"},
		{"two projects, one terminal session among scripted ones", scripted(adoptionWindow(two, 4000, 1000), "cli"), "watch", "too few terminal sessions", "Token use is down"},
		{"only a script ran in the second project", unreadable(scriptedElsewhere(adoptionWindow(two, 1000, 4000))), "neutral", "the terminal sessions counted here name at most one", "direction cannot be read"},
		{"every terminal session worked in both projects", unreadable(inBothProjects(adoptionWindow(two, 1000, 4000))), "good", "broad across projects", "direction cannot be read"},
		{"one project beside usage naming none", adoptionWindow([]string{"web", ""}, 1000, 4000), "good", "names a single project. The rest names no project", "Token use is up"},
		{"no project recorded, more tokens", adoptionWindow(none, 1000, 4000), "good", "breadth cannot be read", "Token use is up"},
		{"no project recorded, unreadable trend", unreadable(adoptionWindow(none, 1000, 4000)), "neutral", "breadth cannot be read", "direction cannot be read"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := mustGet(t, adoptionName).Analyze(tc.in)
			if got.Read.Key != tc.read {
				t.Errorf("Read = %+v, want %q", got.Read, tc.read)
			}
			for _, want := range []string{tc.breadth, tc.direction} {
				if !strings.Contains(got.Takeaway, want) {
					t.Errorf("Takeaway = %q, want it to say %q", got.Takeaway, want)
				}
			}
			if broad := strings.Contains(got.Takeaway, "is broad"); broad != strings.Contains(tc.breadth, "broad") {
				t.Errorf("Takeaway = %q: broad said = %v", got.Takeaway, broad)
			}
			if strings.Contains(got.Takeaway, "flat") {
				t.Errorf("Takeaway = %q, calls a trend flat", got.Takeaway)
			}
		})
	}
}

// The sessions figure stands beside figures read over a narrower population, so it names its own.
func TestAdoptionSessionsFigureStatesItsPopulation(t *testing.T) {
	in := adoptionWindow([]string{"web"}, 1000, 4000)
	in.Sessions = append(in.Sessions, startedAs("exec", 3)...)
	got := findFigure(t, mustGet(t, adoptionName).Analyze(in).Figures, "sessions")
	if got.Value != "7" || got.Note != "every session, scripted runs included" {
		t.Errorf("sessions = %+v, want all 7 with their population", got)
	}
}
