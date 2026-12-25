package store

import (
	"context"
	"time"

	"github.com/assaio/assaio/internal/usage"
)

// restateActivitySQL folds one offered record into the row already stored for it. Every column is
// either replaced by the offer or merged with it, and the replace flags -- one per name, one for all
// the counters, bound beside the values -- say which. LocalRun sets them; this statement only knows
// how each column merges. Every merge is a maximum or a minimum, so a row that several files carry
// ends the same whatever order they are read in.
//
// The token counts always merge: MAX(stored, offered). They are the vendor's own figure, read off
// the log, so a later build reads the same number and MAX still guards a truncated or rotated file.
// They are restated at all because a Claude response's blocks arrive across several lines and only
// the last carries its true output count: a session read while it was still being written stores the
// partial figure, and without a restate that undercount would be permanent. Keeping
// cache_write_tokens beside cache_write_1h also holds the subset invariant the 1-hour share divides
// by; restating one without the other could put the portion above its whole, and reasoning_tokens is
// here for the same reason against output_tokens.
//
// Every activity count is assaio's, derived by an attribution rule -- which lines are edits, which
// turn a result belongs to, which removal undoes an earlier addition -- and a rule assaio wrote is a
// rule assaio can get wrong. Merged alone, a stored row would stay pinned at an inflated figure
// forever, which is the failure ROADMAP.md's "a correction reaches history" names as a v1.0
// condition; so the counters can be replaced too, all thirteen together, which keeps the purpose
// split summing to tool_calls. What makes replacing right is that the offer speaks for the whole
// turn (LocalRun.answers), or the pass reads every file that can carry it. It is not that a
// longer file only adds to a turn: a source can attach activity to the last closed turn until the
// next one closes and takes it over.
//
// A name is replaced only by an offer that states one: a source can emit a record before it knows
// the name (Cline reads the model from a task_metadata.json sidecar that may not exist yet), so a
// blank is not an answer and clearing is not correcting. A working directory that no longer exists
// is not an answer either -- what resolves for it now saw less than the read that stored the project
// (usage.Record.ProjectGuessed) -- so the args offer it as none. Two stated names merge to the one
// that sorts last: arbitrary between two carriers, but the same one every time.
//
// granularity is assigned: it is a claim about what a record *is*, which its key already decides, so
// every carrier of one key states the same, and a build that learns a record summarizes a whole run
// rather than one turn has to be able to say so.
//
// ts merges to the earliest: when one response is carried by several transcripts, a fork replaying
// its origin's prefix with a later time, the earliest line that carries it is when it happened. For
// Claude Code it is never replaced, so a fix that moves timestamps earlier reaches stored rows and
// one that moves them later does not. Every other source keys a row by position, so one key is one
// line and its time is replaced.
//
// project, repo_id and subpath are one answer -- a single projectid.Resolve sets them -- so they are
// replaced together and merge as one tuple. "" is the correct subpath for a session at a repository
// root, so it is the project's emptiness that decides whether there is an answer, never the
// subpath's own. An offer of the same label with no repository keeps the stored one: a directory
// that is no longer a repository saw less than the read that found one.
//
// A completed Claude sub-agent aggregate has a narrower rule: `agent:<id>` is its source identity,
// so two non-empty projects on that identity are competing claims rather than a correction.
// project_conflict is sticky and keeps both project and subpath empty; applying that rule to
// ordinary turns would leave no way to correct one. Two repositories under one label are competing
// claims too, but about the repository only: the label stays and repo_id becomes -1, which is
// checked first and is sticky, as is project_conflict, which sets it.
const restateActivitySQL = `
        UPDATE usage_record SET
            granularity = ?1,
            ts = CASE WHEN ?2 THEN ?3 ELSE MIN(ts, ?3) END,
            model = CASE WHEN ?4 THEN ?5 ELSE MAX(model, ?5) END,
            project_conflict = CASE WHEN ` + projectConflict + ` THEN 1 ELSE 0 END,
            project = CASE
                WHEN ` + projectConflict + ` THEN ''
                WHEN ?6 THEN ?7
                ELSE MAX(project, ?7)
            END,
            subpath = CASE
                WHEN ` + projectConflict + ` THEN ''
                WHEN ?6 THEN ?8
                WHEN ` + agentAggregate + ` THEN CASE WHEN ?7 <> '' THEN MAX(subpath, ?8) ELSE subpath END
                WHEN ` + projectLoses + ` THEN ?8
                ELSE subpath
            END,
            repo_id = CASE
                WHEN repo_id = -1 OR ` + projectConflict + ` THEN -1
                WHEN ` + agentAggregate + ` AND ?9 > 0 AND repo_id > 0 AND repo_id <> ?9 THEN -1
                WHEN ?6 AND ?9 > 0 THEN ?9
                WHEN ?6 AND ?7 <> project THEN 0
                WHEN ?6 THEN repo_id
                WHEN ` + projectLoses + ` THEN ?9
                ELSE repo_id
            END,
            entrypoint = CASE WHEN ?11 THEN ?12 ELSE MAX(entrypoint, ?12) END,
            git_branch = CASE WHEN ?13 THEN ?14 ELSE MAX(git_branch, ?14) END,
            input_tokens = MAX(input_tokens, ?16), output_tokens = MAX(output_tokens, ?17),
            cache_read_tokens = MAX(cache_read_tokens, ?18),
            cache_write_tokens = MAX(cache_write_tokens, ?19),
            reasoning_tokens = MAX(reasoning_tokens, ?20),
            cache_write_1h = MAX(cache_write_1h, ?21),
            lines_added = CASE WHEN ?15 THEN ?22 ELSE MAX(lines_added, ?22) END,
            lines_removed = CASE WHEN ?15 THEN ?23 ELSE MAX(lines_removed, ?23) END,
            rework_lines = CASE WHEN ?15 THEN ?24 ELSE MAX(rework_lines, ?24) END,
            edits = CASE WHEN ?15 THEN ?25 ELSE MAX(edits, ?25) END,
            tool_calls = CASE WHEN ?15 THEN ?26 ELSE MAX(tool_calls, ?26) END,
            rejected = CASE WHEN ?15 THEN ?27 ELSE MAX(rejected, ?27) END,
            compactions = CASE WHEN ?15 THEN ?28 ELSE MAX(compactions, ?28) END,
            tool_reads = CASE WHEN ?15 THEN ?29 ELSE MAX(tool_reads, ?29) END,
            tool_searches = CASE WHEN ?15 THEN ?30 ELSE MAX(tool_searches, ?30) END,
            tool_commands = CASE WHEN ?15 THEN ?31 ELSE MAX(tool_commands, ?31) END,
            tool_writes = CASE WHEN ?15 THEN ?32 ELSE MAX(tool_writes, ?32) END,
            tool_other = CASE WHEN ?15 THEN ?33 ELSE MAX(tool_other, ?33) END,
            tool_errors = CASE WHEN ?15 THEN ?34 ELSE MAX(tool_errors, ?34) END,
            sidechain = MAX(sidechain, ?35),
            skill = CASE WHEN ?36 THEN ?37 ELSE MAX(skill, ?37) END,
            agent = CASE WHEN ?38 THEN ?39 ELSE MAX(agent, ?39) END,
            cache_miss_reason = CASE WHEN ?40 THEN ?41 ELSE MAX(cache_miss_reason, ?41) END
        WHERE tool = ?42 AND dedupe_key = ?43`

const (
	agentAggregate = `(tool = 'claude-code' AND dedupe_key LIKE 'agent:%')`

	projectConflict = `(project_conflict = 1
                OR (` + agentAggregate + ` AND ?7 <> '' AND project <> '' AND project <> ?7))`

	// projectLoses: the offered answer sorts after the stored one. ?10 means no file of this pass
	// had named a repository before this offer does, so the stored one is history rather than a
	// competing carrier.
	projectLoses = `((project, CASE WHEN ?10 THEN 0 ELSE repo_id END, subpath) < (?7, ?9, ?8))`
)

// InsertLocal writes records parsed from a local session file, restating the activity of a
// turn that is already stored. Use it only for files this store reads itself: the caller
// owns the input, so re-reading it is the store's own better knowledge of the same turn.
// Records arriving from elsewhere go through Insert, which stays first-write-wins.
// It returns how many rows it inserted and what the re-read changed on rows already stored
// (Restated). It is a whole pass by itself; a caller reading several files uses one LocalRun.
func (s *Store) InsertLocal(ctx context.Context, recs []usage.Record) (int, Restated, error) {
	run := s.NewLocalRun(true)
	inserted, err := run.Insert(ctx, recs)
	if err != nil {
		return inserted, Restated{}, err
	}
	w, err := run.Restated(ctx)
	return inserted, w, err
}

// restateArgs binds r, its repository and the fields it replaces to restateActivitySQL. A guessed
// project is offered as no answer, so the stored one is kept.
func restateArgs(r *usage.Record, repoID int64, replace fieldSet) []any {
	project, subpath := r.Project, r.Subpath
	if r.ProjectGuessed {
		project, subpath, repoID = "", "", 0
	}
	if replace.has(fieldWithheld) {
		withheld := *r
		withheld.ClearActivity()
		r = &withheld
	}
	return []any{
		r.Granularity,
		replace.has(fieldTS), r.Timestamp.UTC().Format(time.RFC3339),
		replace.has(fieldModel), r.Model,
		replace.has(fieldProject), project, subpath, repoID, replace.has(fieldRepo),
		replace.has(fieldEntrypoint), r.Entrypoint,
		replace.has(fieldBranch), r.GitBranch,
		replace.has(fieldCounters),
		r.InputTokens, r.OutputTokens, r.CacheReadTokens, r.CacheWriteTokens, r.ReasoningTokens,
		r.CacheWrite1hTokens,
		r.LinesAdded, r.LinesRemoved, r.ReworkLines,
		r.Edits, r.ToolCalls, r.Rejected, r.Compactions,
		r.ToolReads, r.ToolSearches, r.ToolCommands, r.ToolWrites, r.ToolOther, r.ToolErrors,
		r.Sidechain,
		replace.has(fieldSkill), r.Skill, replace.has(fieldAgent), r.Agent,
		replace.has(fieldMissReason), r.CacheMissReason,
		r.Tool, r.DedupeKey,
	}
}
