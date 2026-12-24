# Local session-to-commit and delivery evidence

`assaio-agent evidence` is the first small Evidence Graph interface. It compares local-store
sessions with commits reachable from `HEAD` in one local repository. With `--github`, it also
considers listed pull request commits made in this clone:

```console
$ assaio-agent evidence --repo . --since 30d
$ assaio-agent evidence --repo ../service --format json
```

Without `--github` it makes no network requests. It accepts no `--db` override, rejects stores with
team member rows, and writes nothing. Repeating it offline reads the same inputs and yields the
same attribution answer. It persists neither commit observations nor derived edges.

## What one result means

Each project-scoped session has one status. The text counts them under `sessions:`.

- `matched` — the evidence supports one or more candidates without choosing one from a
  many-to-many relationship.
- `ambiguous` — at least two candidates have equivalent evidence, so all remain.
- `unmatched` — no candidate is supported, the following window remains open, the session lacks a
  usable time window or the only commits in reach were written under another identity.

Both coverage figures use the project-session population. Candidate coverage is
`(matched + ambiguous) / population` and resolved coverage is `matched / population`. With an
empty population both show `—` in text and null in JSON (`candidateCoverage`, `resolvedCoverage`).
The coverage line and `summary.layer` give the layer as `output`. A candidate says a commit exists
near a session. It says nothing about whether the work held.

The summary reports sessions from other stored projects, sessions with unavailable projects, and
sessions under this repository's name whose repository never resolved (`identityUnresolvedSessions`)
separately, excluding all three from that denominator.

`summary.startClasses` and the `session starts:` line split the population by how sessions started.
`terminal` means a terminal and `scripted` a script or SDK caller. An `unrecognized` start may be
an editor, a desktop app or a script. `mixed` means more than one start and `startless` means no
start this build could read. The five counts sum to the population. Coverage includes all five,
including scripted sessions. The class decides no match and appears on no individual result.

On forge-merged history, coverage measures what commit timing can link, not what shipped: a session
whose work reached `main` in a squash can stay ambiguous or unmatched.

The algorithm id names the rule set, `session-commit/v4` for commits alone and
`session-commit/v5` with `--github`. `configuredIdentity.basis` says whether an identity was
compared. Compare coverage only with a document that has the same id and comes from this same
clone and identity setting.

Each result includes method, confidence, provenance, ambiguity, reason, candidates and alternatives.
Each candidate includes its commit hash and time, the time used to judge its relation (`evidenceAt`),
and the git observation's source, time source, provenance, privacy class and content-free
file-category counts. The hash is git's stable identifier for inspecting the commit locally.
Candidates and alternatives carry `identity` (`configured`, `other` or `unknown`) only when an
identity was applied.

## Methods and confidence

The engine uses only evidence in the current contracts:

| Method | Result | Confidence | Rule |
|---|---|---|---|
| `manual-confirmation` | matched | high | A confirmed commit wins even when identity or another rule excludes it. Other plausible candidates remain alternatives. The public command has no correction UI or ledger yet. |
| `project-time-overlap` | matched | medium | Of the same-repository commits left after the identity comparison, every commit with an author or committer time inside the session stays linked, except a forge merge commit or landing. Only author time counts for a commit the forge rebased. Several commits can form a valid many-to-many answer without ambiguity. |
| `project-time-following` | matched | low | With no overlap, exactly one same-repository commit left after the identity comparison follows the session, measured from the earliest of its times within 48 hours after the session. |
| `project-time-forge-landing` | matched | low | Exactly one candidate remains after the identity comparison and the forge landed it during the session or up to 48 hours later. Its merge time is an upper bound on when the work happened. |
| `project-time-following` | ambiguous | insufficient | With no overlap, several following or landed commits left after the identity comparison fit the same bound. No available signal separates them. |
| `none` | unmatched | insufficient | No candidate or no usable evidence. `later-forge-landing` means a commit the forge landed after the 48-hour bound may hold the session's work. `other-identity-commits-only` means the only commits in reach were written under another identity. |

Git records when a commit was written and when it reached its branch. A squash merge stamps both
times with the merge. A rebase merge keeps the written time. A forge merge commit is stamped at
the merge and carries no lines. The time rules introduced in `session-commit/v2` still apply.
They judge a forge's rebase at the written time, treat a squash only as a low-confidence landing,
exclude a forge's merge commit and judge every other commit at both times. An amend can thus link
a commit to both the session that wrote it and the one that amended it. A local merge stays a
candidate because it can carry a conflict resolution. Only GitHub.com's own committer identity,
`noreply@github.com`, is recognised. Git applies that filter itself, so forge detection reads no
committer address. The separate identity comparison below reads the clone's `user.email`. GitLab,
Bitbucket, Gitea and GitHub Enterprise Server commit as the person who merged, so their merges are
judged as local ones. A committer address set to `noreply@github.com` by hand is misread as the
forge's. A personal `…@users.noreply.github.com` address is not. Each document's `forge` block
names its detection scope and counts landed and rebased commits, excluded merge commits, and
sessions left unmatched before a landing after their following window
([ADR 0021](adr/0021-commits-a-forge-writes.md)).

The 48-hour following boundary is inclusive; a commit one second later is excluded. The local git collector sees only commits reachable from `HEAD` and, with `--github`, listed commits made in this clone. Input order does not affect results: sessions and
commits are sorted by stable identifiers and times before matching.

## The clone's configured git identity

When `git config user.email` gives an address, `evidence` asks git which commits being matched
have that author address. It compares the author, leaving the committer out of the comparison.
It reads neither `author.email` nor `GIT_AUTHOR_EMAIL`. Git ignores case and applies the
repository's mailmap by default. assaio holds the address in memory and passes it to local git as
an argument visible in the machine's process list while git runs. It never stores, prints, syncs
or sends the address.

- `configured` — the author address matches the clone's.
- `other` — the address differs and no recognised forge landed the commit. The time rules keep it
  as an alternative and exclude it from the candidates.
- `unknown` — the address differs on a squash, web edit or revert the forge landed. The forge
  chose the address, so the commit stays in contention.

Identity removes candidates without ranking those left or raising confidence. Two people using one
address stay ambiguous. Your own local commit under another address counts as `other` unless the
mailmap maps it. A squash outside GitHub.com is judged as a local commit and can also be `other`.
Setting commits aside can lower coverage when the matcher abstains.

In `configuredIdentity`, `basis` is `git-config-user-email`, `not-configured` or `disabled`.
`--no-identity` sets `disabled` and judges every commit alike. `applied` is null without a
comparison. Otherwise `unknownForgeLandedCommits` counts uncertain landings, excluding forge merge
commits. Commit totals by address would give a count per person in a two-person repository and
are omitted.

The other count, `sessionsWithOtherIdentityCommitsOnly`, includes only sessions with reason
`other-identity-commits-only`. `no-candidate-window-still-open`, `later-forge-landing` and, with
`--github`, `listed-commit-not-readable-here` take precedence.

Compare coverage only for the same algorithm id, clone and identity setting. Changing `user.email`
keeps the same basis label ([ADR 0026](adr/0026-configured-git-identity.md)).

## With `--github`

```console
$ assaio-agent evidence --repo . --github
```

The flag reads the repository's pull requests through your own `gh` (what it asks is in
[PRIVACY.md](../PRIVACY.md)) and builds the document with `session-commit/v5`
([ADR 0022](adr/0022-pull-requests-through-gh.md)). A commit a pull request lists becomes a
candidate only when a `HEAD` reflog of this clone records a commit, amend, rebase pick,
cherry-pick, revert, applied patch or merge git made here. This includes a commit replayed by
`git pull --rebase`, one written when a rebase continues after a conflict, a merge a rebase
recreates and a merge commit a pull makes. Checking out a pull request for review, fetching a
commit in a pull or moving `HEAD` to it by fast-forward does not count. A fetched teammate branch may be local, but its commits are not
candidates without such a reflog entry. A worktree that has since been removed takes its reflog
with it: commits made only there count as not made here, and sessions that ran in it usually have
no resolved repository either. Two of your own sessions running at once in sibling worktrees are
as indistinguishable as two people's sessions.

R1 adds candidates. Compare `session-commit/v5` coverage only with v5 from this same clone and identity setting, never v4.
Before identity checks, the same sessions in the maintainer's repository had 27% resolved coverage offline (v2) and 91% with
`--github` (v3) because their branch commits became candidates. Neither figure was remeasured. Each candidate and
alternative names the pull requests that list it (`listed`) or whose merge wrote it (`merged-as`,
including every commit a rebase merge replayed). A result names one pull request (`change`) only
when the pull-request sets of all its candidates share exactly one. A commit listed by two stacked
pull requests does not name either one. Status, confidence and both coverage figures still follow
the candidate commits: a pull request link adds no evidence about which commit holds a session's
work.

The `changes` block says when the pull requests were read and how far back. It counts candidates
added from listed commits, commit lists cut at 100 (the newest are cut), listed commits in no
reflog, not local, unreadable or made before the window, and sessions in one pull request or across
several. An unmatched session gets `listed-commit-not-readable-here` when a pull request updated
after it started lists a commit this clone cannot read. The block lists by number only pull
requests named by a candidate or alternative, with each one's state and whether a candidate or
alternative names it. It counts all PRs read, those named by a candidate or alternative, and those
without such a name; an unnamed PR is not evidence of no AI work. The state is what the forge
reported when read: the pull request's state, never a session's.

### Two independent bounded reads

The base repository walk reads 50 PRs per page, at most 20 pages, plus a top re-read of at most
20 pages. It includes at most the last 100 reviews, last 100 selected review-dismissal events
per PR and last 100 contexts in the latest head's check rollup. A separate fixed historical walk reads 5 PRs per page, at most 20 pages,
plus its own top re-read of at most 20 pages. It covers the first 100 currently listed commits,
last 10 check suites per commit and last 5 check runs per suite with check type ALL. Each API
call is limited to 60 seconds and 8 MiB; a source error fails the document, rather than producing
a partial resource-limit result.

Both walks follow PR `updatedAt` under `--since` and share one invocation `ObservedAt`.
Each independently reports its PR read count and read-back window. The repository's source total counts all its PRs, not just the window
or the PRs read. Historical coverage is independent: a PR in the base read can be outside the
history read. Historical data joins only by PR node id and number, matching commit totals and identical
returned first-100 commit SHA sets with no duplicate SHAs in either prefix. Both returned lists
may be truncated; matching prefixes do not imply complete PR commit history. A mismatched prefix
or total withholds the join; it does not become empty history.

Only PRs named by a candidate or alternative receive details. Connection totals and listed counts
accompany reviews, current-head contexts, historical commits, suites and runs at their respective
layers. `listed < total` means incomplete. Null connections, counts or nodes mean unavailable;
an explicit empty connection with total zero is known empty. Current-head contexts and historical
suites/runs stay separate and are never added into one check count. History covers currently
listed commits, not force-pushed-away commits or a whole PR pipeline lifetime.

Source timestamps remain distinguishable from an observation's occurrence time. A fallback can
place an event when a source timestamp is absent; it cannot supply an actual review submission
time or prove a historical run sequence. Read time is a snapshot time, not a review or CI event
time. [ADR 0023](adr/0023-github-review-and-head-check-observations.md) and
[ADR 0024](adr/0024-bounded-github-history.md) record these rules.

### Raw review dismissals

The base read selects `timelineItems(last: 100, itemTypes: [REVIEW_DISMISSED_EVENT])` with only
`__typename`, `id`, `createdAt`, `previousReviewState` and nullable
`review { id submittedAt commit { oid } }`. It emits `scm.review.dismissed` as a raw source-local
PR outcome observation, with the same invocation `observedAt`. Actual event `createdAt` supplies
`dismissedAt` and occurrence time; it is required and has no fallback. A null review leaves review
id, reviewed commit hash and submission time absent.

Coverage keeps `totalCount` (all timeline events), `filteredCount` (selected dismissals),
`pageCount` (source-reported returned slice), `listed` (actual retained nodes) and
`hasPreviousPage` (source-stated selected truncation) separate. Missing coverage stays
null/unavailable; independently validated raw events can still appear. Usable selected-empty
coverage establishes no selected dismissal at read time, even when other timeline events exist.
A truncated last-100 slice does not establish complete dismissal history.

These events neither restore current review states nor define rounds, change matching or feed a
new rate or count-derived metric. Current review snapshot calculations remain unchanged.
No author, actor, reviewer, dismissal message, title, body, content or person field is read.
The observations remain local and ephemeral, outside the store, sync, dashboards, share and
plugins. See [ADR 0025](adr/0025-bounded-review-dismissals.md) and
[the dated source study](github-source-feasibility.md) for real captures and remaining corpus gaps.

### Reviewed revisions and snapshot shares

Review states are a current snapshot, not a state-transition history. A distinct
`changes_requested` reviewed-revision count counts commit hashes only when the review connection
is complete and usable: its observation count agrees, ids are present and unique, actual
submitted times and reviewed hashes are present, and there are no dismissed, pending or unusable
states. Missing submission time cannot be repaired with `updatedAt` or ingest time. Exact
requested-changes rounds are always withheld; different reviewed hashes do not define rounds.

The request-change snapshot share has the entire named merged PR population as its denominator,
including PRs named only by alternatives. Its numerator is PRs in that population with an observed
`changes_requested` review. It is shown only when every PR has a nonempty usable submitted-review
population. Ineligible PRs do not shrink the denominator. No named merged PRs, unavailable or
incomplete reviews, count mismatches, missing or duplicate ids, dismissed/pending/unusable states,
missing actual submission times or hashes, and no submitted reviews are explicit gap reasons.
Reviews submitted after merge still belong to the current snapshot, so this share is not a
pre-merge review rate or a session outcome.

The text line gives the PR `outcome` layer and the scope `named-merged-pull-requests-in-read`.
Confidence in the count is `high` when known and `insufficient` when withheld, with no confidence
claim about the share or a cause. assaio shows a percentage from 5 named merged pull requests up.
It chose this floor because below it one pull request moves the share by at least 25 percentage
points.

Below 5, text shows counts such as `1 of 2` and JSON keeps `numerator` and `denominator`, sets
`value` to null and gives `reason` as `too-few-observations-for-a-share`. Candidate and resolved
coverage have no such floor and always show the fraction beside the percentage.

### CI and merge limits

Raw suite/run observations show what the bounded source returned, with coverage at each layer.
A comparable PR pipeline CI ratio is always withheld: current listed-commit history does not
establish comparable workflow lifetimes, repair cycles or whole-history rates.

For a merged PR, more than one merge-commit parent proves a merge. One parent cannot distinguish
squash from rebase. An unmerged PR, absent merge hash, unavailable parent count or unusable parent
count withholds the method with a reason. No hypothetical `mergeMethod` source field is assumed.
Trustworthy content-free PR revert relations still need an authoritative source and conformance
corpus. Existing local git revert indications do not establish PR reversion. None of these
observations establishes what an AI session caused.

The document is a snapshot. Pull-request states move, force-pushes change commit lists, and git
expires reflog entries that no ref reaches after 30 days by default, so an older session's
candidates can disappear on a later run. The command fails, rather than printing a document, when `gh` fails, when the forge reports an
error, when a partial clone would need git 2.44 or later to read without fetching, or when none of
the pull requests read touches this clone's history (`gh repo set-default` names the right
repository). A fork's own pull requests
are read; ones opened against its parent are not. GitHub Enterprise Server is reached through
`gh`'s host for the repository and is untested.

## Privacy and limits

The command reads each stored session's id, tool, project name, the repository its rows resolved
to, and first and last timestamps. Unless given `--no-identity`, it also reads the clone's
`user.email` from git config into memory for the identity comparison. The address never appears in
observations, edges or output. Git observations contain only commit hashes, timestamps, parent and
line counts, revert indication, and counts across six file categories. The collector briefly reads
paths and commit subjects to derive categories and revert indications. Prompts, model responses,
code, diffs, commit messages and branch names never appear in observations, edges or output.

A session is a candidate only when its rows resolved to the repository `--repo` names
([ADR 0019](adr/0019-repository-identity.md)). Another checkout with the same name is another
project. A session stored before assaio recorded repositories or read after its directory was gone
may have no resolved repository. Such sessions count in `identityUnresolvedSessions` and are never
matched. When no stored usage resolved to that repository, the document's `project` is empty
(the text shows `—`). It never takes another repository's name.

Commit observations still carry no author. The comparison travels beside them as a set of hashes.
With a configured identity, the time rules set aside commits under another address except for
uncertain forge landings. Without an identity, or when two people share one address, overlapping
users stay ambiguous. The conformance corpus requires both cases. Output has no address, member,
person, score or rank field and is not intended for performance evaluation.

A `matched` label is an attribution observation. It does not prove an AI session caused a commit or
show AI impact. Pull request, review, latest-head-check and bounded historical suite/run
observations are read only with `--github`. They stay local and ephemeral, outside sync, the
store, dashboards and plugins. Attributable survival and causal outcome correlation are not part
of this command.
