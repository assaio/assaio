package cli

import (
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"
)

// TestNoCommandPrintsThroughCobra: SetOut redirects cobra's Print methods, so a test that captures
// output cannot see that the binary sends them to stderr. Only the source can.
func TestNoCommandPrintsThroughCobra(t *testing.T) {
	fset := token.NewFileSet()
	scanned := 0
	err := filepath.WalkDir(".", func(path string, _ fs.DirEntry, err error) error {
		if err != nil || filepath.Ext(path) != ".go" || strings.HasSuffix(path, "_test.go") {
			return err
		}
		file, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			return err
		}
		scanned++
		ast.Inspect(file, func(n ast.Node) bool {
			if call, ok := n.(*ast.CallExpr); ok && printsOutsideFmt(call) {
				t.Errorf("%s: use out*/note* from streams.go; a cobra Print method writes to stderr", fset.Position(call.Pos()))
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if scanned == 0 {
		t.Fatal("no source file was scanned")
	}
}

func printsOutsideFmt(call *ast.CallExpr) bool {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	switch sel.Sel.Name {
	case "Print", "Printf", "Println":
	default:
		return false
	}
	receiver, ok := sel.X.(*ast.Ident)
	return !ok || receiver.Name != "fmt"
}

// TestCommandsSplitResultFromNotes runs each command with separate streams. A wanted text must be
// on its own stream and absent from the other; "" wants that stream empty.
func TestCommandsSplitResultFromNotes(t *testing.T) {
	const backfillHint = "Run 'assaio-agent backfill'"
	oneSession := func(t *testing.T) { driftHome(t) }
	for _, tc := range []struct {
		name     string
		args     []string
		setup    func(*testing.T)
		out, err string
		json     bool
	}{
		{name: "version", args: []string{"version"}, out: "\n"},
		{name: "statusline", args: []string{"statusline"}, setup: seedAnalyzeStore, out: "\n"},
		{name: "explain", args: []string{"explain", "adoption"}, out: "\n"},
		{name: "signals list", args: []string{"signals", "list"}, out: "signals describe <id>"},
		{name: "report json, empty store", args: []string{"report", "--format", "json"}, out: "[", json: true},
		{name: "effectiveness json, empty store", args: []string{"effectiveness", "--format", "json"}, out: "[", json: true},
		{name: "analyze json, empty store", args: []string{"analyze", "--format", "json"}, out: "[", json: true},
		{name: "report table, empty store", args: []string{"report", "--format", "table"}, err: backfillHint},
		{name: "analyze text, empty store", args: []string{"analyze"}, err: "No usage yet"},
		{name: "digest, empty store", args: []string{"digest", "--dry-run"}, err: "No usage yet"},
		{name: "status, empty store", args: []string{"status"}, out: "0 record(s)", err: "No usage yet"},
		{name: "plugins list, none", args: []string{"plugins", "list"}, err: "no plugins configured"},
		{
			name: "config, invalid", args: []string{"config"},
			setup: func(t *testing.T) { t.Setenv("ASSAIO_FORMAT", "bogus") },
			out:   "config file:", err: "warning:",
		},
		{
			name: "clear", args: []string{"clear", "--all", "--yes"}, setup: seedAnalyzeStore,
			out: "deleted 2 record(s)", err: "clearing ",
		},
		{name: "backfill", args: []string{"backfill"}, setup: oneSession, out: "inserted="},
		{
			name: "share text imports first", args: []string{"share", "--format", "text", "--since", "9999d"}, setup: oneSession,
			out: "ASSAY ·", err: "inserted=",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("HOME", home)
			t.Setenv("USERPROFILE", home)
			t.Setenv("XDG_DATA_HOME", t.TempDir())
			t.Setenv("XDG_CONFIG_HOME", t.TempDir())
			if tc.setup != nil {
				tc.setup(t)
			}
			stdout, stderr, err := runRoot(t, tc.args...)
			if err != nil {
				t.Fatal(err)
			}
			assertStream(t, "stdout", stdout, tc.out, tc.err)
			assertStream(t, "stderr", stderr, tc.err, tc.out)
			if tc.json && !json.Valid([]byte(stdout)) {
				t.Errorf("stdout is not one JSON document:\n%s", stdout)
			}
		})
	}
}

func assertStream(t *testing.T, name, got, want, other string) {
	t.Helper()
	switch {
	case want == "" && got != "":
		t.Errorf("%s = %q, want it empty", name, got)
	case !strings.Contains(got, want):
		t.Errorf("%s = %q, want it to hold %q", name, got, want)
	case want != "" && other != "" && strings.Contains(got, other):
		t.Errorf("%s = %q, must not hold %q", name, got, other)
	}
}
