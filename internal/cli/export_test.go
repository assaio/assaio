package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/assaio/assaio/internal/usage"
)

// runExportCLI keeps the two streams apart: which one a line lands on is the contract here.
func runExportCLI(t *testing.T, args ...string) (stdout, stderr string, err error) {
	t.Helper()
	root := NewRootCmd()
	var out, errOut bytes.Buffer
	root.SetOut(&out)
	root.SetErr(&errOut)
	root.SetArgs(append([]string{"export"}, args...))
	err = root.Execute()
	return out.String(), errOut.String(), err
}

func seedExportStore(t *testing.T, member string) {
	t.Helper()
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	seedStoreAt(t, evidenceDBPath(t), []usage.Record{{
		Tool: "claude-code", SessionID: "s1", DedupeKey: member + "raw-1", Member: strings.TrimSuffix(member, ":"),
		Timestamp: time.Now().UTC().Add(-time.Hour), Model: "claude-sonnet-4-5", Granularity: "turn",
		InputTokens: 10, Project: "acme-web", Skill: "acme-review", Agent: "acme-agent",
	}})
}

func manifestOf(t *testing.T, doc string) (schema string, usageRecords int) {
	t.Helper()
	var m struct {
		Schema string `json:"schema"`
		Counts struct {
			Usage int `json:"usage"`
		} `json:"counts"`
	}
	first, _, _ := strings.Cut(doc, "\n")
	if err := json.Unmarshal([]byte(first), &m); err != nil {
		t.Fatalf("first line is not a manifest: %v\n%s", err, doc)
	}
	return m.Schema, m.Counts.Usage
}

func TestExportPrintsToStdoutByDefault(t *testing.T) {
	seedExportStore(t, "")
	stdout, stderr, err := runExportCLI(t)
	if err != nil {
		t.Fatal(err)
	}
	if schema, n := manifestOf(t, stdout); schema != "assaio.snapshot/v1" || n != 1 {
		t.Errorf("manifest = %s with %d records", schema, n)
	}
	if stderr != "" {
		t.Errorf("stderr = %q, want nothing", stderr)
	}
}

func TestExportOutputReplacesTheFileAndLeavesStdoutEmpty(t *testing.T) {
	seedExportStore(t, "")
	dir := t.TempDir()
	path := filepath.Join(dir, "usage.ndjson")
	if err := os.WriteFile(path, []byte("an earlier snapshot"), 0o600); err != nil {
		t.Fatal(err)
	}
	stdout, stderr, err := runExportCLI(t, "--output", path)
	if err != nil {
		t.Fatal(err)
	}
	if stdout != "" || !strings.Contains(stderr, "wrote 1 usage, 1 session and 0 step records to "+path) {
		t.Errorf("stdout = %q, stderr = %q", stdout, stderr)
	}
	doc, err := os.ReadFile(path) //nolint:gosec // a path this test made
	if err != nil {
		t.Fatal(err)
	}
	if _, n := manifestOf(t, string(doc)); n != 1 {
		t.Errorf("the file counts %d records, want 1", n)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Errorf("mode = %v, want 0600", info.Mode().Perm())
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 1 {
		t.Errorf("directory holds %d entries (%v), want the snapshot alone", len(entries), err)
	}
}

// TestExportFailureKeepsThePreviousFile: a directory in the way is a rename that cannot succeed.
func TestExportFailureKeepsThePreviousFile(t *testing.T) {
	seedExportStore(t, "")
	dir := t.TempDir()
	path := filepath.Join(dir, "taken")
	if err := os.MkdirAll(filepath.Join(path, "kept"), 0o750); err != nil {
		t.Fatal(err)
	}
	if _, _, err := runExportCLI(t, "--output", path); err == nil {
		t.Fatal("export over a directory succeeded")
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 1 {
		t.Errorf("a failed export left %d entries (%v), want the one that was there", len(entries), err)
	}
}

func TestExportPseudonymizesChosenNames(t *testing.T) {
	names := []string{"acme-web", "acme-review", "acme-agent"}
	tests := []struct {
		name, config string
		wantReal     bool
	}{
		{"by default", "", false},
		{"unless privacy.anonymize is off", "privacy:\n  anonymize: false\n", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			seedExportStore(t, "")
			config := filepath.Join(t.TempDir(), "config.yaml")
			if err := os.WriteFile(config, []byte(tt.config), 0o600); err != nil {
				t.Fatal(err)
			}
			stdout, _, err := runExportCLI(t, "--config", config)
			if err != nil {
				t.Fatal(err)
			}
			for _, name := range names {
				if got := strings.Contains(stdout, `"`+name+`"`); got != tt.wantReal {
					t.Errorf("%s present = %v, want %v", name, got, tt.wantReal)
				}
			}
		})
	}
}

func TestExportOfAnEmptyWindowIsAManifestAndANote(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	stdout, stderr, err := runExportCLI(t)
	if err != nil {
		t.Fatal(err)
	}
	if _, n := manifestOf(t, stdout); n != 0 || strings.Count(stdout, "\n") != 1 {
		t.Errorf("document = %q, want the manifest alone", stdout)
	}
	if !strings.HasPrefix(stderr, "note: ") {
		t.Errorf("stderr = %q, want a note", stderr)
	}
}

func TestExportRefusesATeamStore(t *testing.T) {
	seedExportStore(t, "alice:")
	stdout, _, err := runExportCLI(t)
	if err == nil || !strings.Contains(err.Error(), "local-only") {
		t.Fatalf("err = %v, want a local-only refusal", err)
	}
	if stdout != "" {
		t.Errorf("a refused export printed %q", stdout)
	}
}

func TestExportHelpStatesItsLimits(t *testing.T) {
	command, _, err := NewRootCmd().Find([]string{"export"})
	if err != nil {
		t.Fatal(err)
	}
	help := strings.Join(strings.Fields(command.Long), " ")
	for _, want := range []string{
		"joining files from several machines into a per-person table is not a supported use",
		"the measurement layer of each of those counts and of each figure on a usage, session or step line",
		"Session ids, model names, timestamps and each source's own name for how a run was started are exported unchanged",
	} {
		if !strings.Contains(help, want) {
			t.Errorf("help does not say %q:\n%s", want, command.Long)
		}
	}
}
