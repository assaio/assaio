-- Claude Code writes one context compaction as a boundary line and, some lines later, its summary.
-- Until the parser paired them across the lines between, each marker became a compaction step of
-- its own, so the timeline held two steps for one event and every count read from it was double.
--
-- This removes a Claude Code compaction step that directly follows another one in the same
-- timeline, which is where the summary's step usually sits. A pair whose two steps are stored under
-- different sessions, or with another step between them, as a resumed session can leave them, is
-- not found: both steps stay until the step horizon passes them. A transcript still on disk is read
-- again by the next backfill, which puts back any step this took that was a compaction of its own;
-- for a transcript already deleted, two boundaries with nothing between them are left as one.
--
-- The compaction count stored on usage_record is not touched: it is restated only when the
-- transcript is read again, and a row whose transcript is gone keeps the count it has.
WITH compaction AS MATERIALIZED (
    SELECT id, session_id, member, timeline, ordinal
    FROM session_step
    WHERE tool = 'claude-code' AND kind = 'compaction'
)
DELETE FROM session_step
WHERE id IN (
    SELECT later.id
    FROM compaction AS later
    JOIN compaction AS earlier
      ON earlier.session_id = later.session_id
     AND earlier.member = later.member
     AND earlier.timeline = later.timeline
     AND earlier.ordinal = later.ordinal - 1
);
