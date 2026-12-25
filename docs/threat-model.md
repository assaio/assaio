# Threat model

What assaio trusts, what it checks at each boundary, and what an attacker who controls a
given surface can and cannot reach. It is the security counterpart to
[`PRIVACY.md`](../PRIVACY.md), which states what is read and stored, and to
[`architecture.md`](architecture.md), which is the path the data takes.
Vulnerability reporting is [`SECURITY.md`](../SECURITY.md); this document does not restate
it.

Scope is the `assaio-agent` binary and the team server in this repository. Out of scope:
the AI coding tools whose logs assaio reads, the operating system, and the reverse proxy an
operator puts in front of `serve`.

Every claim below names the code that enforces it. Where a boundary is weaker than it
looks, that is stated rather than omitted — an unenforced promise is worse than an absent
one.

## 1. Trust surfaces

### Local session logs — read

**Trusted:** their location, and nothing else. `internal/paths` resolves the built-in roots.
`CLAUDE_CONFIG_DIR` moves the Claude Code root and `COPILOT_HOME` moves the GitHub Copilot CLI
root. `sources.<tool>` in config replaces the built-in roots entirely, including any set by
these variables (`paths.Resolve`). `doctor` and `init` also check for Claude Code config
directories under your home directory (`.claude`, `.claude-*`) that no root covers. They only
stat those directories and open nothing inside them (`paths.UnreadClaudeRoots`).

**Never trusted:** their content. assaio opens each file read-only and never writes,
renames, or deletes one.

**Checked at the boundary** (`internal/parser`, shared by every parser):

| Check | Enforced by |
|---|---|
| The scanner holds at most 16 MiB of a line in memory. It cuts a longer line at that limit. The line fails to decode and is skipped and counted. The scan continues through the rest of the file | `parser.MaxLineBytes`, `parser.NewScanner` |
| A line that will not decode is skipped and counted, never fatal | each parser's scan loop; `ingest.ingestParsed` |
| Negative and overflow-magnitude counts are clamped | `parser.NonNeg`, `parser.SumNonNeg` |
| A portion larger than its whole is clamped to the whole | `parser.Subset` |
| A vendor "closed vocabulary" field that is not vocabulary-shaped is dropped | `parser.VocabularyToken` |
| A tool name is matched against a fixed allowlist and then discarded | `parser.ToolCounts`, `parser.StepKind` |
| A record with no timestamp is dropped and counted as skipped | `ingest.dated` |
| No panic, no negative count, no empty dedupe key, on any input | each parser's `FuzzParse` (`make fuzz`) |

**An attacker who controls a log file can:** distort your own figures. The in-tree parsers
clamp shape, not magnitude — `usage.CheckCounts`'s `MaxCount` guards the two *external*
boundaries (below), not a local file — so a crafted transcript can store an implausible
token count. They can also consume disk, bounded by nothing but the store's own growth,
which `doctor` reports and `compact` reclaims.

They can also set two stored text fields directly: `skill` and `agent`. These are read
verbatim from the vendor's own attribution fields, with no vocabulary or length clamp on the
local path — the clamp exists only where a record arrives from outside the process
(`server.maxStringField`, 512 bytes). Both are pseudonymized on every shareable surface, and
`share` cannot render either at all. This asymmetry is deliberate on the reading side and
worth knowing on the writing side.

**They cannot reach:** code execution — the parsers decode JSON and count, and nothing in a
log is ever evaluated, expanded, or executed. Nor can they make the core exfiltrate content:
local analysis has no network path, and the requests `evidence --github` makes use two fixed repository queries with a repository name and page cursor — nothing read from a log, prompt text and model output are not extracted, and
recorded diff or file-body content is decoded only long enough to derive line and rework
counts. Content and paths used in memory are discarded (`usage.Record.Cwd` is `json:"-"` and
is not a column).

### The store — write

**Trusted:** it is a local file, owned by you, at `paths.DBPath()` (`XDG_DATA_HOME`-aware).
Anyone who can write it already has code execution as your user, so it is not a security
boundary — it is a durability and blast-radius one.

**Checked:** SQL in `internal/store` is never assembled from anything but compile-time
constants, and every value is bound as a parameter. Migrations are append-only by repository
rule ([`RELEASING.md`](../RELEASING.md)). `store.Open` applies them on open.

**The blast radius is deliberately shaped:**

- `assaio-agent clear` has no `--db` flag. It opens `paths.DBPath()` and nothing else, and
  it prints that path plus the record count *before* deleting. There is no ambiguity about
  which file a destructive command is aimed at, and there is no way to aim it at a copy —
  which is why the deletion test in part 3 redirects `XDG_DATA_HOME` instead.
- `clear` requires an explicit scope (`--all`, `--older-than`, `--tool`, `--labels`).
  Without `--yes` it names the store, says what the scope would delete, deletes nothing
  and exits non-zero.
- Session labels survive every scope but `--labels`, and the command says how many it kept.
  No re-import can rebuild them. `--labels` alone or with `--all` deletes every label.
  With `--older-than` or `--tool` it deletes only the labels of sessions removed entirely.
- `clear --all` also empties `ingest_source`, which holds run times and counts per source.
  It then rewrites the store file so no deleted bytes remain in it. Any other scope leaves
  the deleted rows' bytes in the file until `compact` rewrites it. A narrower `clear` that
  deletes anything says so and names `compact`.
- If another process is reading the store during the rewrite, for example a running `export`,
  the rewrite cannot finish. `clear --all` exits non-zero and says the records are deleted
  but their bytes remain in the file until `assaio-agent compact` succeeds. `compact` fails
  for the same reason until the reader finishes.
- Every `clear` that deletes usage records also empties `digest_snapshot`, so the next
  `digest` reports a first run.
- `usage_record_pre_response_grain` holds Claude Code rows from before v0.12 that an upgrade
  archived, including project, branch and session id. No report reads it. `clear --all`
  empties it in the same transaction as the usage records. Narrower scopes keep it and say so.
- `covered_subagent` holds each sub-agent's id and the time of its newest turn. This keeps a
  sub-agent already stored turn by turn from being counted again from its parent transcript.
  The table is never synced, exported or rendered. `clear` removes its rows under the same
  scope as the turns.
- `ingest_file` is the only table holding a full local path. It is never synced, exported,
  or rendered.
- The `repository` table holds each repository root once as a name and a keyed hash of its
  path. `repository_salt` holds the key beside it in the same file, so anyone holding the store
  can test a guessed path. Neither is synced, exported or rendered. `clear --all` empties the
  first and replaces the second.

**Availability:** the store grows without an upper bound except for the step timeline, which
`trace.horizon_days` prunes (`ingest.pruneTrace`, counted and reported). `doctor` states
size, growth rate and reclaimable space every run.

### A local git repository — read

**Trusted:** the repository path the user passes to `evidence` or `survival`, and nothing in
its history. `internal/vcs` invokes the installed `git` binary with assaio-controlled
arguments and bounds one output line to 1 MiB.

**What crosses the boundary:** Both `evidence` and `survival` read the commit hash, commit time,
author time, parent hashes and line counts from the commit log. They keep only the number of
parents. They hold log paths to count files and assign categories, and the subject to check for
git's generated revert prefix. To tell whether GitHub.com's own identity committed the change,
git matches the committer itself and returns only hashes. No path, branch, subject, diff, file
body, author or committer name or e-mail enters `event.Event`. Invalid headers and events are
skipped and counted.

`survival` also holds the list of paths changed in the window. `vcs.Blame` runs `git blame` on
each at `HEAD`. For each run of lines git returns the commit hash, two line numbers and a line
count. For each commit it also returns the author and committer names, e-mails, times and time
zones, the subject, the previous commit's hash and the file name. It returns no line of the
file. `survival` keeps only the number of lines per commit hash for the tally and discards the
rest. It stores, prints or sends none of the blame output. It prints only the totals from it.

**What `evidence` adds:** the default local store's session id, tool, project name, the
repository its rows resolved to, and first and last timestamps. The command has no `--db`,
rejects any row with a member, writes no observation or edge and exposes no person or ranking
field. A repository can control commit hashes, timestamps and change counts and so distort
its own candidate results. Every answer is labelled as bounded proximity with confidence or
abstention, never as causation.

**Identity:** `evidence` reads this clone's `git config user.email` and holds the address in
memory. It passes the address to a local git process as a fixed-string author filter over
exactly the commits being matched. Git returns only hashes (`vcs.ConfiguredAuthor`). The
address is never stored, printed, exported, included in an error or sent over the network.
While git runs, anyone who can list this user's processes can see the address in its arguments.
With an address configured, `evidence` lists a commit under another address as an alternative
and excludes it from the candidates unless the forge landed it. If the forge landed it through
a squash, web edit or revert button, for example, `evidence` marks its identity as unknown and
keeps it as a candidate. Identity can only remove candidates. It never ranks the rest or raises
confidence. `evidence` gives no commit total per address because in a repository shared by two
people that would be a commit count per person. It counts forge-landed commits it could not
place and sessions with only commits from other identities in reach.

**Residual:** `evidence` recognises only GitHub's committer as a forge. A squash or merge
landed by another forge under another address counts as another identity, not as unknown.
A commit observation carries no author. Without a configured `user.email`, or with
`--no-identity`, overlapping users cannot be separated. People sharing an address cannot be
separated at all. Your own commit under another address counts as another identity.
A repository is known only by its root's path on this machine, so two clones, or one checkout
before and after a move, are two repositories. History stored before v0.35.0 whose transcript
is gone has no repository. `evidence` reports these limits without inspecting content.

### Correlation — sessions joined to delivery data

**What a join adds:** which change an AI session sat near. The delivery side is readable by
anyone with access to the repository, authors included, so a join can identify people even
though assaio fetches no identity.

**The rule** ([ADR 0020](adr/0020-correlation-privacy.md)): commit observations and every
session→delivery edge are `local-only`. They are computed and printed on your machine and never
stored by assaio, synced, rendered on a dashboard or a `share` artifact, or sent to a plugin.
A caller can save the explicit `evidence` output. `evidence` has no `--db`.

**A connector** runs only on an explicit per-invocation flag, through your own client, which holds
the credentials. Its request names a repository and a page cursor and nothing derived from the store
— never the commits your AI sessions touched — and asks only for allowlisted fields. Today that is
`evidence --github`, which runs `gh` ([ADR 0022](adr/0022-pull-requests-through-gh.md),
[ADR 0024](adr/0024-bounded-github-history.md)). Two fixed independent walks read bounded PR,
review/head-check and historical suite/run fields: content-free ids, hashes, closed states,
source times and counts, without person, name, body, output or branch fields. The base walk has
at most 20 pages of 50 PRs and the historical walk at most 20 pages of 5 PRs; each can additionally
re-read at most 20 pages from the top. Every call is bounded to 60 seconds and 8 MiB, and a source
error fails the document. The queries run as you and can appear in your organization's API audit
log, which shows how often they run.

**Residual:** a pull-request number or commit hash printed locally identifies work to anyone who
can read the repository; on a repository owned by a user, the repository path contains that
user's login. Sync v2 no longer sends a branch name or cleartext member label. It still sends
`Project`, `Subpath`, `SessionID` and timestamps, which can join to work or a telemetry account
outside assaio. For fewer than five distinct synced members, the team panel hides per-member
session rows and shows an aggregate distribution (`B228`); an authorized server operator still
holds the underlying records.

### The team server — network

This is the one exception to assaio's offline posture in its own code; exec plugins you
configure are separate programs. It is opt-in twice: you run the server, and you point
`sync` at it.

**Trusted:** the network it sits on. `internal/server` ships **no TLS of its own** — put a
reverse proxy in front of it, on a network you trust. `sync` warns when `--server` is
plaintext `http://` to a non-localhost host, because the token and the usage data are then
in cleartext.

**Checked at the boundary:**

| Check | Enforced by |
|---|---|
| Every route but `/healthz` requires a bearer token, the dashboard included | `Server.Handler`, `authorizedReader` |
| The secret is verified **before a byte of the body is read** | `handleUsageV2` |
| Constant-time comparison; an empty configured secret never matches | `constantTimeEqual` |
| A secret is at least 16 characters; two members may not share one | `Members.Validate`, `MinTokenBytes` |
| Sync v2 requires a per-member token bound to a `member-v2-` digest and a protocol-2 store; shared-token mode refuses writes | `handleUsageV2`, `ValidateSyncMemberDigest`, `SyncProtocolVersion` |
| The wire record excludes `Member` and `GitBranch`, and unknown fields fail the whole push | `SyncRecordV2`, `handleUsageV2` |
| The client refuses redirects and old-server responses instead of falling back to v1; the new server returns 426 on v1 writes | `syncHTTPClient`, `pushUsage`, `handleUsageV1Upgrade` |
| Request body capped at 128 MiB | `maxUsageBodyBytes`, `http.MaxBytesReader` |
| Per-secret fixed-window rate limit (120/min default) | `rateLimiter.allow` |
| Header, read, write and idle timeouts on every connection | `readHeaderTimeout`, `readTimeout`, `writeTimeout`, `idleTimeout` |
| Every record range- and magnitude-checked, same bounds as the plugin boundary | `validateRecord` → `usage.CheckTimestamp`, `usage.CheckCounts` |
| Tool must be a known source or a well-formed `plugin:<name>` | `knownTools`, `pluginToolPattern` |
| A push failing validation is rejected **whole**, never partially inserted | `handleUsageV2` |
| Every dedupe key prefixed `<member>:`, so a row has one possible writer | `handleUsageV2` → `InsertSynced` |
| Offline migration validates a complete map and dedupe prefixes, then rekeys and verifies in one transaction | `MigrateSyncIdentity` |
| Method and path quoted before logging, so a crafted path cannot forge log lines | `logRequests` |
| Error responses describe the client's own data, never internal detail | `handleUsageV2` |

**An attacker holding a valid token can:** read the whole team dashboard. There are no
roles — any configured secret grants a read, which the code says out loud rather than
inventing a role model the product does not have. In **shared-token** mode
(`Identity.ClientAsserted`, one secret for everyone), they cannot push v2 usage: the server
returns 409. Configuring `server.members` with keyed digests switches to `ServerDerived`, where
the member is bound to the presented token and cannot be asserted by the request body. A holder
of one member's token can push as that member. `serve` names the active mode at startup.

**They cannot write** another member's rows in `ServerDerived` mode (the dedupe prefix gives
each row exactly one writer). They cannot read prompts, code or full local paths through the
server, because none of those leave a machine. They cannot make the server execute a metric
plugin ([ADR 0004](adr/0004-exec-metric-plugin-protocol.md)).

**An attacker on the wire, without TLS, can:** read the token and the usage data, and replay
a push. This is the MVP boundary, stated in `internal/server`'s package doc, in
[`PRIVACY.md`](../PRIVACY.md), and by `sync` itself.

**Residual:** the client derives a digest with HMAC-SHA256 from a private, client-held identity
key and a stable local input. A lost or rotated key changes that digest without an automatic
rekey procedure. Historical collisions in the old 40-bit labels cannot be separated. The
offline migration command does not prove `serve` has stopped; old backups, SQLite free pages
and WAL files may retain old labels and branches. The operator must not run an older server
binary against the migrated store. The v2 payload still carries project names, subpaths,
session IDs and timestamps, so access to server data can still enable external joins.

### Exec plugins — running someone else's code

This is the one surface where assaio executes code it did not write. **The process is not
the boundary; the config file is.**

**Trusted:** completely, once declared. A plugin runs as a subprocess with your user's
privileges and reads whatever your user can read. There is no sandbox, and this document
does not pretend there is one.

**Checked before it runs** (`plugin.Resolve` / `plugin.ResolveMetric`, `config.PluginConfig`):
opt-in from `config.yaml` **only** — never discovered on `PATH`, never downloaded, never
auto-registered; name must match `[a-z0-9-]+`; a relative command is resolved through
`exec.LookPath`; every capability name — the plugin's declaration and your `needs:` veto alike
— must be in assaio's closed capability set, and a declaration naming an unknown section,
column or predicate is refused whole before any window is serialized; timeout parses
(60s default).

**Checked while it runs:** the run is bounded by `Config.Timeout` with `cmd.WaitDelay =
killGrace` (2s), so a grandchild that survives the kill cannot stall assaio; stdout is capped
— 64 MiB for a parser plugin's JSONL stream (`maxStdout`), 1 MiB for the single document a
metric or rule plugin replies with (`maxMetricStdout`, `maxRuleStdout`) — and the cap breach
is checked *before* `ctx.Err()`, so a flood is not misreported as a timeout; stderr is
prefixed and passed through rather than swallowed.

**Checked on everything it emits:** a handshake line naming the expected protocol version and
the configured plugin name; then, for a parser plugin, per record line: strict JSON
(`DisallowUnknownFields` — an `outputTokens` where the protocol says `output_tokens` is a named
violation, not a silent zero), every string bounded at 512 bytes, `granularity` from a closed
set, at least one token counter, exactly one JSON value per line, and `usage.CheckTimestamp` +
`usage.CheckCounts`. A bad record line is skipped and counted, never fatal; a bad *handshake*, a
timeout, or a non-zero exit drops the whole run. The metric and rule protocols are stricter
still — one document, and any protocol failure discards it whole rather than acting on something
partially sanitized. Everything stored is namespaced `plugin:<name>` (`parser.PluginPrefix`), so
a plugin can never impersonate a built-in source, and it lands through `Store.Insert`
(first-write-wins) rather than the restating path.

**What each protocol sends outward** matters as much as what it accepts back:

- **Parser** ([ADR 0003](adr/0003-exec-plugin-protocol.md)) — receives nothing. One
  environment variable, `ASSAIO_PLUGIN_PROTOCOL=1`, and the argument `scan`.
- **Metric** ([ADR 0004](adr/0004-exec-metric-plugin-protocol.md)) — receives your stored
  aggregates on stdin: project names, model names, member pseudonyms, token and line counts.
  Never prompt, response or repository content, none of which is stored. Since protocol 4 it receives only
  what it declared in its own `describe` run — the sections, the columns inside them, and the
  rows its predicates admit — so the default disclosure is narrower than the plugin's
  self-declared reading list, not wider. `needs:` in `config.yaml` is your **veto** over that
  list: anything you exclude is left out of the envelope and named to the plugin in
  `withheld`, rather than sent as an empty array it could mistake for a window with none.
- **Rule** ([ADR 0005](adr/0005-exec-rule-plugin-protocol.md)) — receives strictly less:
  the window's verdicts with their ranked `Bars` **stripped before the call**
  (`buildRuleInput`), because that is where project, skill and sub-agent names appear and a
  rule gates on a verdict, not on which repository produced it.

**A hostile plugin can reach:** everything your user can. Declaring one is the security
decision; nothing after it is. Know what a metric plugin does with the aggregates before you
declare it.

**It cannot:** write a record outside the validated shape, claim to be a built-in tool,
overwrite a stored row (first-write-wins), or alter an in-tree verdict — a rule plugin emits
alerts and cannot clear one.

### The `share` artifact — publication

`assaio-agent share` is the only surface built for strangers, and it is the one where a
mistake cannot be recalled: the image outlives the store it came from, and a re-shared image
arrives with the caption stripped off ([ADR 0014](adr/0014-public-artifact-rules.md)).

**Trusted:** nothing. Redaction here is **structural, not a flag** — there is no
`--no-anonymize` equivalent because no field `share.Assay` carries can hold a repository,
member, path, branch, skill or sub-agent name. There is no code path that renders one.

**Checked:** `internal/share`'s own `TestNoUserChosenNameReachesAnySurface` plants a secret
into every user-chosen string on every row — project, member, entrypoint, and the
`plugin:<name>` tool label — renders every output the command can produce, and fails if the
secret appears in the HTML, the text, the post, or the marshalled JSON payload. It walks the
payload as well as the rendered text, because the preview page ships the whole `Assay` as
JSON and a field nothing draws today is still a field that left the machine.

Repositories appear only as a count, labelled *never named*. An out-of-tree parser's tool
label collapses to `a plugin source`, since that name comes from your own config rather than
from a vendor. Tools and models **are** named, deliberately: which agent and which model ran
is a fact about a vendor, not about you.

**No figure originates in the renderer.** Every number is read from what `internal/analyze`
published for the same window, including its published *string*, so a card cannot disagree
with the report it came from.

**The artifact makes no request.** The preview page is self-contained — inline CSS, one inline
script, no external font, image or request — and the PNG, MP4 or WebM it offers are produced in
your own browser from a canvas and saved by your own download. `share` writes a file and asks the
desktop to open it (`open`, `xdg-open`, `rundll32`); `--no-open` writes the file and stops.
`share --format text` prints the post text or writes it to the file named by `--output` and opens
nothing. On an empty store, `share` first imports your logs, which starts any parser plugins you
configured. Elsewhere, `evidence` and `survival` run `git`, and metric and rule plugins run as
subprocesses.

**Someone who receives a posted card learns:** which tools and models you use, aggregate
token, line and cost magnitudes, a session-shape fingerprint, and how many repositories were
active. That is real information about an organization's scale, and posting is a choice. They
learn no name, path, branch, prompt, or line of code.

## 2. Data map

### What never leaves the process at all

assaio extracts no prompt text or model responses into any record. It decodes recorded diff
hunks and the bodies of created or deleted files in memory only to count lines and rework,
then discards them. A diff line contributes a `+1` or a `-1` by its prefix. The text after
the prefix is unused. None of this content leaves the process.

The parser holds file paths in memory to group edits within one transcript and discards them
when parsing ends. Ingest discards the session's working directory once it resolves the
repository root. Neither path is stored in a usage record or a step.

### What never leaves the machine

The store at `~/.local/share/assaio/assaio.db` (`XDG_DATA_HOME`-aware), including the
`ingest_file` table's full local paths, the `session_label` annotations you type with
`mark` — `sync` does not send them, and no other path does — and the per-install
pseudonymization key at `pseudonym.key` (mode `0600`), which is what makes a `project-xxxx`
label unreproducible by anyone who does not hold it.

Local commit observations and session→commit results never leave the machine and are never
stored. `evidence` prints them only to local stdout ([ADR 0020](adr/0020-correlation-privacy.md)).
The configured git address `evidence` compares against also stays on the machine and is never
stored. The `repository` table's keyed path hashes and `repository_salt` never leave the
machine. The `covered_subagent` and `usage_record_pre_response_grain` tables also stay on
this machine. Neither is synced, exported or rendered.

### Where the network is, exactly

Two code paths in the whole binary can open a socket, and this is checkable rather than
asserted:

```sh
$ grep -rln '"net/http"' internal/ cmd/ | grep -v _test | sort
internal/cli/sync_push.go
internal/server/auth.go
internal/server/handlers.go
internal/server/ratelimit.go
internal/server/server.go
```

`sync_push.go` is `sync`, and the four `server/` files are `serve`. Everything else —
`backfill`, `report`, `effectiveness`, `analyze`, `status`, `check`, `doctor`, `dashboard`,
`share`, `export`, `reconcile`, `digest`, `mark`, `compact`, `clear` — has no way to reach a network.
An exec plugin is a separate program covered under [Exec
plugins](#exec-plugins--running-someone-elses-code) above; it can reach whatever its own
code reaches. The model price table is embedded at build time (`//go:embed litellm.json
retained.json`), so pricing is offline too. There is no telemetry, no analytics, and no
crash reporting anywhere in the repository.

That grep finds code that opens a socket itself, not programs assaio runs. The binary executes
`git` (read-only subcommands on a local repository, for `evidence` and `survival`), `gh` (for
`evidence --github` only), the desktop's file opener for `share`, and the plugins you declare. In a partial clone, git would fetch a
missing object from the remote with your credentials; every git call runs with
`GIT_NO_LAZY_FETCH=1`, so that read fails instead (git 2.44 and later honor it; an older git may
still fetch). Of the programs assaio runs for its own commands, `gh` is the one meant to reach a
network: it sends the two fixed repository queries to GitHub as you
([ADR 0020](adr/0020-correlation-privacy.md), [ADR 0022](adr/0022-pull-requests-through-gh.md),
[ADR 0024](adr/0024-bounded-github-history.md)).

### What crosses the machine boundary, and under whose control

| Path | Trigger | Destination | Carries | Redaction |
|---|---|---|---|---|
| `sync` | you run it | a server **you** operate | Sync v2's allowlisted records include tool, session id, timestamp, model, token counts (including the portion of cache writes with a 1-hour lifetime), cache-miss reason (a vendor category), dedupe key, **project**, **subpath**, entrypoint, granularity, activity counts, **skill**, **agent**, plus a client-keyed member digest | `GitBranch`, cleartext `Member`, the repository key and the project-conflict flag are absent. Project, subpath and other allowed names travel as stored |
| `serve` | you run it | whoever holds a token | the aggregated Assay dashboard | member and project pseudonymized (`anonymize = true`, not overridable over HTTP); `report --identify` against the store exposes its stored member value, a legacy name or v2 digest |
| metric plugin | declared in config | a local subprocess you chose | stored aggregates: projects, models, member pseudonyms, token/line counts — only the sections, columns and rows the plugin declares, and only those your `needs:` veto allows | none beyond member pseudonyms — this is a local program you trusted by declaring it |
| rule plugin | declared in config | a local subprocess you chose | verdicts only, `Bars` stripped | structural |
| `share` | you run it | a file you then post | figures quoted from `analyze`, tools, models, counts | structural; no name can be rendered |
| `dashboard` | you run it | a file you then share | verdicts, figures, a project drill-down | project names pseudonymized by default; `--no-anonymize` opts out |
| `export` | you run it | standard output or a file on this machine. Nothing is sent | one store's usage and session records for the window, steps only with `--steps`, and a manifest. Records include session ids, timestamps, models, counts, cost estimates, the source's own start name on a usage line, a start class on a session line, and project, skill and sub-agent names | project, skill and sub-agent names are pseudonymized unless `privacy.anonymize` is false. Session ids, model names, timestamps and start names appear as stored, so even a pseudonymized file is not anonymous. Branches, paths, session labels, repository keys, git addresses and sub-agent ids are never included. `export` refuses a store with team member rows |
| `evidence --github` | you run it | GitHub (or your Enterprise host), through your own `gh`, as you | two fixed repository queries: the repository's owner and name and a page cursor | nothing from the store is sent; bounded PR/review/check/suite/run observations are printed locally and never stored or synced; the caller can save explicit output |

Two rows deserve emphasis because they are easy to read the other way round:

- **`sync` sends real project, subpath, skill and sub-agent names.** Pseudonymization
  on the team server is applied when a figure is *rendered* (`dashboard.Build(..., anonymize
  = true, ...)`), not when a record is stored. That is consistent with
  [`PRIVACY.md`](../PRIVACY.md) — "you run the server on your own infrastructure and control
  what reaches it" — and it is the thing to know before pointing `sync` at a host you do not
  control. A session id can join to an account wherever the tool's own telemetry records both.
  Project, subpath and timing may also join to a repository's delivery records. The keyed
  member digest does not prevent those joins.
- **Member identity has two pseudonymization boundaries.** `sync` sends a client-keyed
  `member-v2-` digest, using `--member` only as local input; `report` applies another stable
  pseudonym in table, JSON and CSV. `report --identify` bypasses the report layer and exposes
  the stored member value. That is a digest for migrated v2 rows, but a legacy store may still
  hold a name. Neither layer makes session ids or project names anonymous.

### Deletion and retention

Everything is local and self-contained. Deletion needs no request to file and no third party
 to ask. `clear` sets the scope. `clear --all` also rewrites the file to remove the deleted
bytes and return the space. After any other scope that deletes something, `clear` tells you
to run `compact` to do both. Deleting the database file removes everything at once.

If another process is reading the store during the rewrite, for example a running `export`,
the rewrite cannot finish. `clear --all` exits non-zero and says the records are deleted but
their bytes remain in the file until `assaio-agent compact` succeeds. `compact` fails for the
same reason until the reader finishes. Ingest prunes the step timeline to `trace.horizon_days`
(30 by default). Part 3 runs the procedure.

One retention fact points the other way and `doctor` states it: Claude Code deletes its own
transcripts after 30 days by default, so a store older than that holds history the source no
longer has. A `clear` on those days is irreversible by any means, including a re-import.

## 3. The deletion test

The deletion procedure uses `clear` and `compact`. The steps are written out below,
along with the transcript of a real run on 2026-12-24.

**Run it on a throwaway store.** `clear` has no `--db` flag and always opens
`paths.DBPath()`, so the only way to point it somewhere safe is to redirect the data
directory for the whole shell:

```sh
export XDG_DATA_HOME="$(mktemp -d)"     # the store clear will open
export XDG_CONFIG_HOME="$(mktemp -d)"   # so the config below is the only one in effect
FIXTURES="$(mktemp -d)"
DB="$XDG_DATA_HOME/assaio/assaio.db"
```

Use the repository's own parser fixture to seed the store without real data. Make 300 copies
of `internal/parser/claude/testdata/session.jsonl` with distinct session, line and agent ids
so the store keeps each copy as a separate session without deduplicating them. Create an empty
throwaway git repository named `deletion-test-repo` and set it as the working directory in
every copy. The name appears nowhere else, so a byte search for it in the store file shows
whether anything of the repository remains. Set up the fixtures and config as follows:

```sh
mkdir -p "$FIXTURES/claude" "$FIXTURES/none"
CHECKOUT="$(mktemp -d)/deletion-test-repo"
git init -q "$CHECKOUT"
i=1
while [ "$i" -le 300 ]; do
  mkdir -p "$FIXTURES/claude/project-$i"
  sed -e "s/\"uuid\":\"/\"uuid\":\"$i-/g" \
      -e "s/\"sessionId\":\"/\"sessionId\":\"$i-/g" \
      -e "s/\"agentId\":\"/\"agentId\":\"$i-/g" \
      -e "s|\"cwd\":\"[^\"]*\"|\"cwd\":\"$CHECKOUT\"|g" \
      internal/parser/claude/testdata/session.jsonl \
      > "$FIXTURES/claude/project-$i/session.jsonl"
  i=$((i + 1))
done

mkdir -p "$XDG_CONFIG_HOME/assaio"
cat > "$XDG_CONFIG_HOME/assaio/config.yaml" <<YAML
sources:
  claude: ["$FIXTURES/claude"]
  codex: ["$FIXTURES/none"]
  gemini: ["$FIXTURES/none"]
  cline: ["$FIXTURES/none"]
  copilot: ["$FIXTURES/none"]
  agy: ["$FIXTURES/none"]
trace:
  horizon_days: 0
YAML
```

Every source is overridden, including the five with no fixtures: `paths.Resolve` replaces
the built-in roots rather than merging with them, so this is what keeps `backfill` from
reading the real home directory. `horizon_days: 0` keeps the step timeline unpruned, so the
deletion has to reach it too.

### Seed, and confirm what is there

```
$ assaio-agent backfill
claude-code   files=300  records=1500  inserted=1500  steps=1507
codex         files=0  records=0  inserted=0
gemini-cli    files=0  records=0  inserted=0
copilot-cli   files=0  records=0  inserted=0
cline         files=0  records=0  inserted=0
agy           files=0  records=0  inserted=0

$ assaio-agent doctor --db "$DB" 2>&1 | grep -E "^(store|size|timeline):"
store:        ok, 1500 record(s) at /var/folders/.../assaio/assaio.db
size:         872.0 KB
timeline:     1.5K step(s) · 2026-07-01 → 2026-07-01

$ assaio-agent report --db "$DB" --since 3650d
+------------+---------------+---------------------------+---------+--------+---------+---------+--------+--------+
| DAY        | TOOL          | MODEL                     |      IN |    OUT | CACHE R | CACHE W | CACHE% | COST $ |
+------------+---------------+---------------------------+---------+--------+---------+---------+--------+--------+
| 2026-07-01 | claude-code   | claude-haiku-4-5          |   3,000 |  6,000 |       0 |       0 |    0.0 |  0.033 |
| 2026-07-01 | claude-code ‡ | claude-haiku-4-5-20251001 | 150,000 |  9,000 |       0 |       0 |    0.0 |   0.20 |
| 2026-07-01 | claude-code   | claude-opus-4-5           | 135,000 | 96,000 | 810,000 |  15,000 |   85.7 |   3.61 |
+------------+---------------+---------------------------+---------+--------+---------+---------+--------+--------+
|            |               |                           |         |        |         |         |  TOTAL |   3.84 |
+------------+---------------+---------------------------+---------+--------+---------+---------+--------+--------+
```

A session label is added too, because the deletion contract is as much about what survives
as about what goes:

```
$ assaio-agent mark --last --db "$DB" --task refactor --outcome done --difficulty medium
marked 1-s1 · deletion-test-repo · 2026-07-01 12:03
  task=refactor outcome=done difficulty=medium

$ wc -c < "$DB"
  892928

$ grep -a -o deletion-test-repo "$DB" | wc -l
    3155
```

### Delete

```
$ assaio-agent clear --all --yes
clearing /var/folders/.../assaio/assaio.db (1,500 records)
oldest record in scope: 2026-07-01 -- history older than the transcripts still on disk is gone for good once deleted
kept 1 session label(s) -- no re-import can rebuild them; use --labels to delete them too
deleted 1500 record(s)
the next 'assaio-agent backfill' re-reads the transcripts still on disk; records whose transcripts are gone do not come back
```

`clear` prints the store path and record count before deleting anything. That is why it has
no `--db` flag. The transcript above shows only the run with `--yes`. Without `--yes`, `clear`
prints only the first three output lines, with "would clear" in place of "clearing". They give
the store path and record count, the oldest record in scope and the number of labels kept.
It then prints the error "refusing to delete without --yes" and exits with status 1 without
deleting anything. The run without `--yes` came first on the same store. The file's checksum
was the same before and after that run.

### Verify absent

```
$ assaio-agent doctor --db "$DB" 2>&1 | grep -E "^(store|size|timeline):"
store:        ok, 0 record(s) at /var/folders/.../assaio/assaio.db
size:         116.0 KB

$ assaio-agent report --db "$DB" --since 3650d
No usage found. This store has no usage records.

$ assaio-agent mark --list --db "$DB" --since 3650d
No sessions in this window. This store has no usage records.

$ wc -c < "$DB"
  118784

$ grep -a -o deletion-test-repo "$DB" | wc -l
       0
```

The store holds 0 records. The **`timeline:` line is absent**. `doctor` prints it only when
the store holds steps, so all 1,507 steps went with the records. The file shrank from
892,928 to 118,784 bytes without `compact` because `clear --all` rewrites it after deletion.
A byte search of the file found 0 matches for `deletion-test-repo`, down from 3,155 before
deletion. SQLite can leave deleted bytes in the file after a `DELETE`, so an empty query
result alone cannot show that the name is gone. The byte search does. The remaining 116.0 KB
hold the schema, its indexes, nearly empty bookkeeping tables and the one kept label.

### What a narrower scope leaves in the file and what `compact` removes

Refill the store with `backfill`, then run `clear` with `--tool claude-code`. Search the
file before and after `compact` for the model name `claude-opus-4-5`, which appears only
in the deleted rows.

```
$ assaio-agent backfill 2>&1 | head -1
claude-code   files=300  records=1500  inserted=1500  steps=1507

$ assaio-agent clear --tool claude-code --yes
clearing /var/folders/.../assaio/assaio.db (1,500 records)
oldest record in scope: 2026-07-01 -- history older than the transcripts still on disk is gone for good once deleted
kept 1 session label(s) -- no re-import can rebuild them; use --labels to delete them too
deleted 1500 record(s)
the next 'assaio-agent backfill' re-reads the transcripts still on disk; records whose transcripts are gone do not come back
the deleted data is still in the store file (752.0 KB in unused pages across the whole file) — 'assaio-agent compact' rewrites the file without it

$ wc -c < "$DB"
  888832

$ grep -a -o claude-opus-4-5 "$DB" | wc -l
    1628

$ assaio-agent compact --db "$DB"
store: 868.0 KB -> 116.0 KB (reclaimed 752.0 KB)

$ wc -c < "$DB"
  118784

$ grep -a -o claude-opus-4-5 "$DB" | wc -l
       0

$ grep -a -o deletion-test-repo "$DB" | wc -l
       3
```

After `clear --tool claude-code` the store holds 0 records, but the file is still 888,832
bytes and contains the model name 1,628 times. The last line of `clear` says the deleted data
is still in the store file, reports 752.0 KB in unused pages and names `compact`. After
`compact` the file is 118,784 bytes and the search finds 0 matches. `deletion-test-repo`
is still in the file because `--tool` keeps the `repository` table's rows. Only `--all`
removes them.

`compact` needs temporary disk space roughly twice the size of what the store still holds.
That is why a narrower `clear` does not run it automatically. After `--all` the store is
nearly empty, so the rewrite needs very little temporary space.

### The part `--all` deliberately does not delete

```
$ assaio-agent clear --labels --yes
clearing /var/folders/.../assaio/assaio.db (0 records)
--labels with no other scope: deleting all 1 session label(s); no re-import can rebuild them
deleted 1 session label(s)
the deleted data is still in the store file — 'assaio-agent compact' rewrites the file without it

$ grep -a -o 1-s1 "$DB" | wc -l
       2

$ assaio-agent compact --db "$DB"
store: 116.0 KB after rewrite, no space reclaimed

$ grep -a -o 1-s1 "$DB" | wc -l
       0
```

The label survived `clear --all`, as the command said it would. Deleting it takes a separate
flag and a separate decision because nothing can rebuild a label you typed.

After `clear --labels` a search still finds the label's session id, `1-s1`, in the file. `clear`
says the deleted data is still in the store file and names `compact`. It gives no size because
no whole page came free. `compact` reports that it rewrote the file and reclaimed no space.
The file stayed the same size, but the search finds no `1-s1` after the rewrite.

### What this establishes

- A scoped deletion removes usage records **and** the step timeline in the same scope.
- `report`, `doctor` and `mark --list` can no longer see the deleted data.
- `clear --all` rewrites the file to remove the deleted bytes and return the space. Any
  other scope leaves both in the file until `compact` runs.
- After `clear --all` a byte search found no trace of the deleted repository's name in
  the file, without a separate `compact`.
- In a repeat run with another process holding the store open for reading, `clear --all`
  exited with status 1 and said the bytes would remain until `compact` succeeded. The file
  still held the repository name. `compact` failed for the same reason while the reader
  was open. After the reader closed, `compact` succeeded and the name was gone.
- Every scope except `--labels` keeps session labels, and `clear` says how many it kept.
- Deleting the database file removes everything at once and needs no command at all.

Re-run this whenever `clear`, `compact`, the schema, or the retention rules change. The
procedure is the test; the numbers above are one run of it.
