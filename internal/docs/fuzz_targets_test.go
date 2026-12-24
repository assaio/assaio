package docs_test

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

var (
	// fuzzDecl matches a native fuzz target's declaration at the start of a line.
	fuzzDecl = regexp.MustCompile(`(?m)^func (Fuzz[A-Za-z0-9_]*)\(`)
	// fuzzRecipe matches one line of the Makefile's fuzz recipe: the package and the anchored target.
	fuzzRecipe = regexp.MustCompile(`(?m)^\s+go test \./(\S+)/ -fuzz '\^([A-Za-z0-9_]+)\$\$'`)
	// fuzzPath matches one entry of fuzz.yml's pull_request paths filter.
	fuzzPath = regexp.MustCompile(`(?m)^\s+- '([^']+)'`)
)

// TestMakeFuzzRunsEveryDeclaredTarget holds `make fuzz`, the documented local gate, to the set of
// fuzz targets the packages declare. The nightly workflow derives its matrix from the packages
// and fails when the recipe disagrees, so a target missing here leaves that workflow red while
// every pull-request check stays green.
func TestMakeFuzzRunsEveryDeclaredTarget(t *testing.T) {
	declared := declaredFuzzTargets(t)
	if len(declared) == 0 {
		t.Fatal("no fuzz target found: this check would pass on a tree it cannot read")
	}
	recipe := recipeFuzzTargets(t)
	for target := range declared {
		if !recipe[target] {
			t.Errorf("%s is declared but `make fuzz` never runs it: add it to the Makefile recipe", target)
		}
	}
	for target := range recipe {
		if !declared[target] {
			t.Errorf("`make fuzz` runs %s, which no package declares", target)
		}
	}
}

// TestFuzzWorkflowRunsForEveryFuzzedPackage keeps the workflow's pull-request filter as wide as
// the packages that hold a target: a change to a fuzzed package outside the filter is merged
// without its fuzzer ever running on it.
func TestFuzzWorkflowRunsForEveryFuzzedPackage(t *testing.T) {
	body, err := os.ReadFile(filepath.Join(repoRoot, ".github", "workflows", "fuzz.yml"))
	if err != nil {
		t.Fatalf("read fuzz.yml: %v", err)
	}
	var prefixes []string
	for _, m := range fuzzPath.FindAllStringSubmatch(string(body), -1) {
		if prefix, ok := strings.CutSuffix(m[1], "/**"); ok {
			prefixes = append(prefixes, prefix+"/")
		}
	}
	if len(prefixes) == 0 {
		t.Fatal("no path filter read from fuzz.yml: this check would pass on a file it cannot parse")
	}
	packages := map[string]bool{}
	for target := range declaredFuzzTargets(t) {
		pkg, _, _ := strings.Cut(target, " ")
		packages[pkg] = true
	}
	for pkg := range packages {
		covered := false
		for _, prefix := range prefixes {
			covered = covered || strings.HasPrefix(pkg+"/", prefix)
		}
		if !covered {
			t.Errorf("%s holds a fuzz target and no pull_request path in fuzz.yml covers it", pkg)
		}
	}
}

// declaredFuzzTargets returns "<package dir> <target>" for every fuzz target in the module.
func declaredFuzzTargets(t *testing.T) map[string]bool {
	t.Helper()
	out := map[string]bool{}
	err := filepath.WalkDir(repoRoot, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if name := d.Name(); name == "node_modules" || name == "testdata" || (strings.HasPrefix(name, ".") && path != repoRoot) {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, "_test.go") {
			return nil
		}
		body, err := os.ReadFile(path) //nolint:gosec // a path this test walked to inside the repo tree
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(repoRoot, filepath.Dir(path))
		if err != nil {
			return err
		}
		for _, m := range fuzzDecl.FindAllStringSubmatch(string(body), -1) {
			out[filepath.ToSlash(rel)+" "+m[1]] = true
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk the module: %v", err)
	}
	return out
}

func recipeFuzzTargets(t *testing.T) map[string]bool {
	t.Helper()
	body, err := os.ReadFile(filepath.Join(repoRoot, "Makefile"))
	if err != nil {
		t.Fatalf("read Makefile: %v", err)
	}
	out := map[string]bool{}
	for _, m := range fuzzRecipe.FindAllStringSubmatch(string(body), -1) {
		out[m[1]+" "+m[2]] = true
	}
	return out
}
