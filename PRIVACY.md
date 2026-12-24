# Privacy

`assaio-agent` is designed to be safe to run on a work machine. This document states
exactly what it reads, what it stores, and what it does not retain. If anything here is
inaccurate, that is a bug — please report it.

## What it reads

The agent reads local session logs written by AI coding tools:

- **Claude Code** — `~/.claude/projects/**/*.jsonl` by default, or `projects/**/*.jsonl`
  under `CLAUDE_CONFIG_DIR` when set
- **OpenAI Codex CLI** — `~/.codex/sessions/**` and `~/.codex/archived_sessions/**`
- **Gemini CLI** — `~/.gemini/tmp/<hash>/chats/session-*.jsonl`
- **GitHub Copilot CLI** — `~/.copilot/session-state/*/events.jsonl` (honors `COPILOT_HOME`)
- **Cline** — the extension's global storage (`saoudrizwan.claude-dev`) under VS Code, VS Code
  Insiders, VSCodium and Cursor, and `~/.cline/data/tasks`
- **Antigravity CLI** — `~/.gemini/antigravity-cli/brain/<id>/.system_generated/logs/transcript.jsonl`
  (`~/.gemini` is shared with Gemini CLI, and the two are read as separate sources). It extracts
  nothing this document does not already list — session ID, timestamp, tool-call and edit counts,
  the five tool-call purpose counts — and **less than every other source**: its format records no
  working directory, so nothing walks up to a repository root and neither a project nor a subpath
  is stored for it, and it carries no token counter at all. The sibling `transcript_full.jsonl`,
  which holds the same entries with more prompt text and no additional accounting, is not read.

It reads these files; it never modifies or deletes them.

The agent also reads two files that are **not** session logs for one number each. It stores
neither file.

- `/Library/Application Support/ClaudeCode/managed-settings.json` on macOS, or
  `/etc/claude-code/managed-settings.json` on Linux — the machine-wide managed policy.
- `~/.claude/settings.json` — your own Claude Code settings, or `settings.json` under
  `CLAUDE_CONFIG_DIR` when set.

`assaio-agent doctor` takes `cleanupPeriodDays` from the first file in that order that sets it.
It decodes nothing else in either file. It prints the value and never stores it. The value says
how long Claude Code keeps its transcripts, which limits how far back a report can reach.
`doctor` checks retention for the machine, so it skips each project's own `.claude/settings.json`.

`doctor` and `init` also look in your home directory for `.claude` or `.claude-*` directories
whose `projects` directory falls outside the configured roots. They check only that the directory
exists and whether it is the same directory as one already read. They open no files inside it.
They print the paths so you can add them under `sources.claude` and store nothing about them.

If you configure exec plugins (`plugins:` in `config.yaml`), each one is a program you
chose that runs as a subprocess with your user privileges and reads whatever its own
code reads. Plugins are explicit opt-in from your config file only — `assaio` never
downloads plugins, never scans `PATH` for them, and never auto-discovers them. A
plugin's output is validated at the boundary before storage, is stored under a
`plugin:<name>` label, and is limited to the same usage-accounting fields listed below.

Metric plugins (`metrics:` in `config.yaml`) follow the same opt-in rules with one
difference in direction: `assaio` **sends** each one your stored usage aggregates on
stdin — project names, model names, member pseudonyms, and token/line counts, exactly
the fields listed below, never prompt, response, or repository content (none is stored) — so
it can compute its metric. That data goes only to the local program you configured;
know what a metric plugin does with it before declaring one.

What is sent is a **projection**, not the whole window: the plugin answers `describe` with the
sections it reads, optionally narrowed to named columns and matching rows, and receives exactly
that — a metric computing a token share is never handed the step timeline. Your `needs:` key in
the `metrics:` entry is a **veto** over that declaration, never its source: naming fewer
capabilities than the plugin asked for withholds the rest and says so in the envelope's
`withheld` field, and naming more grants nothing. Omitting the key sends what the plugin
declared. The fields listed below remain the ceiling on what any declaration can reach.

Rule plugins (`rules:` in `config.yaml`) are opt-in the same way and receive strictly
less: only the validator verdicts — titles, verdict labels, figures, caveats, and
takeaways — never usage rows, sessions, or prices. The ranked bar lists are **stripped
before the plugin is called**, because those are where project, skill, and sub-agent names
appear and a rule gates on a verdict, not on which repository produced it.
They run in `assaio-agent check` and can only emit alerts back.

## What it extracts

From each session log, the parsers extract only usage accounting fields:

- token counts (input, output, cache-read, cache-write, reasoning). Only Claude Code reports
  how many cache-write tokens bought a 1-hour cache lifetime. `cache_write_1h` stores that
  portion of cache-write and adds nothing to the total.
- model name
- timestamp
- session ID
- project — the basename of the session's **git repository root** (e.g. `webapp`),
  never the full path. At ingest, `assaio` walks up from the session's working
  directory to the nearest `.git` and keeps only that root directory's last path
  segment, so a monorepo's subdirectories (`apps/mobile`, `apps/web`, a worktree
  checkout, …) roll up into one project instead of fragmenting by leaf directory name.
  The full working-directory path is read only transiently to do that walk — it is
  never written to the store. If two transcripts assign the same completed sub-agent
  aggregate to different projects, neither name is retained for that record.
- repository — which repository root the record came from, as an opaque local key: an
  HMAC of the root's path, keyed by a random salt kept in the same database. It is stored
  once per repository in a `repository` table, and records point at it by number. It is set
  only when the working directory still existed and a `.git` was found; a worktree shares
  its main checkout's key. It exists so two repositories with one name are never counted as
  one project. It is never exported, synced, shared, sent to a plugin or printed —
  `assaio-agent repos` tells you which name a directory's usage is stored under when you
  name the directory. Unlike the step `target` below, it has to be a hash, because the same
  repository must be recognised in every later session; and because the salt sits in the
  same file, anyone holding the database can test whether a guessed path was one of your
  repositories. That is the exposure `ingest_file` (below) already has.
- subpath — the working directory's path **relative to the project's repository root**
  (e.g. `apps/mobile`), or empty when the session ran at the root. Always relative:
  never an absolute path, never the home directory.
- git branch name, when the log records it
- entrypoint label — how the source says the tool was invoked (e.g. `cli`). `assaio` stores,
  exports and syncs it as written. `report --by entrypoint` and the entrypoint column in
  `report` JSON and CSV print it as written. `analyze`, `status` and the dashboard print a
  value this build does not recognize only if it has at most 32 characters, all letters,
  digits, hyphens, underscores or dots. They name at most five such values and count the rest.
  The `share` card never prints a recorded value.
- granularity — whether a record is a single turn or a session-level aggregate
- AI line counts — lines added and removed, derived from the `+`/`-` markers of diff hunks
  or the line boundaries in a tool-recorded created or deleted file body. That content is
  read only to count lines and is never stored.
- edit and tool-call counts — how many file-editing tool calls (Edit/Write/…) and how
  many tool calls in total a turn made
- rejection counts — how many tool proposals the human declined
- sub-agent usage — a completed sub-agent's own token counts and its added/removed line
  counts, recorded as its own usage record
- compaction counts — how many times a session's context overflowed and got
  auto-summarized: a context-strain signal, not a content record
- rework line counts — a proxy for "AI wrote code that didn't stick," computed (for both
  Claude Code and Codex now) by matching, within one transcript, a later edit's removed
  lines against lines the AI itself added earlier **to that same file**. The file path is
  read only transiently, in memory, to group edits by file while parsing that one
  transcript, and is discarded the moment parsing finishes — **never stored.** Only the
  resulting numeric count is kept, same as every other field on this list.
- tool-call purpose counts — the same turn's tool calls split into how many read, searched,
  ran a command, wrote, or did something else. The tool's **name** is matched against a
  fixed allowlist while parsing and then dropped: only the five counts are stored, never the
  name, its arguments, or its output.
- tool error counts — how many of a turn's tool calls came back an error
- a sub-agent flag — whether the turn ran inside a sub-agent (`1` or `0`), read from the
  log's own marker
- `tool` — which AI coding tool the record came from (e.g. `claude-code`), or `plugin:<name>`
  for a parser plugin you configured
- `project_conflict` — `1` when two reads of the same completed sub-agent aggregate named
  different projects, `0` otherwise
- `dedupe_key` — a key that prevents the same record from being stored twice. Built-in parsers
  use identifiers from the log: a response or line id, a session or conversation id paired with
  a position or model name, or a sub-agent id. Codex and Gemini also use a short checksum of
  the file's first line. A parser plugin supplies its own key.
- `member` — empty on a personal machine and filled only in a team server's store
- `id` — a row number the database assigns

Three additional fields are **tool-assigned text labels**:

- skill — the skill the tool itself attributed the turn to (e.g. `code-review`)
- sub-agent type — the kind of sub-agent the turn ran as (e.g. `general-purpose`)
- `cache_miss_reason` — the reason Claude Code gives for a prompt-cache miss (e.g.
  `messages_changed` or `tools_changed`). The parser keeps only labels of at most 64
  characters made up of lowercase letters, digits and underscores.

The tool assigns the skill and sub-agent type so a report can say where the spend went.
Neither comes from your prompt, but people choose these names. Shared reports treat them like
project names. `--anonymize`, the default for the published dashboard, replaces them with stable
pseudonyms. The team server always pseudonymizes them. The cache-miss reason is a vendor
category and is never pseudonymized.

That is the complete list of what one usage record holds. The record combines identifiers and
metadata with numeric counts of how much AI produced, how efficiently and with how much friction.
No field carries prompt text, model output or code content. A diff line contributes a `+1` or a
`-1`, and a created or deleted file contributes its line count. The parser then discards the
content. "The step timeline" directly below describes the step records. For session labels see
"What you add yourself" and for the other tables see "Where your data lives".

### The step timeline

Beside the per-turn records, `assaio` stores a session's **sequence**, one row per step.
Each row holds the tool, session id, timestamp, position in the sequence, model, token cost
and a dedupe key built from log identifiers. It also holds the id of the sub-agent whose
sequence it belongs to, empty for the main transcript. The tool writes that id and it can
include a name somebody chose. The step kind comes from a closed list (assistant turn, read, search,
command, edit, other, compaction). The outcome is ok, error, denied, truncated, or empty when
the log did not say how the step ended.

`assaio` reads a sequence from Claude Code since v0.20.0 and Codex CLI since v0.26.0. It reads
no sequence from GitHub Copilot CLI, Antigravity CLI, Gemini CLI or Cline. It stores no sequence
for those four, even an empty one. Codex adds no fields to this list. It records an outcome
only for a file edit, and only a patched file gives a step the integer described next.

One field there deserves its own paragraph, because it is the only one that stands for a file:

- **target** — an **integer** assigned in first-seen order within a single sequence, and
  nothing else. Not comparable across sequences: `3` in a session's main transcript and `3` in
  one of its sub-agents are unrelated. It exists so a sequence can show that the same thing was touched nine times.
  It is deliberately **not** a hash of the path: a hash is reversible by anyone holding the
  repository, because file paths carry almost no entropy. The path is read in memory while
  parsing one transcript, used to decide which integer to reuse, and discarded — the same
  discipline the rework counts already follow. `3` is not recoverable to a file name by
  anyone, including you.

  Since v0.21.0 the integer is read from the **call's own arguments** rather than from its
  result, which widens *which* steps carry one -- a read, and an edit that failed, now do -- and
  changes nothing about what is stored: still an integer, still per sequence, still no path. A
  path named relatively is resolved against the session's working directory before the integer is
  chosen, so one file cannot hold two of them; a relative path with no working directory to
  resolve it against is left unnumbered rather than guessed at.

How much of this history is kept is capped by `trace.horizon_days` (30 by default; `0` keeps
everything). `assaio-agent clear` erases the timeline under exactly the same scope as the
records it erases.

## What you add yourself

One thing in the store is not read from a log at all: the labels you attach with
`assaio-agent mark`. Session logs record what a tool did, never what the work was *for*, and
that intent cannot be recovered by reading prompts — which are never collected anyway.

A label is three **closed vocabularies**, and nothing else:

- task class — `bugfix`, `feature`, `test`, `refactor`, `docs`, `research`, `review`, `other`
- outcome — `done`, `partial`, `abandoned`
- difficulty — `low`, `medium`, `high`

There is **no free-text field**. A value outside its vocabulary is rejected, so the table is
free of content by construction: there is nowhere to put a branch name, a ticket title, a
commit message, or a prompt. Deliberately absent, too, is any issue or branch reference —
see [ADR 0006](docs/adr/0006-session-annotations.md) for why that belongs to attribution
work rather than here.

Labels are **local**. `sync` sends usage records; it does not send labels, and no other path
does either. They are also the only data in the store that no re-import can rebuild, so
`clear --all`, `clear --older-than` and `clear --tool` leave them alone and report how many
they kept — only `clear --labels` deletes them.

Labeling is optional and stays optional: an unlabeled session is counted in full by every
metric, a report grouped by a label always shows the `unlabeled` group rather than hiding
it, and nothing in `assaio` scores how much you label.

## A vendor export you point it at

`assaio-agent reconcile <file>` reads one more thing, and only when you name it on the
command line: a billing or usage export you downloaded yourself. It is read, never written
and never stored — the comparison happens in memory and only its result is printed. No
credential is asked for and no network call is made to fetch it; getting the file out of a
vendor console is your step, deliberately, so the tool never holds an API key that could
pull your account data.

## Local repository evidence

`assaio-agent evidence --repo <path>` and `assaio-agent survival --repo <path>` read a local
git repository only when invoked. For each commit reachable from `HEAD` in the window, both
read `git log` and keep an observation in memory. It holds the hash, commit time (when it reached
its branch), author time (when it was written) and only the count of parent hashes. Both sum the
added and removed line counts per file and use log paths only to count changed files and get the
test/source/docs/config/generated/other split. They drop the subject after checking for git's
generated revert prefix. The observation holds those counts, the split, the revert flag and whether
GitHub.com's own identity committed it. Git matches the committer and returns only hashes.

Only `evidence` reads the address git resolves for `user.email` in this clone. It reads no other
identity key, including `user.name`. It holds the address in memory and passes it to local
`git log` as an author filter. Git compares author addresses and returns only hashes. `evidence`
receives no commit's author or committer name or address. `--no-identity` skips the read and
comparison. With no address set there is nothing to compare. Anyone who can list your processes
can see the address in git's arguments while it runs. Even with `--github`, `evidence` never
stores, prints, exports, syncs or sends the address or includes it in an error message.

`evidence` prints the basis for the comparison and labels each candidate and alternative.
Candidates are `configured` or `unknown`. A commit GitHub landed under another address stays a
candidate as `unknown`. Commits labelled `other` are alternatives only. `evidence` counts commits
GitHub landed under another address and sessions with only `other` commits in reach. It gives
no totals per address.

Only `survival` lists the paths changed in the window and holds them in memory to run `git blame`
on each at `HEAD`. Git reads the file but returns no line of it. For each run of lines, `survival`
receives the commit hash, two line numbers and a line count. For each commit it also receives the
author and committer names, e-mails, times and time zones, the subject, the previous commit's hash
and the file name. It keeps only line counts per commit hash for the tally and discards the rest.
It prints only counts, a rate, commit ages, the category split and the project name. It prints no
commit hash, person's name, e-mail, path or line.

Observations exclude branch names, diffs and file bodies. Neither command prints paths or subjects.
Both recompute results in memory on every run. Neither stores observations, derived session→commit
results, line counts per commit, subjects, paths, names, e-mails or file content in SQLite or
elsewhere. Neither sends anything read from git. With `--github`, `evidence` asks GitHub through
your own `gh`. The request names the repository and never a commit. See the `--github` section.

`evidence` combines those observations with the local store's session id, tool, project
name, the repository the session's rows resolved to (read as a local number and never printed)
and first/last timestamps. Its text and JSON output include the project name — empty when no
stored usage resolved to the repository — the session id and the commit hash for local
inspection, plus method, confidence, provenance, ambiguity, alternatives and coverage. It has no `--db`, refuses member-bearing team rows and
has no member, person, score or rank field. It is not a shareable artifact and is not intended
for evaluating people. Prompt text, model responses, code, diffs, commit messages and branch
names never enter its result.

### `evidence --github`

Only with `--github`, `evidence` runs your own GitHub CLI (`gh`) in the repository. `gh repo view`
names the repository and its host. Two fixed GraphQL queries walk PRs independently, ordered by
last update, newest first. The base walk reads 50 PRs per page for at most 20 pages; the historical
walk reads 5 PRs per page for at most 20 pages. Each walk can additionally re-read at most 20 pages
from the top. `--since` bounds the update-time walk, not every event's occurrence time. Each API
call has a 60-second timeout and an 8 MiB response cap. Source errors fail the document; no
resource-limit partial result is accepted.

The base read includes each PR's id, number, state, update and merge times, merge commit hash and
parent count, and first 100 listed commit hashes with their total. It reads at most the last 100
reviews' opaque ids, closed states, reviewed commit hashes and submitted or updated times.
Actual submission times are retained separately from an observation's occurrence-time fallback.
It also reads the latest head's check rollup and at most the last 100 check-run or commit-status
contexts' opaque ids, closed states or conclusions and times, with total and listed counts.

In the same base query, each PR adds the last 100 `REVIEW_DISMISSED_EVENT` timeline items.
The exact event allowlist is `__typename`, `id`, `createdAt`, `previousReviewState` and nullable
`review { id submittedAt commit { oid } }`. Coverage reads `totalCount` (all timeline events),
`filteredCount` (selected dismissals), `pageCount` (source-reported slice count) and
`pageInfo.hasPreviousPage` (selected truncation); `listed` counts actual retained nodes locally.
Missing coverage stays null/unavailable, while independently validated raw events can still appear.
Actual dismissal `createdAt` is required with no fallback. Events share the invocation
`ObservedAt`; a null review leaves its id, reviewed hash and submission time absent.
No author, actor, reviewer, `dismissalMessage`, title, body, content or person field is selected.
Raw `scm.review.dismissed` observations describe PR outcomes, leave current review snapshots and
matching unchanged, and add no rate or count-derived metric. They remain in memory for one local
command, outside SQLite, sync, dashboards, share and plugins
([ADR 0025](docs/adr/0025-bounded-review-dismissals.md)).

The separate historical read covers the first 100 currently listed commits, the last 10 check
suites per commit and the last 5 check runs per suite with check type ALL. It reads content-free
identifiers, commit hashes, closed status/conclusion fields, source timestamps and connection
counts. Both walks share one invocation `ObservedAt`; their read-back windows and PR counts remain separate. Null connections,
counts or nodes mean unavailable; an explicit empty connection with total zero means known empty.

Neither query reads reviewer, author, title, body, comment, check or workflow name, branch or
output. Requests name the repository and a page cursor, never a commit, session or anything from
the store. `gh` holds your credentials; assaio reads, passes and stores no token. assaio then asks
local git which listed commits a `HEAD` reflog of this clone records as made here.
Connector observations and links stay in memory for one command: they are never persisted to the
store, synced, rendered on a dashboard or sent to a plugin. A caller can save the explicit
`evidence` output. The repository's owner and name appear only in a note on standard error, never
in that output. The queries run as you, so they can appear in your organization's API audit log.

## What it never retains

- Prompt text
- Model responses / generated content
- The **content** of any file, diff, or code from your project — recorded diff and file-body
  content is used transiently for line and rework counts, then discarded
- Anything in a session log beyond the usage-accounting fields above

The parsers necessarily scan each log line. They decode the documented fields plus transient
diff and file-body content needed to derive line and rework counts. Neither that content nor
message bodies are placed in a usage record or the database.

## Where your data lives

Normalized usage is stored in a single embedded SQLite database:

```
~/.local/share/assaio/assaio.db
```

The location honors `XDG_DATA_HOME`. This file never leaves your machine.

Beside the usage records, the same file holds three small bookkeeping tables. None holds
usage, and each exists only so a repeat command stays cheap and honest:

- `ingest_file` — one row per input already parsed, with its **path on your disk**, size,
  modification time and the build that read it. This is the only place `assaio` stores a
  full local path. It is never synced, exported or shown in a dashboard. A pass drops a
  missing file's row only if it searched the log root that held the file. A row under
  another root, such as a second Claude Code config directory, stays until a pass searches
  that root.
- `ingest_source` — one row per source per `backfill` run, holding only counts (files
  found, files read, records, skipped lines, records carrying no tokens) and a timestamp.
  It is what the format-drift canaries compare against, and only the newest runs per tool
  are kept.
- `digest_snapshot` — one row per `digest` run, holding the verdicts and totals that run
  reported plus the build that parsed them, so the next digest can say what *moved*. A few KB
  each, never usage rows, and all but the newest few are deleted whenever one is written.

You can delete all three at any time. The only costs are one slow re-parse, a reset drift
baseline and a digest with nothing to compare against.

`clear --all` empties all three, including the per-source run times and counts in
`ingest_source`. `clear --tool` drops that tool's `ingest_file` rows. `clear --older-than`
keeps `ingest_file`. Both keep `ingest_source`. Every clear of usage records empties
`digest_snapshot`, whatever the scope, so the next digest reports a first run.
`clear --labels` alone leaves the saved comparison in place.

A fourth table, `session_label`, holds the labels described under "What you add yourself" —
one row per session you marked, carrying only the three vocabulary values and a timestamp.
Unlike the three above it is **not** a cache: nothing can rebuild it, so it is the one table
`clear` never removes without being asked. Its size is bounded by how many sessions you
marked by hand (~80 bytes each), not by how much you have ingested.

Two tables hold repository identity. `repository` holds one row per repository root seen,
with its name, its key and the number shown when repositories share a name. `repository_salt`
holds the 32 random bytes used to derive the keys. Neither leaves this machine.
`clear --older-than` and `clear --tool` keep both, so each repository keeps its number.
`clear --all` empties `repository`, draws a fresh salt and rewrites the store file. No deleted
repository name or keyed hash of a path remains in the file.

`covered_subagent` holds one row per Claude Code sub-agent whose own turns are stored. It holds
the tool, the id as the tool wrote it prefixed with `agent:`, and the time of the latest turn.
Claude Code records each turn in the sub-agent's transcript and one total in the parent's.
The row keeps that total out even after Claude Code deletes the sub-agent's transcript.
Deleting the row by hand can count the same work twice. The table holds no content and is
never synced, exported or shown. `clear` removes each row under the same scope as the turns
it represents.

`usage_record_pre_response_grain` holds Claude Code records from before v0.12 that an upgrade
moved into this archive. It has the same kinds of fields as a usage record, including project,
branch and session id. It is empty in a store with no such history. No report reads it and
nothing can rebuild its rows. Only `clear --all` empties it.

`sync_protocol` holds one row with the sync format version for member rows. `schema_migration`
lists the names of schema changes applied to the file. Neither holds usage, anything from a session
log, a path on your disk or a project, person or file name from your work.

## How to delete it

```sh
# Delete all usage and rewrite the store. Keep session labels.
assaio-agent clear --all --yes

# Or delete only usage older than 90 days, then rewrite the store.
assaio-agent clear --older-than 90d --yes
assaio-agent compact
```

`clear` requires an explicit scope (`--all`, `--older-than`, `--tool` or `--labels`). Without
`--yes` it prints which store it would clear and what the scope would delete, deletes nothing
and exits non-zero. The first three scopes delete usage records and their step timelines.
They keep session labels and report how many they kept. `--labels` alone or with `--all`
deletes every label. With `--older-than` or `--tool` it deletes only the labels of sessions
removed entirely. Every clear of usage records drops the saved digest comparison, so the next
digest reports a first run.

`--all` deletes every usage record, forgets the repositories, draws a fresh salt and empties
both the archive from before v0.12 and the per-source run history. It rewrites the store file
so nothing it deleted remains in the file. Labels stay unless you also pass `--labels`.
If another process such as `export` is reading the store, the rewrite cannot finish. `clear`
exits non-zero and tells you the records are deleted but their bytes remain in the file until
`assaio-agent compact` succeeds. `compact` fails for the same reason until the reader finishes.

Any narrower scope that deletes something, including `--labels` alone, leaves readable bytes
of the deleted rows in the file. `clear` tells you to run `compact` to rewrite the file and
return the freed space to the filesystem. You can also delete the database file to remove
everything at once. Keeping the data local and self-contained makes GDPR-style deletion
straightforward to operate.

After `--all` or `--tool`, the next `backfill` re-reads the affected transcripts still on disk.
After `--older-than`, a plain `backfill` skips what it has already read. Pruned records return
if the tool appends to their transcript, if you upgrade `assaio-agent` and run `backfill`, or
if you run `backfill --full`. Records whose transcripts the tool has deleted do not return.

## Network

The core analysis commands — `backfill`, `report`, `effectiveness`, `analyze`, `status`,
`dashboard`, `share`, `reconcile`, `export`, `evidence` without `--github`, `survival` — make
**no network calls**. The model price table is embedded into the binary at build time, so every
report works fully offline. Nothing is fetched, uploaded, or phoned home.

Three **optional commands are the exception**, and only when you invoke them.
`assaio-agent sync` uploads your usage records to a team server, and `assaio-agent serve` runs
that server; both talk only to infrastructure **you** stand up and point them at (see below).
`evidence --github` is the only one that reaches a third party: your own `gh` asks
GitHub for the repository's pull requests ([what it asks](#evidence---github)). If you never run
those three, `assaio` itself never touches the network, and exec plugins (described at the top of
this file) are your own programs.

`assaio-agent share` is not an exception to this — it makes no request, and neither does the
page it writes. After writing the file it can ask your desktop to open it (`open`, `xdg-open`,
`rundll32`), which launches your browser; `--no-open` writes the file and stops.

## Sharing a dashboard, and sharing an assay

`assaio` writes two shareable artifacts, and their guarantees differ. Read this section before
generalizing from one to the other.

`assaio-agent dashboard` writes a single self-contained HTML file — all styling is inline,
with no external fonts, scripts, or requests, so it renders offline and phones nowhere.
Because that file is meant to be shared, it **pseudonymizes project names by default**
(a stable `project-xxxx` label); pass `--no-anonymize` to keep real names. The interactive
CLI tables always show real *project* names — the setting governs only the shareable export.
Member names are stricter and not governed by it: `report` renders a pseudonym in every format,
and `--identify` exposes the stored member value: a legacy name or a keyed v2 digest (see below).

`assaio-agent share` is the artifact built *for* publication, and its redaction is
**structural rather than a flag** — there is no `--no-anonymize` equivalent, because no field
it renders can hold a repository, member, path, branch, skill or sub-agent name. Repositories
appear only as a count, labelled *never named*; an out-of-tree parser's tool label collapses to
`a plugin source`, since that name comes from your own config rather than from a vendor. Tools
and models **are** named, deliberately: which coding agent and which model ran is a fact about a
vendor, not about you. The preview page is self-contained — inline CSS, one inline script, no
external font, image or request — and the PNG, MP4 or WebM it offers are produced in your own
browser from a canvas and saved by your own download. Nothing is transmitted at any point.

Since v0.28.0 the card also carries a week-over-week block, and its note is dated. It names the
two UTC week ranges compared and, where a direction is stated, the two volume sums behind it.
Where none is stated, it gives the reason in the words every surface uses, and some of those
reasons carry a date from your own machine: the day your store's history begins, or the day a
source was last read. It also says how many sources the sums leave out and what share of the
volume they held. None of that is a name and none of it is a path, but all of it describes your
store rather than a vendor — and it is on the image, so read the note before you post it.

### `assaio-agent export`

`assaio-agent export` writes records for another program. It is separate from the two shareable
artifacts above and offers less protection than `share`. It writes one NDJSON document
(`assaio.snapshot/v1`) for the selected window (default 30 days) to standard output or to a
file with `--output`. Nothing is sent. You decide what to do with the file. Each file covers
one store's activity. The command refuses stores with team member rows. Combining files from
several machines into a per-person table is unsupported.

- **Manifest** — the first line gives the schema id, scope (one store), build, time written,
  window, record grain and how a later snapshot replaces an earlier one. It gives the price
  table's snapshot date, model count and number of models kept at their last list price. It
  identifies costs as API-equivalent estimates and states the measurement layer of each count
  and each figure on a usage, session or step line. For each source it gives the tier, the
  signals it answers and the last ingest run's time, files found, files read, records, skipped
  lines and zero-token records. It counts usage records, sessions, steps, unpriced records and
  their tokens, records with no token counter, records from sources that record no lines and
  records by repository status. It says whether steps are included and how far back the store
  holds them.
- **Usage** — one line per usage record gives a digest of the store's dedupe key, timestamp,
  tool, model, whether the record covers a turn or a session, the source's own name for how the
  run started, session id, whether it ran in a sub-agent, project name, repository status and
  number. Token counts cover input, output, cache read, cache write, the 1-hour portion of cache
  write and reasoning. Activity counts cover lines added and removed, edits, tool calls in total
  and by purpose (read, search, command, write or other), tool errors, rejections, compactions
  and rework lines. Labels give the skill, sub-agent type and cache-miss reason. The cost gives
  the API-equivalent estimate in US dollars, whether the record was priced, the price-table entry
  used and whether the price is the last list price of a model the table no longer publishes.
  For an unpriced record, the estimate and the entry are `null`. The state is always "current".
- **Session** — one line per session gives the session id, tool, a start class (terminal,
  scripted, unrecognized, mixed or startless) in place of the source's start name, a
  representative model, project name, repository status and number, first and last timestamps,
  turns, active minutes, output tokens, peak context tokens, edits and compactions.
- **Step** — only `--steps` adds a line per stored step with the session id, sequence number
  within the session, position, timestamp, kind, outcome and target integer.

Every line starts with its type (manifest, usage, session or step). Repository status is resolved,
unresolved or ambiguous. A resolved repository's number is valid only within that document.
A field is `null` when the source does not record it.

Project, skill and sub-agent names are pseudonyms unless `privacy.anonymize` is false. Session
ids, model names, timestamps and the source's start names pass through unchanged. Even a
pseudonymized file can be joined to other data with the same session ids, so it is not anonymous.
The file never includes git branches, directory paths (including the subpath), session labels,
the repository key, a git identity or address, the sub-agent id or the store's own dedupe key.

## Telemetry

None. No usage pings, no analytics, no crash reporting. The agent does not know we
exist and does not tell us it ran.

One distinction worth stating, because a card makes it look otherwise: a card you choose to
post carries the project's hashtag and its install line **on the image**, deliberately, so a
re-shared image keeps them. That is a caption `assaio` wrote, not a signal it sent, and it
travels only if you post it.

## The optional team server

The optional, self-hosted **team server** pools usage on infrastructure you control:
`assaio-agent serve` runs the collector and `assaio-agent sync` pushes records to it. This is
the networked exception to local analysis. The server has no TLS or user roles; use a TLS
reverse proxy and a trusted network. Every route except `/healthz` requires a bearer token,
including the dashboard. A shared `server.token` can read the dashboard but cannot write sync
v2 usage. Writes require a separate per-member token configured under that member's digest in
`server.members`.

Sync v2 sends POST `/v2/usage` with protocol 2, a stable `member-v2-` digest and allowlisted
usage fields. Its wire format excludes `GitBranch` and cleartext `Member`; the server refuses
unknown fields. The client derives the digest with HMAC-SHA256 from local `--member` or
`sync.member` input and a private `ASSAIO_SYNC_IDENTITY_KEY` (32 bytes encoded as 64 hex
digits). Neither the input nor the key is sent to the server. Keep and back up the key on
clients; devices representing one member need the same key and stable input. A lost or rotated
key changes the digest, with no automatic rekey procedure.

`sync` still sends `Project`, `Subpath`, the coding tool's `SessionID`, timestamps and other
allowed usage fields. It never sends the local repository key, pull-request numbers, commit
hashes or session→commit results ([ADR 0020](docs/adr/0020-correlation-privacy.md)). A server
reader with repository or telemetry data may join those fields to a person or piece of work.
The digest is a pseudonym, not an anonymity guarantee. When two local repositories share a
project name, `sync` warns before pushing because the server pools usage by that name. The
served dashboard anonymizes member labels; below five distinct synced members it also hides
per-member session rows and shows an aggregate session distribution. The underlying records
remain available to a server operator.

An existing central database with synced member rows requires an offline migration before v2
writes. Stop `serve`, back up the database, prepare a complete one-to-one map from old stored
member labels to locally printed v2 digests outside the repository, then run
`assaio-agent serve migrate-sync --db /path/server.db --map /private/path/mapping.json`.
The map is not sent or stored in the database; its local file remains until you remove it.
The migration clears branch values from synced usage and archive rows, but old backups,
SQLite free pages and WAL files may retain old values. Historical collisions in old 40-bit
member labels cannot be separated. Do not run an older server binary against a migrated
database.

When reading a central store, `report` pseudonymizes member labels in table, JSON and CSV.
`report --identify` exposes the stored label. For v2 rows this is a keyed digest and does not
reveal the original local member input. A metric plugin receives pseudonyms in place of local
names. The server holds usage only. Survival and delivery evidence run locally and their
results are never sent to the server.
