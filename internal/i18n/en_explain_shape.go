package i18n

// The pages about the shape of the work rather than how it went: when it ran, what kind of
// session it was, where attributed spend concentrated, how much came out and what any of it was
// for. The split is by subject rather than by line count -- a translator working on one of
// these is working on the others, and cutting the catalog at an arbitrary line would leave them
// switching files mid-thought.

const explainRhythm = `Work Rhythm

What it measures
  Work Rhythm shows when sessions start and the shares that start off-hours or on
  weekends. Both shares use the same sessions. Weekend starts also count as off-hours.
  The 95th percentile of focused time is the duration at or below which 95% of sessions
  with recorded focused time fall. Sessions recorded as run from a terminal take
  priority.

How to read it
  Off-hours includes every weekend hour and any weekday time outside 8:00-18:00.
  assaio sets this band independently of anyone's agreed hours. The figures cover only
  the counted sessions over the full span of the window. They do not track attendance
  or grade workload.

What to do about it
  Compare the shares with the schedule you know. For context on long focused sessions,
  see Context Health. It shows how often sessions were compacted.

Limits
  This is explicitly never an attendance view and never attributed to an individual.
  Session starts are read in the reporting machine's local time, while day buckets
  elsewhere are UTC, so the two can disagree at the edges of a day.
  If the window includes a terminal session, every figure counts only terminal sessions.
  Exclusions include sessions started by a script or an SDK caller, with a start this
  build does not recognize (possibly an editor, a desktop app or a script), recorded
  under more than one start, or with no start this build could read. With no terminal
  session, only sessions with no start this build could read count. Scripted runs among
  them cannot be told apart. If neither group exists, no sessions count. The label
  beside the verdict name is '—' and no figures are printed. The note still gives
  the scope and counts exclusions by reason.`

const explainSessionTaxonomy = `Session Taxonomy

What it measures
  The mix shows the shares of conversational (no edits), light-edit and heavy-edit
  sessions. Sessions recorded as run from a terminal take priority.

How to read it
  A conversational session comes from a source that records file edits but logged
  none in that session. The log does not say how the session was spent. A session
  without edits can be useful work, so a high conversational share does not show waste.

What to do about it
  Read the mix to understand how you actually use AI, not to push every session toward
  edits. If the mix surprises you, that is the finding -- for instance a tool you assumed
  was writing code turning out to be mostly a rubber duck.

Limits
  This is a mix, not a scorecard. A thrash bucket would need per-session rework, which is
  not stored yet. Sessions from tools that do not record edits cannot be classified,
  so the mix excludes them.
  If the window includes a terminal session, the mix counts only terminal sessions.
  Exclusions include sessions started by a script or an SDK caller, with a start this
  build does not recognize (possibly an editor, a desktop app or a script), recorded
  under more than one start, or with no start this build could read. With no terminal
  session, only sessions with no start this build could read count. Scripted runs among
  them cannot be told apart. If neither group exists, no sessions count. The label
  beside the verdict name is '—' and no shares are printed. The note still gives
  the scope and counts exclusions by reason.`

const explainSkillEconomics = `Skill & Agent Economics

What it measures
  Which skills and sub-agents the tokens went to, and how much code each produced. Only
  the category labels the tool itself recorded are stored -- never a prompt, a path, or
  any content.

How to read it
  Shared skills and sub-agents are where a team's AI spend quietly concentrates. A skill
  burning a large share of the tokens is not a fault: research and review legitimately
  read a lot without writing much.

What to do about it
  The point is that it should be a deliberate choice rather than a surprise. If one skill
  dominates, decide whether that matches its value, and whether it could run on a cheaper
  model tier.

Limits
  Attribution only exists where the tool records it, so a window with none reports that
  rather than inventing a zero. Skill and agent names are user-authored, so they are
  pseudonymized in shareable exports.`

const explainThroughput = `Throughput

What it measures
  Total AI-added lines, lines per active day, the top projects by lines, and the
  week-over-week trend. Lines per active day counts only days on which a source that
  records lines ran; its note states how many active days had none.
  'week-over-week AI lines' compares the last two complete UTC weeks. Its note gives
  both date ranges and both sums. It prints '—' with a reason when the window or store
  history cannot support the comparison, or when the busier week has fewer than 20
  lines.
  Tools with no row in the window on or before the first day of the earlier week are
  left out. The note states the share of volume left out.

How to read it
  Lines added is an output-volume signal, not a quality score. More lines is not better
  code, and assaio will not present it as such.

What to do about it
  Read the trend alongside Rework and Model Fit before concluding that more code means
  more value. A rising line count with rising rework is churn, not throughput.

Limits
  Only sources that record changed lines contribute here; the rest show cost without
  lines, so any per-project reading depends on which tool was used --
  'assaio-agent signals coverage' says what your own data supports. This is never
  ranked per named individual -- that refusal holds regardless of demand.`

const explainIntent = `Task Intent Coverage

What it measures
  How many of the window's sessions carry a label -- task class, outcome, difficulty --
  and whether those labels are spread across enough task classes to read any other metric
  per kind of work.

How to read it
  Intent is the one fact a session log never contains: what the work was for. It cannot be
  recovered by reading prompts, so it comes from an explicit, optional label you attach
  with 'assaio-agent mark'. Once two task classes have a few sessions each, every metric
  can be filtered -- 'assaio-agent analyze --task refactor', 'report --by task' -- and
  questions like "is AI-written code cheaper per line on bugfixes than on features"
  become answerable instead of being averaged into one meaningless number.

  This reads readiness to compare, never diligence. It has no unfavorable verdict: an
  unlabeled session is fully counted in every other metric and is not a failure, and a
  window whose work genuinely is all one kind is not doing anything wrong.

What to do about it
  Label a session right after finishing it: 'assaio-agent mark --task bugfix --outcome
  done'. With no session named, that marks the most recent session in the repository you
  are standing in. 'assaio-agent mark --list' shows what is labeled and what is not.

Limits
  Labels are category values only -- never free text, never a prompt -- and they stay on
  this machine: 'sync' does not send them. A session id is reused across --resume, so a
  single label can span work that changed character later in the same session. A filtered
  view covers only the sessions you labeled, which is why its confidence envelope reports
  a smaller sample than the unfiltered run.`
