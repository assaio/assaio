package vcs

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// identityRepo is a scratch repository whose commits are made under stated addresses.
type identityRepo struct {
	t   *testing.T
	dir string
}

func newIdentityRepo(t *testing.T, configured string) *identityRepo {
	t.Helper()
	r := &identityRepo{t: t, dir: t.TempDir()}
	r.git(nil, "init", "--initial-branch=main")
	r.git(nil, "config", "user.name", "Clone Owner")
	if configured != "" {
		r.git(nil, "config", "user.email", configured)
	}
	return r
}

func (r *identityRepo) git(env []string, args ...string) string {
	r.t.Helper()
	cmd := exec.CommandContext(context.Background(), "git", append([]string{"-C", r.dir}, args...)...) //nolint:gosec // a temp directory and test-controlled arguments
	cmd.Env = append(append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null"), env...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		r.t.Fatalf("git %s: %v: %s", strings.Join(args, " "), err, out)
	}
	return strings.TrimSpace(string(out))
}

// commitAs writes one commit authored under address and returns its hash.
func (r *identityRepo) commitAs(name, address string) string {
	r.t.Helper()
	if err := os.WriteFile(filepath.Join(r.dir, name), []byte(name+"\n"), 0o600); err != nil {
		r.t.Fatal(err)
	}
	r.git(nil, "add", name)
	r.git([]string{
		"GIT_AUTHOR_NAME=Someone", "GIT_AUTHOR_EMAIL=" + address,
		"GIT_COMMITTER_NAME=Someone", "GIT_COMMITTER_EMAIL=" + address,
	}, "commit", "-m", name)
	return r.git(nil, "rev-parse", "HEAD")
}

func TestConfiguredAuthor(t *testing.T) {
	t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")
	t.Setenv("GIT_CONFIG_SYSTEM", "/dev/null")

	t.Run("own, other and a longer address containing the configured one", func(t *testing.T) {
		r := newIdentityRepo(t, "owner@example.test")
		own := r.commitAs("own.go", "owner@example.test")
		cased := r.commitAs("cased.go", "Owner@Example.test")
		other := r.commitAs("other.go", "teammate@example.test")
		longer := r.commitAs("longer.go", "co-owner@example.test")
		got, err := ConfiguredAuthor(context.Background(), r.dir, []string{own, cased, other, longer})
		if err != nil {
			t.Fatal(err)
		}
		if !got.Configured {
			t.Fatal("Configured = false for a clone with user.email set")
		}
		for hash, want := range map[string]bool{own: true, cased: true, other: false, longer: false} {
			if got.Own[hash] != want {
				t.Errorf("Own[%s] = %v, want %v", hash[:7], got.Own[hash], want)
			}
		}
	})

	t.Run("no configured identity says nothing", func(t *testing.T) {
		r := newIdentityRepo(t, "")
		hash := r.commitAs("a.go", "owner@example.test")
		got, err := ConfiguredAuthor(context.Background(), r.dir, []string{hash})
		if err != nil {
			t.Fatal(err)
		}
		if got.Configured || len(got.Own) != 0 {
			t.Fatalf("got %+v, want an unconfigured, empty answer", got)
		}
	})

	t.Run("a commit HEAD does not reach is answered, and only the hashes asked about", func(t *testing.T) {
		r := newIdentityRepo(t, "owner@example.test")
		onHead := r.commitAs("base.go", "owner@example.test")
		r.git(nil, "checkout", "-q", "-b", "side")
		side := r.commitAs("side.go", "owner@example.test")
		r.git(nil, "checkout", "-q", "main")
		got, err := ConfiguredAuthor(context.Background(), r.dir, []string{side})
		if err != nil {
			t.Fatal(err)
		}
		if !got.Own[side] || got.Own[onHead] {
			t.Fatalf("Own = %v, want the one hash asked about", got.Own)
		}
		none, err := ConfiguredAuthor(context.Background(), r.dir, nil)
		if err != nil {
			t.Fatal(err)
		}
		if !none.Configured || len(none.Own) != 0 {
			t.Fatalf("no hashes asked: got %+v, want a configured, empty answer", none)
		}
	})

	t.Run("an address the mailmap maps onto the configured one counts", func(t *testing.T) {
		r := newIdentityRepo(t, "owner@example.test")
		mapped := r.commitAs("old.go", "old-address@example.test")
		if err := os.WriteFile(filepath.Join(r.dir, ".mailmap"),
			[]byte("Clone Owner <owner@example.test> <old-address@example.test>\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		got, err := ConfiguredAuthor(context.Background(), r.dir, []string{mapped})
		if err != nil {
			t.Fatal(err)
		}
		if !got.Own[mapped] {
			t.Fatal("git's mailmap was not applied before matching the author")
		}
	})

	t.Run("the error never carries the address", func(t *testing.T) {
		r := newIdentityRepo(t, "owner@example.test")
		r.commitAs("a.go", "owner@example.test")
		_, err := ConfiguredAuthor(context.Background(), r.dir, []string{"not-a-revision"})
		if err == nil {
			t.Fatal("an unknown revision was accepted")
		}
		if strings.Contains(err.Error(), "owner@example.test") {
			t.Fatalf("error leaks the address: %v", err)
		}
	})
}
