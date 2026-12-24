package vcs

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
)

// Authorship says which commits were written under the identity this clone is configured with.
// It is a set beside the observations, never a field on one: who wrote a commit is a fact about a
// person, and a commit observation carries none.
type Authorship struct {
	// Configured is false when the clone has no user.email; Own then says nothing about any
	// commit, which is different from "no commit is this identity's".
	Configured bool
	// Own holds the hashes whose author address is the configured one.
	Own map[string]bool
}

// ConfiguredAuthor asks git which of hashes carry the author address git resolves for user.email
// in root. Git does the matching and prints hashes alone: the address is read here only to be
// handed back to git as a fixed-string filter, and is never returned, stored or put in an error.
// Git applies the repository's mailmap to the author before matching when log.mailmap is on, its
// default, so an address mapped onto the configured one counts as it.
func ConfiguredAuthor(ctx context.Context, root string, hashes []string) (Authorship, error) {
	address, ok, err := configuredAddress(ctx, root)
	if err != nil || !ok {
		return Authorship{}, err
	}
	own := map[string]bool{}
	if len(hashes) == 0 {
		return Authorship{Configured: true, Own: own}, nil
	}
	cmd := gitCommand(ctx, root, "log", "--no-walk=unsorted", "--stdin",
		"--fixed-strings", "--regexp-ignore-case", "--author="+address, "--format=%H")
	cmd.Stdin = revisions(hashes)
	var out bytes.Buffer
	cmd.Stdout = &out
	// Neither the error nor git's stderr is passed on with the arguments: one of them is the address.
	if err := cmd.Run(); err != nil {
		return Authorship{}, fmt.Errorf("git could not list commits by author: %w", err)
	}
	for _, hash := range strings.Fields(out.String()) {
		own[hash] = true
	}
	return Authorship{Configured: true, Own: own}, nil
}

// configuredAddress returns the author address in angle brackets, the form a commit header
// carries it in, so a filter on it cannot match a longer address that merely contains it.
func configuredAddress(ctx context.Context, root string) (string, bool, error) {
	cmd := gitCommand(ctx, root, "config", "--get", "user.email")
	out, err := cmd.Output()
	var exit *exec.ExitError
	if errors.As(err, &exit) && exit.ExitCode() == 1 {
		return "", false, nil // git's own answer for a key that is not set
	}
	if err != nil {
		return "", false, fmt.Errorf("git could not read user.email: %w", err)
	}
	address := strings.TrimSpace(string(out))
	if address == "" || strings.ContainsAny(address, "<>\n") {
		return "", false, nil
	}
	return "<" + address + ">", true, nil
}
