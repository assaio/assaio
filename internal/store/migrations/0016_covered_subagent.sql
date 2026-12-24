-- A Claude Code sub-agent is recorded twice: turn by turn in its own transcript, and as one
-- aggregate row the parent transcript reports when it finishes. The aggregate is left out once the
-- turns are stored. Whether they are cannot be asked of the disk alone: the tool deletes
-- transcripts by age, a sub-agent's can go while its parent's survives, and the next read of the
-- parent would then put the aggregate beside the turns it summarizes.
--
-- A row says that this store holds the sub-agent's own turns. It is keyed exactly as the aggregate
-- it keeps out is keyed in usage_record -- 'agent:<id>' -- so it can never name more or fewer rows
-- than that one: a resumed or forked parent repeats the aggregate under another session id and is
-- the same row, and a synced member's aggregate carries that member's prefix and is not.
--
-- last_turn is when the newest of those turns happened: a clear of everything older than a date
-- removes the turns, and with them the reason to keep the aggregate out.
--
-- Size: one short row per sub-agent, against the several turns each contributes to usage_record,
-- so the table stays a small fraction of the one it describes. It goes when those turns do.
CREATE TABLE IF NOT EXISTS covered_subagent (
    tool       TEXT NOT NULL,
    dedupe_key TEXT NOT NULL,
    last_turn  TEXT NOT NULL,
    PRIMARY KEY (tool, dedupe_key)
) WITHOUT ROWID;

-- A stored step whose timeline is a sub-agent's id was read from that sub-agent's transcript, in
-- the same pass that stored the turn it belongs to, so it proves the turns are here. An ingest_file
-- path proves only that a file was read: an empty one leaves the same row, and seeding from it
-- would keep out an aggregate that is the run's only record. Steps are pruned at their horizon, so a
-- sub-agent older than that whose transcript is already deleted is not known to be covered, and its
-- aggregate is stored beside its turns when the parent is read again.
INSERT OR IGNORE INTO covered_subagent (tool, dedupe_key, last_turn)
SELECT tool, 'agent:' || timeline, MAX(ts)
FROM session_step
WHERE tool = 'claude-code' AND timeline <> '' AND member = ''
GROUP BY tool, timeline;

-- What is still on disk is the better evidence, so the next backfill reads every such transcript once
-- and covers each sub-agent whose own turns it stores. Blanking the build that read them makes that
-- happen on any build: a source build stamps every read 'dev' and would skip each transcript as
-- unchanged. The rows stay, because a pass over one log root must still know of the transcripts
-- under another before it may lower anything. No usage row is touched.
UPDATE ingest_file SET version = '' WHERE tool = 'claude-code';
