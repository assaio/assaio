# 27. Export writes one store's records as a versioned analytical snapshot

## Status
Accepted (2026-12-24)

## Context
`report` and `analyze` print aggregates. A consumer trying to reproduce a total needs the records
that went into it and a way to identify those left out. The SQLite schema is an implementation
detail under [compatibility](../compatibility.md). A consumer building against its tables would
also have to follow changes to the way assaio stores and corrects records.

The roadmap's exit test for a public analytical export is that an outside consumer can reproduce
eligible totals, including a corrected row, and name the populations those totals exclude. Two
repositories that share a name must stay separate in that consumer's results.

## Decision

**Write one versioned NDJSON document.** `assaio-agent export` writes `assaio.snapshot/v1`.
Each line is one JSON object. The manifest comes first, followed by usage records, sessions and,
with `--steps`, steps. Usage records are ordered by `ts`, `tool`, `key`. Sessions are ordered by
`firstTs`, `tool`, `session`. Steps are ordered by `session`, `timeline`, `seq`. The same store
and the same clock give the same bytes.

**The contract covers the JSON field names and their meaning.** Moving a field or changing what
it means requires a new schema id. The schema joins the machine-readable contracts that freeze
at v1.0. The store types and SQLite tables behind those fields remain implementation details.

**One document describes one local store.** The manifest's `scope` is `one-store`. Files from
several machines carry nothing that says whose activity each describes. Joining them into a
per-person table is unsupported. The command refuses a store holding any team member row, even
one outside the window. The team server decides under what terms a member's rows may be exported.

**Read the whole window in one transaction.** Records, sessions, steps, each source's last run
and the step horizon come from the same read. A concurrent import cannot split them across two
states of the store. `window.since` is an inclusive floor. `window.until` records when the store
was read. It applies no upper time filter, in keeping with `report`.

**Replace the window on every read.** The manifest's `semantics` gives `full-window` for the
snapshot and `replace` for corrections. A later snapshot of the same window replaces the earlier
one. A consumer never appends it. A re-read can correct or remove any record. A corrected record
keeps its `key`. A removed record is absent from the next snapshot.

The `key` is 128 bits of a SHA-256 digest over the tool and the store's own deduplication key.
The raw key can contain session ids and file fingerprints and stays in the store.

**Separate repositories within the document.** Under [ADR 0019](0019-repository-identity.md),
repository `status` is `resolved`, `unresolved` or `ambiguous`. A resolved repository gets a
`ref` such as `r1`. This ordinal distinguishes repositories with the same project name. It is
local to the document and joins nothing outside it.

**State the measurement layer of each figure.** The manifest's `layers` maps
`<line type>.<field path>` to the layer defined by ADR 0013. It covers the manifest's `counts`
and each figure on a usage, session or step line. It excludes `sources[].lastRun` and `priceTable`.
`linesAdded`, `linesRemoved` and `reworkLines` measure `output`. Every other figure listed,
including cost, measures `activity`. No figure says whether the work held.

**Distinguish how sessions started.** A session line carries a `startClass` of `terminal`,
`scripted`, `unrecognized`, `mixed` or `startless`. A rate across different classes can measure
how often a script ran. The usage line keeps the source's own start name in `entrypoint`.

**Reserve zero for a measurement.** The manifest lists what each source answers. An unanswered
counter is null. An unknown price gives a null amount and `priced` false. Two rules govern a
stored count that the source does not declare.

- Keep a positive token count. A parser plugin can supply one, and `report` totals and prices it.
- Leave an undeclared activity count null even when the store holds a value. A source that
  records only some of its failures would otherwise contribute a partial count.

An older build could read tool calls without a split by purpose. On such a row the purpose counts
and `toolErrors` are null. A session without a turn-grain record has null `turns`, `activeMinutes`
and `peakContextTokens`.

**Count the populations a total leaves out.** The manifest counts unpriced records and their
tokens. Records from sources without a token counter count in both `untokenedUsage` and unpriced
usage. `lineBlindUsage` counts records from sources that record no lines. The manifest also
counts records by repository status. Each record's API-equivalent cost estimate uses the same
pricing call as `report`. `priceModel` names the table entry that priced it.

**Limit what leaves the store.** Git branches can join to a pull request and its author
([ADR 0020](0020-correlation-privacy.md)). They stay out, as do directory paths and the subpath.
Session annotations stay on the machine under [ADR 0006](0006-session-annotations.md). Neither
the repository key nor its salt leaves the store. Project, skill and sub-agent names become
stable pseudonyms unless `privacy.anonymize` is false. A test checks every emitted field against
an allow-list.

**Include the step timeline only on request.** `--steps` amends the local timeline limit in
[ADR 0012](0012-session-step-timeline.md). The store's sub-agent timeline id can contain a name
somebody chose. Each timeline gets a number within its session instead. A step carries no model,
token count or tool name.

**Write locally.** Nothing is sent. The command writes to stdout or to the file named by
`--output`. It creates the file with mode 0600 and replaces the destination in one rename.

Rejected alternatives:
- **Publishing the SQLite schema.** A correction that rewrites stored rows would become a breaking
  change.
- **Exporting only aggregates.** A consumer could neither inspect a corrected row nor identify
  the records left out of a total.
- **Writing zero with a separate note for an unanswered counter.** A consumer summing the field
  could not distinguish that zero from a measurement.

## Consequences
- There is no incremental export. `state` is always `current` and is reserved for an incremental
  form. `--since` counts days back from the run, so two runs rarely share a floor. See
  [the export guide](../export.md) for replacing the overlap.
- Session ids, model names, timestamps and each source's own start name leave the store unchanged.
  A session id can join to a record outside assaio. The default file is pseudonymised and can
  still identify activity.
- The snapshot inherits the store's limit on corrections. A stored token count is never corrected
  downward (`B116`). Summed per-record costs can differ from `report` in the last floating-point
  digits.
- There is no published JSON Schema file (`B06`, `B99`), Parquet export or HTTP read.
