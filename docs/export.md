# Exporting a snapshot of stored records

`assaio-agent export` writes the records behind a window's totals as newline-delimited JSON
(NDJSON). Your program can read one line at a time, reproduce totals and count the records each
total leaves out. Nothing is sent.

## Taking a snapshot

Run `assaio-agent backfill` first. The export reads the store. Use `--db` to select the store
and `--since` to set the number of days back from the run. The default is `30d` or the configured
window.

```sh
assaio-agent export --since 30d > usage.ndjson
assaio-agent export --since 90d --output usage.ndjson
assaio-agent export --steps
```

By default the document goes to stdout. `--output` writes the whole file with mode 0600, leaves
stdout empty and prints a one-line count on stderr. A window with no usage produces no usage lines
and a note on stderr. The command refuses a store holding team member rows.

## What each line holds

Each line is one JSON object with a `type`. One `manifest` comes first, then `usage` records,
then `session` lines. `--steps` adds `step` lines last.

**Manifest**

| Field | What it tells you |
|---|---|
| `schema`, `build`, `generatedAt` | The document format (`assaio.snapshot/v1`), build and generation time. |
| `scope` | Always `one-store`. The file describes one store's activity. Nothing says whose activity it is. Joining files from several machines into a per-person table is unsupported. |
| `window`, `grain` | `since` is the inclusive floor. `until` is when the store was read. `grain` describes the granularity. |
| `priceTable`, `costBasis` | The table's `snapshotDate`, `models` and `retained`, and the basis of the cost estimate. |
| `semantics` | `snapshot` is `full-window` and `corrections` is `replace`. |
| `layers` | The measurement layer for each figure, keyed by `<line type>.<field path>`. |
| `sources` | Each source's `tool`, `tier`, `answers` and `lastRun`. An unknown tool such as a parser plugin has a null tier. No stored import run gives a null `lastRun`. |
| `counts` | `usage`, `sessions` and `steps`. `steps` is null without `--steps`. |
| `counts.unpricedUsage`, `counts.unpricedTokens` | Records with no price and the tokens left out of priced cost. |
| `counts.untokenedUsage`, `counts.lineBlindUsage` | Records from sources with no token counter or no line counts, respectively. Untokened records also count in unpriced usage. A line total excludes `lineBlindUsage`. |
| `counts.repository` | Usage records by status, `resolved`, `unresolved` and `ambiguous`. |
| `steps` | `included` says whether steps were requested. `horizon` is the oldest stored step time, null when the store has none. |

`layers` covers the manifest's `counts` and each figure on a usage, session or step line. It
excludes `sources[].lastRun` and `priceTable`. `usage.activity.linesAdded`,
`usage.activity.linesRemoved` and `usage.activity.reworkLines` measure `output`. All other figures
it lists, including cost, measure `activity`.

**Usage**

| Field | What it tells you |
|---|---|
| `key`, `ts`, `tool`, `model` | Stable record key, time, tool and model. |
| `granularity`, `entrypoint` | `turn` or `session`, and the source's own name for how the run started, null when it records none. |
| `session`, `sidechain`, `project`, `repository` | Session, sidechain, project and repository `status` and `ref`. |
| `tokens` | `input`, `output`, `cacheRead`, `cacheWrite`, `cacheWrite1h`, `reasoning`. |
| `activity` | `linesAdded`, `linesRemoved`, `edits`, `toolCalls`, `toolReads`, `toolSearches`, `toolCommands`, `toolWrites`, `toolOther`, `toolErrors`, `rejected`, `compactions`, `reworkLines`. |
| `labels` | `skill`, `agent`, `cacheMissReason`. |
| `cost` | `usd`, `priced`, `priceModel` and `retained`. `priceModel` names the table entry used. |
| `state` | Always `current`. |

Add `input`, `output`, `cacheRead` and `cacheWrite` for total tokens. `cacheWrite1h` is already
in `cacheWrite` and `reasoning` is already in `output`. Adding either again counts it twice.

Use `repository.ref` to separate repositories that share a project name within this document.
`unresolved` and `ambiguous` records have no `ref`. Leave them out of repository assignments.

The shipped `assaio-agent export` command wrote this usage record from constructed example logs.
It is spread out for reading. In the file it occupies one line.

```json
{
  "type": "usage",
  "key": "58617bb97b14f5bc48ed1706ef9f0d5b",
  "ts": "2026-07-01T09:00:00Z",
  "tool": "codex",
  "model": "gpt-5.1",
  "granularity": "turn",
  "entrypoint": null,
  "session": "c1",
  "sidechain": null,
  "project": "project-0f2e4a42b8",
  "repository": {
    "status": "unresolved",
    "ref": null
  },
  "tokens": {
    "input": 300,
    "output": 200,
    "cacheRead": 200,
    "cacheWrite": null,
    "cacheWrite1h": null,
    "reasoning": 30
  },
  "activity": {
    "linesAdded": 8,
    "linesRemoved": 2,
    "edits": 1,
    "toolCalls": 4,
    "toolReads": 0,
    "toolSearches": 0,
    "toolCommands": 1,
    "toolWrites": 2,
    "toolOther": 1,
    "toolErrors": null,
    "rejected": null,
    "compactions": 1,
    "reworkLines": 2
  },
  "labels": {
    "skill": null,
    "agent": null,
    "cacheMissReason": null
  },
  "cost": {
    "usd": 0.0024000000000000002,
    "priced": true,
    "priceModel": "gpt-5.1",
    "retained": false
  },
  "state": "current"
}
```

**Session**

A session line describes the part of that session inside the window.

| Field | What it tells you |
|---|---|
| `session`, `tool`, `model` | Session id, tool and representative model. A sub-agent can run another model. |
| `project`, `repository` | Project and the same repository fields as on a usage line. |
| `startClass` | `terminal` for a terminal, `scripted` for a script or SDK caller, `unrecognized` for a start this build does not recognise, `mixed` for several starts, `startless` for no readable start. |
| `firstTs`, `lastTs` | First and last timestamps in the window. |
| `turns`, `activeMinutes`, `outputTokens`, `peakContextTokens`, `edits`, `compactions` | Activity within the window. |

An unrecognised start may be an editor, a desktop app or a script. With no readable start you
cannot distinguish a scripted run. Keep session rates separate by `startClass`. An average across
classes can measure how often a script ran.

**Step**

| Field | What it tells you |
|---|---|
| `session`, `timeline` | Session id and timeline number within it. The main loop is 0 and sub-agents start at 1. |
| `seq`, `ts` | Position and time. |
| `kind` | `assistant`, `read`, `search`, `command`, `edit`, `other` or `compaction`. |
| `outcome` | `ok`, `error`, `denied`, `truncated` or null when unstated. |
| `target` | An integer standing for a file. Compare it only within one timeline. |

`trace.horizon_days` limits step retention. Your window can reach further back than its steps.

## Null and zero

A null counter means the source does not record it. Zero is a measurement. Codex and Gemini CLI
have null `cacheWrite`. Claude Code and Cline have null `reasoning`. Antigravity CLI has null
values for every token field. Leave nulls out of sums and report how many records were left out.
Use the manifest's `counts` to check the totals.

An unknown price gives null `usd` and `priced` false. Costs are API-equivalent estimates, not
bills. Per-tool and per-project token totals and priced cost match `report` for the same window.
Costs can differ in the last floating-point digits.

## Loading it

Check `schema` before reading the records. Moving a field or changing its meaning requires a new
id. There is no JSON Schema file yet. See [Compatibility](compatibility.md) and
[ADR 0027](adr/0027-analytical-snapshot.md).

This Python program ran on the file the shipped `assaio-agent export` command wrote from
constructed example logs. It uses only the standard library. Save it as `load.py`
and run `python3 load.py usage.ndjson`. It prints tokens, priced dollars and unpriced records by
tool, then the manifest's count of unpriced records.

```python
import json
import sys
from collections import defaultdict

COUNTED = ("input", "output", "cacheRead", "cacheWrite")
totals = defaultdict(lambda: {"tokens": 0, "usd": 0.0, "unpriced": 0})

with open(sys.argv[1], encoding="utf-8") as snapshot:
    manifest = json.loads(next(snapshot))
    if manifest["schema"] != "assaio.snapshot/v1":
        sys.exit("unknown schema: " + manifest["schema"])
    for line in snapshot:
        record = json.loads(line)
        if record["type"] != "usage":
            continue
        row = totals[record["tool"]]
        row["tokens"] += sum(record["tokens"][name] or 0 for name in COUNTED)
        if record["cost"]["priced"]:
            row["usd"] += record["cost"]["usd"]
        else:
            row["unpriced"] += 1

for tool, row in sorted(totals.items()):
    print(tool, row["tokens"], round(row["usd"], 4), row["unpriced"])
print("unpriced records:", manifest["counts"]["unpricedUsage"])
```

Use `jq` to inspect the counts and list the records left out of priced cost.

```sh
jq -c 'select(.type == "manifest") | .counts' usage.ndjson
jq -c 'select(.type == "usage" and (.cost.priced | not)) | {tool, model, session}' usage.ndjson
```

For local exploration with SQL, see [query your own data](extending/query-your-data.md).

## Replacing a window

A snapshot is complete from `window.since` to the time of the read. Replace the previous snapshot
of that window. Do not append. A re-read may have corrected or removed any record. The `key` stays
stable across snapshots. Since `--since` counts back from the run, a later run has a later floor.

To keep a longer history, delete your stored usage records with `ts` at or after the new
`window.since`, then load the new usage records. The older records you keep no longer receive
corrections. Never combine `session` lines or `repository.ref` values from two snapshots. Both are
valid only inside one document.

## What is not exported

Git branches, directory paths, session annotations and repository keys stay out. The store holds
no prompts, responses or code.

Project, skill and sub-agent names are stable pseudonyms unless `privacy.anonymize` is false.
Session ids, model names, timestamps and `entrypoint` leave the store unchanged. A pseudonymised
file can still identify activity. Treat it as private.
