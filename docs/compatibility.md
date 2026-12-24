# Compatibility

This page defines what `assaio` promises to keep compatible and what it does not.
[ROADMAP.md](../ROADMAP.md), [RELEASING.md](../RELEASING.md), and [extending.md](extending.md) link
here because their separate versions disagreed for several releases without detection.

`assaio` is pre-1.0. Before `v1.0`, a minor release may break any contract; the changelog marks such
changes **Breaking**. The sections below define the `v1.0` commitments.

## Frozen at v1.0

These are the contracts a third party builds against. At `v1.0` each gets a version, a
compatibility test, and a written deprecation path; after it, a breaking change needs a major.

| Contract | Where it lives |
|---|---|
| Exec plugin protocols — parser, metric, rule | [extending.md](extending.md), ADR [0003](adr/0003-exec-plugin-protocol.md) / [0004](adr/0004-exec-metric-plugin-protocol.md) / [0005](adr/0005-exec-rule-plugin-protocol.md) |
| The observation envelope and its payload types | ADR [0007](adr/0007-canonical-event-contract.md) |
| Signal ids and what a zero means for each | ADR [0008](adr/0008-signal-catalog.md), `assaio-agent signals` |
| The recommendation record and its lifecycle | ADR [0015](adr/0015-structured-recommendations.md) |
| The team sync protocol | [extending/team-server.md](extending/team-server.md) |
| Machine-readable output — `analyze --format json`, `report --format json\|csv`, `evidence --format json`, `docs export` | `docs/reference.json`, [evidence.md](evidence.md) |
| Analytical snapshot written by `export` — `assaio.snapshot/v1` | [export.md](export.md), ADR [0027](adr/0027-analytical-snapshot.md) |

## Additive GitHub evidence fields

`evidence --github --format json` adds observation type `scm.review.dismissed` and nullable PR
`reviewDismissals` coverage. The event uses the existing envelope for its opaque id, source,
provenance, privacy, occurrence time and invocation `observedAt`.

| Addition | Machine-readable fields and meaning |
| --- | --- |
| `ReviewDismissal` payload | Required `number` (PR number), `previousState` (source-stated closed review state), `dismissedAt` (actual event time); optional `reviewId`, `commit` (reviewed hash), `submittedAt` (actual review submission time). A null source review leaves all three optional fields absent. |
| Nullable `reviewDismissals` / `TimelinePopulation` | `totalCount` (all timeline events), `filteredCount` (selected dismissals), `pageCount` (source-reported returned slice count), `listed` (actual retained nodes), `hasPreviousPage` (source-stated selected truncation). Missing coverage is null/unavailable; independently validated raw events may still appear. |

The source selects only `__typename`, `id`, `createdAt`, `previousReviewState` and nullable
`review { id submittedAt commit { oid } }` for each dismissal. Actual event time is required,
with no fallback. The last-100 slice remains bounded. Consumers must accept the additional event
type and optional coverage while preserving absent values as unknown.

When the dismissal fields shipped, they changed no algorithm, matching rule, snapshot metric or
existing field meaning. The ids stayed `session-commit/v2` offline and `session-commit/v3` with
`--github`. The next section covers their replacements. The addition needed no store migration
and changed no sync, dashboard, share or plugin contract. See
[ADR 0025](adr/0025-bounded-review-dismissals.md) and
[the source/count guide](github-source-feasibility.md).

## Evidence identity and absent coverage

`session-commit/v4` replaces v2 for commits alone and `session-commit/v5` replaces v3 with
`--github` ([ADR 0026](adr/0026-configured-git-identity.md)). Compare coverage only for the same
id, clone and identity setting. Equal `configuredIdentity.basis` values alone cannot establish
that. The new `configuredIdentity` block contains `basis` and `applied`. The latter is null or
holds `unknownForgeLandedCommits` and `sessionsWithOtherIdentityCommitsOnly`. Candidates and
alternatives omit `identity` when nothing was compared. A result's `reason` can now be
`other-identity-commits-only`.

`summary.layer` gives the measurement layer. The `terminal`, `scripted`, `unrecognized`, `mixed`
and `startless` counts in `summary.startClasses` sum to `population`. In `summary`,
`candidateCoverage` and `resolvedCoverage` are null over an empty population, previously 0.
Below 5 named merged pull requests the request-changes share in `changes` keeps `numerator` and
`denominator`, sets `value` to null and gives `reason` as `too-few-observations-for-a-share`.

## Absent counters in `report`

In `report --format json`, `cache_write` and `reasoning` are null when no source in the row
records them. CSV leaves the cells empty. Codex and Gemini CLI record no cache write. Claude Code
and Cline record no reasoning. When no source counts tokens, as with Antigravity CLI alone, `in`,
`out` and `cache_read` are also null or empty. All five previously gave 0. Mixed rows sum only
sources that record each counter. `tokened` says whether any source in the row counts tokens.

For a reasoning share, divide `reasoning` by `out_reasoning_counted`, the part of `out` from
sources that count reasoning tokens. The new field is 0 when none does. It is the last CSV
column. Existing columns keep their positions.

## Analytical snapshot

`export` uses one schema id, `assaio.snapshot/v1`. Moving a field or changing its meaning requires
a new id. Null and measured zero are distinct. A later snapshot of a window replaces the earlier
one. `state` is always `current` today. `layers` covers the manifest's `counts` and each figure on
a usage, session or step line, excluding `sources[].lastRun` and `priceTable`. Internal types and
SQLite tables are outside the contract. See [export.md](export.md).

## Plan ratio in `analyze --format json`

For `subscription-fit`, `read.key` is always `neutral`. It was `good` at 1x and above and `watch`
below. `read.label` is now `ABOVE PLAN` or `BELOW PLAN` in place of `PAYING OFF` or `WATCH`.
Below 1x with some tokens unpriced, the ratio is a floor and the label is `REPORTED`. The figure
label changed from `value multiple` to `usage / plan price`. Update scripts that branch on the old
keys or look up the old figure label.

Before v1.0 the changed algorithm ids, null coverage, null counters and plan-ratio read are
announced under **Breaking**. Consumers that read coverage or counters as plain numbers must
accept null.

## Not frozen, and guaranteed instead

**The SQLite schema is an implementation detail.** It is not a public API and will not be frozen at
`v1.0`. Direct database reads are supported for exploration
([extending/query-your-data.md](extending/query-your-data.md)), not integration.

These guarantees take its place:

- **Forward migration** from any released version to any later one, applied automatically and tested
  from the oldest supported version. A shipped migration's name and content never change (see
  [RELEASING.md](../RELEASING.md#schema-changes-hard-rule)).
- **Export.** `assaio-agent export` writes every usage record and session in a window and, on
  request, its stored steps. A consumer can reproduce `report` totals from the snapshot, which
  freezes at v1.0 with the other outputs. It omits git branches, directory paths, session
  annotations and repository keys ([ADR 0027](adr/0027-analytical-snapshot.md)). The command
  refuses a store with team member rows. Analysis and export need no network, server or license.
- **Backup.** The store is one file. Copy it while `assaio` is idle for a complete backup.

The v0.12 migration corrected a semantic error by rewriting stored rows, and more corrections may be
needed. Freezing the schema would have made that correction a breaking change instead of a bug fix.
The guarantee is that stored history stays *correctable*.

## Deferred, and not a v1 contract

**An in-process Go plugin API.** Exec protocols are the extension boundary: language-neutral,
opt-in, validated at the boundary, and limited in time and size. No measured performance or
deployment need yet justifies a dynamically loaded in-process API, and Go's `plugin` package is not
portable. If added, it will be a second boundary alongside exec, not a replacement.

**Assaio Cloud.** The managed service is outside this repository's compatibility surface. It will
use the contracts above. The open-source binary will not require it.
