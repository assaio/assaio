# Documentation map

Where everything lives, in one place.

## Using assaio

- [`README.md`](../README.md) — fit, install, one first-run path, supported tools and
  accuracy boundaries.
- [`FEATURES.md`](../FEATURES.md) — the maintained inventory of what exists today,
  with the release each capability arrived in.
- [`index.md`](index.md) is the /docs landing page. Its reading paths set the reading order,
  sidebar groups, and previous/next links. Every published guide must appear in exactly one path.
- [`extending.md`](extending.md) — the map of every extension surface and the honesty rules
  that bind all of them, with one page per surface under [`extending/`](extending): the
  [in-tree metric validator](extending/metric-validator.md) and its
  [worked example](extending/metric-validator-example.md),
  [exec parser plugins and custom log paths](extending/parser-plugin.md),
  [exec metric plugins](extending/metric-plugin.md), [exec rule plugins](extending/rule-plugin.md),
  [the team server](extending/team-server.md), [direct SQL on the store](extending/query-your-data.md),
  [adding an in-tree parser](extending/data-source.md), and
  [what each source's log carries](extending/source-fields.md).
- [`reference.json`](reference.json) — generated: every signal, source, validator, command,
  flag, config key and protocol field this build has, from its own registries. `make docs`
  rewrites it and `make test` fails when it and the binary disagree, which is also what keeps
  [assaio.dev/docs/reference](https://assaio.dev/docs/reference) from falling behind.
- [`evidence.md`](evidence.md) — local session→commit candidates and optional bounded PR,
  review and CI observations: methods, confidence, ambiguity, coverage, population eligibility,
  privacy boundaries and withheld conclusions.
- [`github-source-feasibility.md`](github-source-feasibility.md) — shipped raw dismissal fields,
  count meanings, finite real captures and the remaining four-track source/population gates.
- [`automation.md`](automation.md) — running assaio from cron, launchd, CI, or a status line.
- [`reconcile.md`](reconcile.md) — checking the `$` estimate against a vendor's own
  billing or usage export, offline: how columns bind, how to read the unexplained delta,
  and what no export can answer.
- [`export.md`](export.md) — how to take a snapshot of stored records, read each line type,
  distinguish null from zero, replace a window and check what the export leaves out.
- [`config.example.yaml`](../config.example.yaml) — every config key, documented, with
  defaults.
- [`PRIVACY.md`](../PRIVACY.md) — exactly what is read, extracted, stored, and never
  touched.

## Project direction

- [`ROADMAP.md`](../ROADMAP.md) — the ordered direction: each milestone's exit criteria, the
  gates that have not been met, and what `v1.0` has to mean. Direction, not commitment.
- [`compatibility.md`](compatibility.md) — what `v1.0` freezes, what it deliberately does not,
  and what is deferred. The single answer the roadmap and the release guide link to.
- [`BACKLOG.md`](../BACKLOG.md) — the implementation pool of concrete candidate items
  (`B01`–…): proposals and effort estimates, not commitments.
- [`CHANGELOG.md`](../CHANGELOG.md) — what actually shipped, per release
  (Keep a Changelog format).
- [`corrections.md`](corrections.md) — the corrections register: what was wrong, since when,
  what the wrong number showed a reader, and what the fix changed. Newest first, grouped by
  the release that shipped the correction. It exists because assaio restates history, and a
  tool that silently improves its own past is indistinguishable from one that drifts.

Lifecycle: an item graduates BACKLOG → CHANGELOG `[Unreleased]` → a row in FEATURES,
all in the shipping PR.

## Contributing and policies

- [`CONTRIBUTING.md`](../CONTRIBUTING.md) — the authoritative rules: code style, the
  local gate, git workflow, honesty rules.
- [`SUPPORT.md`](../SUPPORT.md) — where a question, a bug, a vulnerability and an idea each
  go, and what the binary already answers on its own.
- [`GOVERNANCE.md`](../GOVERNANCE.md) — how decisions are made.
- [`CODE_OF_CONDUCT.md`](../CODE_OF_CONDUCT.md) — Contributor Covenant 2.1.
- [`SECURITY.md`](../SECURITY.md) — private vulnerability disclosure.
- [`threat-model.md`](threat-model.md) — what each surface is trusted with, what is checked
  at its boundary, what an attacker who controls it can and cannot reach; the data map of
  everything that crosses the machine boundary; and the deletion procedure, run.
- [`RELEASING.md`](../RELEASING.md) — maintainers only: versioning, the immutable-
  migrations rule, cutting a release.
- [`operations.md`](operations.md) — maintainers only: every entry point (Makefile target,
  workflow, script, hook, store-writing command) with what it writes and what guards it.
- `work/` — one file per task in progress (spec, plan, journal, handoff), deleted when the
  work ships; `work/parked/` for plans that wait. Never published.
- [`format-resilience.md`](format-resilience.md) — how vendor log-format drift is
  detected and fixed: current defenses, known gaps, and the report → fixture → patch
  release loop (`format-drift` label).

## Architecture

- [`architecture.md`](architecture.md) — the whole path in order, from a log file on disk to
  a rendered figure: discovery, parse, normalize, validate at the boundary, upsert, price,
  aggregate, validator, render, export. Each step names the package and the function the
  hand-off crosses on, and marks where an exec plugin attaches and where the team server
  splits off. Read it before the decision records below, which each narrow one part of it.

## Architecture Decision Records

- [ADR 0001](adr/0001-language-and-architecture.md) — Go, one static binary, the
  `internal/` core and dependency direction.
- [ADR 0002](adr/0002-code-standards-and-enforcement.md) — code standards: what
  tooling gates vs what review holds.
- [ADR 0003](adr/0003-exec-plugin-protocol.md) — exec plugin protocol for out-of-tree
  **parsers** (subprocess, handshake + JSONL).
- [ADR 0004](adr/0004-exec-metric-plugin-protocol.md) — exec plugin protocol for
  out-of-tree **metrics** (Input on stdin → one Result), and why the team server never
  executes them.
- [ADR 0005](adr/0005-exec-rule-plugin-protocol.md) — exec plugin protocol for
  out-of-tree **rules** (verdicts on stdin → severity alerts), why `check` is their only
  host, and why the gate fails closed.
- [ADR 0006](adr/0006-session-annotations.md) — session annotations are **closed-vocabulary
  labels**, never free text, and they never leave the machine.
- [ADR 0007](adr/0007-canonical-event-contract.md) — the canonical **event contract** the
  evidence graph is built on.
- [ADR 0008](adr/0008-signal-catalog.md) — the **signal catalog**: what assaio can report,
  what a zero means, and which sources can answer each one.
- [ADR 0009](adr/0009-local-git-evidence-collector.md) — the local **git evidence
  collector** observes commits and stores none of their content.
- [ADR 0010](adr/0010-attribution-conformance-corpus.md) — the **attribution conformance
  corpus** defined an honest session→commit link before the engine existed.
- [ADR 0011](adr/0011-capability-gated-metrics.md) — a metric reads only the sources that
  record its field, so a structural silence never averages in as a zero.
- [ADR 0012](adr/0012-session-step-timeline.md) — the **session step timeline**: what a
  session did in what order, why it carries an integer rather than a path, and why its
  retention horizon is load-bearing.
- [ADR 0013](adr/0013-measurement-layers.md) — every figure states its **measurement
  layer**, so an output figure can never be read as an outcome claim.
- [ADR 0014](adr/0014-public-artifact-rules.md) — what a **publicly postable** artifact may
  say: no figure originates in the renderer, redaction is structural rather than a flag, and
  every frame carries its own limits because a shared image outlives its caption.
- [ADR 0015](adr/0015-structured-recommendations.md) — advice is a **typed record**, not a
  sentence: evidence, risk, rollback, review window and the follow-up figure are required, the
  rendered text projects the record, and a thin window abstains rather than suggesting.
- [ADR 0016](adr/0016-usage-is-a-store-row-not-an-event.md) — **AI usage is a store row, not
  an event**: the observation contract covers the domains that have no store row of their own,
  and the unused AI half is deleted rather than kept as a second canonical model.
- [ADR 0017](adr/0017-a-source-without-a-token-counter.md) — a source with **no token counter**
  is a tier (`activity-only`), not a row of zeros: the parser leaves the fields empty *and* the
  matrix declares them unanswered, and every token- and dollar-denominated figure reads only
  the sources that count.
- [ADR 0018](adr/0018-local-session-commit-evidence.md) — local **session→commit evidence** is
  recomputed from content-free observations and preserves ambiguity and abstention. Since v0.36
  `evidence --github` has read pull requests, with reviews, checks and bounded history added later.
  No edge is stored. A stored graph remains future work.
- [ADR 0019](adr/0019-repository-identity.md) — a **repository's identity** is a local key beside
  its name: rows name their repository without holding its path, a name two repositories share is
  split, joins from a directory never go through an unresolved identity, and nothing new leaves
  the machine.
- [ADR 0020](adr/0020-correlation-privacy.md) — **correlating sessions with delivery data** stays
  on the machine that ran it: connectors run only when asked, as the user, and ask for a
  repository and a window. Sync v2 omits branch names and sends a keyed member digest (`B227`);
  small team cohorts hide per-member session rows (`B228`). Other allowed sync fields can still
  support external joins, and no server view may show one member's correlated changes.
- [ADR 0021](adr/0021-commits-a-forge-writes.md) — a **commit a forge wrote** is judged by the time
  that means work: a squash is a low-confidence landing, a rebase merge keeps its author time, a
  forge merge commit is no candidate, and an amend reaches both sessions.
- [ADR 0022](adr/0022-pull-requests-through-gh.md) — **`evidence --github`** reads pull requests
  through the user's own `gh`: only listed commits a reflog records as made in this clone become
  candidates, and linking them to a pull request changes no status.
- [ADR 0023](adr/0023-github-review-and-head-check-observations.md) — **bounded review and
  current-head check observations** from the same explicit `gh` read include total and listed
  counts, and remain facts about pull requests rather than session outcomes.
- [ADR 0024](adr/0024-bounded-github-history.md) — **independent bounded GitHub history** keeps
  suite/run coverage, nullable populations and justified snapshot counts explicit, while
  withholding exact rounds, comparable pipeline CI rates and unsupported merge/revert claims.
- [ADR 0025](adr/0025-bounded-review-dismissals.md) — **raw bounded review dismissals**
  preserve actual source times, nullable review joins and separate timeline/slice counts without
  rewriting current review snapshots or deriving rounds.
- [ADR 0026](adr/0026-configured-git-identity.md) — `evidence` compares each commit's author with
  the clone's **configured git identity**. It sets aside other addresses unless GitHub chose the
  address, when a mismatch is `unknown`. It stores and prints no address and reports no commit
  total per address.
- [ADR 0027](adr/0027-analytical-snapshot.md) — `export` writes a window's stored records as a
  **versioned NDJSON snapshot** (`assaio.snapshot/v1`). Null differs from measured zero. A later
  snapshot replaces the earlier one. Branches, paths and annotations stay out.
