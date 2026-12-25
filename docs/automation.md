# Automating assaio — hooks, scheduled sync, and survival

Keep an organization's AI usage data fresh without a daemon: refresh the local store, push it to a
self-hosted team server, and schedule the directional `survival` outcome check. All steps are
opt-in. Of these steps, only `sync` uses the network, and sync v2 uses a locally keyed member
digest. Managed cloud is on the roadmap; today you run the company server with `serve` (see the
[team server](extending/team-server.md)).

## The pieces

- **`backfill`** — imports local session logs into the store. Deterministic dedupe keys make repeats
  idempotent. Since v0.4, it skips unchanged inputs, cutting a repeat run from about a minute to a
  fraction of a second. Run it often without double-counting.
- **`statusline`** — shows one line in a status bar. It only reads the store, so it reflects your
  last `backfill` and always shows the data's age.
- **`sync`** — pushes local usage to a team server with a per-member bearer token. It needs
  `ASSAIO_SYNC_IDENTITY_KEY`, a private 32-byte key encoded as 64 hex digits; back up the key and
  keep it outside the repository and server configuration. `--member` or `sync.member` is stable
  local input to the member digest, never a cleartext name sent to the server. Multiple devices
  for one member need the same key and input. `sync`, `serve` (the
  team server it pushes to) and `evidence --github`, which runs your own `gh`, are assaio's only
  network paths. Nothing else leaves the machine, apart from what a configured exec plugin does as
  your own program.
- **`survival`** — checks locally how much of a repo's window survives in `HEAD`, alongside stored
  AI lines. It calls `git blame`, so run it periodically, such as weekly, rather than per commit. It
  reports merge commits separately from the rate: git gives no line counts for merges, so a
  hand-resolved conflict counts as neither added nor surviving. In a merge-heavy repo, expect a
  large merge line and read the rate as covering ordinary commits only.

## Optional periodic local delivery evidence

For a periodic snapshot, run `evidence --github` in the clone whose local sessions you want to
inspect. Your own `gh` holds the credentials and makes the explicit network reads. The following
isolated example imports logs and reads evidence using one temporary data directory; it does not
refresh your normal store:

```sh
assaio_example_store=$(mktemp -d)
XDG_DATA_HOME="$assaio_example_store" assaio-agent backfill
XDG_DATA_HOME="$assaio_example_store" assaio-agent evidence --repo . --since 30d --github
```

The result is a bounded observation snapshot, not a complete PR history or a causal session
outcome. Observations remain in memory for the command; saving stdout creates a caller-controlled
file. Delivery evidence is absent from sync and the team server. Repeated reads can change as PRs,
listed commits and reflogs change. Remove the temporary data directory when finished.

## Option A — scheduled refresh + push (recommended)

A timer refreshes the store and pushes it to the company server every 30 minutes. Create a shell
environment file outside the repository at `~/.config/assaio/sync.env`. Replace the placeholders
locally with your token, 64-digit hex identity key, and stable member input. Keep the same key and
member input across runs and devices for that member, and back up the key securely.

```sh
umask 077
mkdir -p "$HOME/.config/assaio"
cat > "$HOME/.config/assaio/sync.env" <<'EOF'
ASSAIO_SYNC_TOKEN='replace-with-member-bearer-token'
ASSAIO_SYNC_IDENTITY_KEY='replace-with-64-hex-digit-private-key'
ASSAIO_SYNC_MEMBER='replace-with-stable-member-input'
EOF
chmod 600 "$HOME/.config/assaio/sync.env"
```

Create `~/.local/bin/assaio-refresh`:

```sh
#!/bin/sh
set -eu

. "$HOME/.config/assaio/sync.env"
export ASSAIO_SYNC_IDENTITY_KEY

assaio-agent backfill >/dev/null
assaio-agent sync \
  --server "https://assaio.example.com" \
  --member "$ASSAIO_SYNC_MEMBER" \
  --token "$ASSAIO_SYNC_TOKEN"
```

Make the wrapper executable with `chmod 700 "$HOME/.local/bin/assaio-refresh"`.

**launchd (macOS)** — save this as `~/Library/LaunchAgents/com.assaio.refresh.plist`, replacing
`/Users/you` with your home directory, then run
`launchctl load ~/Library/LaunchAgents/com.assaio.refresh.plist`:

```xml
<?xml version="1.0" encoding="UTF-8"?>
<plist version="1.0"><dict>
  <key>Label</key><string>com.assaio.refresh</string>
  <key>ProgramArguments</key>
  <array><string>/Users/you/.local/bin/assaio-refresh</string></array>
  <key>StartInterval</key><integer>1800</integer>
</dict></plist>
```

**cron (Linux)** — replace `/home/you` with your home directory:

```cron
*/30 * * * * /home/you/.local/bin/assaio-refresh >/dev/null 2>&1
```

## Option B — a git post-commit hook

To refresh after each commit, have the hook load the protected `~/.config/assaio/sync.env` file
and run the refresh in the background so it does not delay the commit. Make
`.git/hooks/post-commit` executable:

```sh
#!/bin/sh
(
  set -eu
  . "$HOME/.config/assaio/sync.env"
  export ASSAIO_SYNC_IDENTITY_KEY

  assaio-agent backfill >/dev/null
  assaio-agent sync \
    --server "https://assaio.example.com" \
    --member "$ASSAIO_SYNC_MEMBER" \
    --token "$ASSAIO_SYNC_TOKEN"
) >/dev/null 2>&1 &
```

To install it in every repo you clone, set a git hooks template once with
`git config --global init.templateDir ~/.git-template`, then put the hook in
`~/.git-template/hooks/`.

## Option C — Claude Code session hooks (for `statusline`)

To keep the status line current as you work, refresh when a transcript settles: at these two points
in `~/.claude/settings.json`:

```json
{
  "statusLine": { "type": "command", "command": "assaio-agent statusline" },
  "hooks": {
    "SessionEnd": [{ "hooks": [{ "type": "command", "command": "assaio-agent backfill" }] }],
    "PreCompact": [{ "hooks": [{ "type": "command", "command": "assaio-agent backfill" }] }]
  }
}
```

**A per-turn (`Stop`) hook is safe since v0.4** and gives assaio its freshest data. Claude Code
records a turn's failed tool calls on a later transcript line. An end-of-turn ingest can therefore
record zero errors before that line arrives. Since v0.4, a re-read raises those stored columns
(`B68`), so `friction` can include the later errors.

A hook or scheduled `backfill` can safely read any source during a write. No pass lowers token counts.
Activity counts cover changed lines, edits, tool calls and their split by purpose, tool errors, denials,
compactions and rework. Ordinary passes can update step rows. Several Claude Code transcripts can
carry one turn. An ordinary pass can raise Claude Code counts, fill in missing names and move times
earlier, never later. Names include the model, project, entrypoint, branch, skill, sub-agent type and
cache-miss reason. Only a rebuild can lower Claude Code activity counts or reliably correct names.
It must read every known Claude Code transcript still on disk so a corrected rule can replace a higher
figure.

For built-in sources other than Claude Code, one log supplies each turn's activity counts. A
re-read replaces those counts, names and times. Activity counts can rise or fall. Token counts
never fall.

A copy of a Codex rollout under another log root may end earlier. The log that continues past a
turn sets that turn's activity counts. A copy that ends at a turn leaves its counts alone if
assaio already has the next turn. Outside a full re-read, a log that assaio reads for the first
time cannot lower its last turn's stored activity counts. The counts by purpose add up to the
tool calls.

Short or outdated copies can still lower counts, duplicate activity or prevent assaio from
matching Codex rollouts that change session ID (`B253`).

A file is read again only if it changes, on a build's first pass or with `--full`. A mid-turn Codex
read puts activity after the last token count on the last closed turn. The next read after the turn
closes moves that activity to its own row. Expect `backfill` to report the earlier row under
`restated-down=`. For exec parser plugins, the first write wins and later passes leave counts alone.

`backfill` attempts a rebuild with `--full` or when the store has no record of this build reading
any input from that source. Only an attempted Claude Code rebuild blocked by an unread transcript
prints a note. Other sources do not wait for a rebuild. The note names one unread transcript and
gives both possible reasons without saying which applies. The file is outside the log roots or
cannot be opened. List every root under `sources`, make sure the files can be opened and run
`assaio-agent backfill --full`. If the hook's shell sets `CLAUDE_CONFIG_DIR` and another shell does
not, list both projects roots under `sources.claude`. Until a rebuild reads them all, corrections
that lower stored Claude Code activity counts wait. Any pass that stores a sub-agent's own turns
removes the aggregate counted alongside them, even without a rebuild.

Run the first `backfill` after an upgrade by hand before a hook starts it. It reads every
transcript again, so it takes longer than a normal hook run. It can print large `restated-down=`
and `steps-changed=` counts once. The next run reads only what changed.

Vendor token counts on `usage_record` always take the maximum because they are vendor numbers.
No pass lowers them. `session_step.tokens` sums four selected fields. A build that corrects that
selection updates the stored rows.

```json
"Stop": [{ "hooks": [{ "type": "command", "command": "assaio-agent backfill" }] }]
```

Measured cost on a 4.5 GB / 5710-transcript history:

| The hook fires and… | Time |
|---|---|
| nothing changed since the last run | 0.07 s |
| one typical transcript (112 KB) was appended to | 0.17 s |
| the largest transcript on the machine (89 MB) was appended to | 0.99 s |

These costs are per turn on the largest local history measured; a fresh install is faster. Choose
between latency and freshness. `SessionEnd` and `PreCompact` alone keep the numbers honest, but the
status line may lag during a long session, so it always shows its age.

## A weekly digest, delivered by you

Schedule `digest` to write markdown showing only what **moved** since the last digest. Pipe the
output to wherever your team reads it; assaio does not deliver it.

```sh
#!/bin/sh
# ~/.local/bin/assaio-digest — one week, wherever you read things.
assaio-agent digest --weekly > "$HOME/assaio-week.md"
# …then pick one:
#   mail -s "AI usage this week" you@example.com < "$HOME/assaio-week.md"
#   curl -sS -X POST -H 'Content-type: application/json' \
#     --data "$(jq -Rs '{text: .}' < "$HOME/assaio-week.md")" "$SLACK_WEBHOOK_URL"
```

Match the schedule to the window: run a `7d` digest every 7 days:

```cron
0 9 * * 1 /home/you/.local/bin/assaio-digest
```

**The first run has nothing to compare against** and says so; comparisons start on the second run.
**The digest flags weak comparisons**: overlapping windows when runs are closer together than the
window length, windows of different lengths, or a parser change between runs that may make a
correction look like changed tool use. A single-window view cannot detect that last case. Use
`--dry-run` to print a digest without making it the basis for the next run.

Each run stores a small snapshot of totals, per-model and per-project weights, and each validator's
verdict. It stores no session content. The write transaction keeps only the newest 12, so storage
does not grow over time.

## Suggested labels, once instead of per session

`mark --suggest` uses recorded branch, skill, sub-agent, and entrypoint data to propose labels and
show evidence. It writes nothing until you run `mark --accept-suggested`, and never replaces a
manual label.

```sh
assaio-agent mark --suggest --since 30d          # look
assaio-agent mark --accept-suggested --since 30d # then write
```

Built-in rules read only branch conventions (`feat/`, `fix/`, `test/`, `refactor/`, `docs/`,
`spike/`, `review/`, and common spellings). For other conventions, set `labels.rules` in the config
with a source, RE2 pattern, and implied axis value. Set `labels.defaults: false` if a built-in rule
means something else in your repo. A repo without conventions derives no labels, as intended.

Do not put this in a hook. Derived labels are suggestions; review them before writing so the
vocabulary stays meaningful.

## Survival on a schedule

Run `survival` per repo each week, then log or publish this outcome signal. It blames files touched
in the window, so give it a separate, less frequent timer:

```sh
#!/bin/sh
# ~/.local/bin/assaio-survival-report — one repo, appended to a log.
cd "$1" || exit 1
assaio-agent survival --since 90d >> "$HOME/assaio-survival.log"
```

Add a weekly cron entry for each repo:

```cron
0 8 * * 1 /home/you/.local/bin/assaio-survival-report /home/you/src/acme-web
```

Read the rate as a trend over weeks. A rate that stays high as a repo ages suggests the window's
commits are sticking; it does not say which lines AI wrote. It is directional, never per-line
attribution: assaio counts lines but stores no code.

Each run also reports the window's commit changes by **category** (test / source / docs / config /
generated / other) and how many commits git labeled as reverts. The same collector
([ADR 0009](adr/0009-local-git-evidence-collector.md)) supplies the observations `evidence` uses
to match local sessions to commits. Nothing from the collector is stored. Categories use a naming
heuristic. No path, branch name, or commit message leaves the repo.

## The company server

Give each member a private `ASSAIO_SYNC_IDENTITY_KEY` (32 bytes, encoded as 64 hex digits). Keep
it on the client, outside the repository and server config. Using the same stable member input
on every device, print the digest on a client:

```sh
assaio-agent sync --print-member-digest --member "<stable-member-input>"
```

In a protected server config, map each printed digest to that member's distinct bearer token:

```yaml
server:
  members:
    "<printed-member-digest>": "<distinct-member-bearer-token>"
```

Give each client its matching token as `ASSAIO_SYNC_TOKEN`, then push through a TLS reverse proxy:

```sh
assaio-agent sync --server "https://assaio.example.com" --member "<stable-member-input>" --token "$ASSAIO_SYNC_TOKEN"
```

Run `serve` behind that proxy. A shared `server.token` grants dashboard read access only; it
cannot accept sync writes. See the [team-server guide](extending/team-server.md) for server setup
and migration.

## What is and isn't automated to the server today

- **Usage** (tokens, cost, activity) syncs to the server and appears in the aggregated team
  dashboard as the live picture.
- **Survival** runs locally and prints its result. The result is **not** sent to the server.
