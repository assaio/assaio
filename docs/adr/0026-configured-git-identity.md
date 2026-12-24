# 26. Session-to-commit attribution compares authors with the clone's configured git identity

## Status
Accepted (2026-12-24)

## Context
A commit observation carries no author. Time alone could not distinguish a teammate's commit
from one the user wrote. Both were candidates. A teammate's commit written during a session
counted as a medium-confidence overlap.

[ADR 0022](0022-pull-requests-through-gh.md) rejected the configured git identity as the test for
admitting a commit listed by a pull request. The first use of identity in attribution needed its
own record. It would also miss a commit the user made under another address. This is that record.

[ADR 0020](0020-correlation-privacy.md) forbids correlation output that names or ranks a person.
Even a pair of totals can identify people's work in a repository two people share. The comparison
needs to tell the matching rules which commits to set aside without adding an author to the
observation or reporting how many commits each person wrote.

## Decision

**Read only the effective `git config user.email` in the repository.** `user.email` is the key
that states this clone's identity. assaio reads neither `author.email` nor `GIT_AUTHOR_EMAIL`.
The latter is an override for one invocation. A missing key, an empty value or a value containing
`<`, `>` or a newline counts as no configured identity.

**Keep the comparison beside the commit observations.** The observation contract in ADR 0007
keeps no identity field. assaio gives git exactly the hashes being matched and asks which have
the configured author address. It uses `git log --no-walk=unsorted --stdin` with a fixed-string,
case-insensitive `--author` filter. Angle brackets around the address prevent a longer address
containing it from matching. Git prints only hashes. assaio reads no other person's address.

**Compare the author.** A rebase stamps the person doing the rebase as committer on everyone's
commits. The author survives the replay. With `log.mailmap` on, as it is by default, git applies
the repository's mailmap to the author before matching. An address mapped onto the configured
one counts as a match.

**Keep the address in memory for the command.** One package in assaio reads it and passes it to
local git as a command-line argument. Other processes on the machine can see it in the process
list while git runs. assaio never stores, prints or logs the address, includes it in an error,
syncs it or sends it anywhere. With `--github` the forge receives no address. ADR 0020 stays in
force unchanged. The results remain `local-only` and name no person.

**Apply identity after the test for a listed commit.** ADR 0022's reflog test still decides
whether this clone made a commit listed by a pull request. A listed commit that passes that test
then goes through the same comparison as any other commit.

**Set aside a commit under another address unless the forge landed it.** With a configured
identity, a matching author address gives the commit the value `configured`. A local commit
under another address is `other`. So is a commit a forge rebase merge replayed under another
address, since that replay keeps the author. An `other` commit remains visible as an alternative
and cannot become a candidate through the time rules.

**Leave an uncertain forge landing in contention.** For a squash, web edit or revert made with
the forge's button, the forge takes an address from an account. A match still counts as
`configured`. A mismatch is `unknown` and the commit competes as before.

**Identity can remove candidates only.** It never ranks the remaining candidates or raises
confidence. Two people committing under one address stay ambiguous. A manual confirmation still
wins, even for a commit the comparison set aside.

**Explain an abstention when identity alone accounts for it.** An unmatched session with only
`other` commits in reach gets `other-identity-commits-only`. Three reasons take precedence
because each explains more about the missing evidence. They are `no-candidate-window-still-open`,
`later-forge-landing` and, with `--github`, `listed-commit-not-readable-here`.

**Report the basis and the limits of the comparison.** The document's `configuredIdentity`
block has a `basis` of `git-config-user-email`, `not-configured` or `disabled`. With no configured
identity there is no comparison. `--no-identity` skips the comparison and restores the result
without identity. Its basis is `disabled`.

`applied` is null when no comparison ran. Otherwise it holds exactly two counts.
`unknownForgeLandedCommits` counts landings the comparison could not place.
`sessionsWithOtherIdentityCommitsOnly` counts sessions unmatched for that reason. Candidates and
alternatives carry `identity` with the value `configured`, `other` or `unknown` only when the
comparison ran. None of these fields carries an address. The field names avoid person words so
they pass ADR 0020's structural test.

**Omit commit totals for the configured and other addresses.** In a repository two people share,
those two totals would give a commit count per person. ADR 0020 forbids that output.

**Use one algorithm id per mode.** `session-commit/v4` replaces v2 for commits alone.
`session-commit/v5` replaces v3 with `--github`. The basis says how the comparison was made.
Changing `user.email` can change the result while leaving the basis label unchanged. Compare
coverage only between documents with the same algorithm id from the same clone and identity
setting.

Rejected alternatives:
- **An author or identity field on the commit observation.** It puts a person-linked fact in a
  contract that freezes at v1.0 and could later be stored or synced (`B103`).
- **Reading every author address into assaio.** Comparing there would require reading other
  people's addresses.
- **Comparing the committer.** A rebase would make every replayed commit look like the work of
  the person who rebased it.
- **Demoting an unknown landing when a configured candidate exists.** A user whose forge account
  supplies a noreply address could lose their own squash to a direct commit. Identity would be
  choosing between candidates. `squash-under-a-forge-chosen-address` and a stand-in engine test
  this distinction.
- **Exempting commits the reflog records as made here.** This clone can rebase, cherry-pick or
  apply a teammate's commit without changing its author.
  `teammate-commit-replayed-into-own-change` covers that case.

## Consequences
- A commit the user made locally under another address is `other` unless the mailmap maps it to
  the configured address. A clone with no configured identity reports that the comparison did
  not run.
- Only GitHub.com's own committer is recognised as a forge
  ([ADR 0021](0021-commits-a-forge-writes.md)). A squash from another forge is judged as a local
  commit. Under another address it is `other`, even if the forge chose the address.
- Setting commits aside can lower coverage. The matcher abstains where the remaining evidence
  supports no candidate.
- Six scenarios bring the [ADR 0010](0010-attribution-conformance-corpus.md) corpus to thirty-two.
  They are `teammate-commit-in-window`, `teammate-commits-only`, `teammate-rebase-merge`,
  `shared-identity`, `squash-under-a-forge-chosen-address` and
  `teammate-commit-replayed-into-own-change`. Stand-in engines that ignore identity, treat every
  other address as a teammate or let identity rank candidates must each fail a scenario.
  `overlapping-users` and `two-authors-one-change` keep their expected ambiguity and now state
  that the clone has no configured identity.
