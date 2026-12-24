package i18n

// The cost-and-efficiency pages: what the tokens went to, what they cost, and where a
// cheaper shape would have bought the same output.

const explainBurnAnomaly = `Burn Anomaly

What it measures
  The days whose token burn stands far outside this window's typical day, found with a
  median/MAD outlier test rather than a mean. A median-based test is used because one
  runaway day would drag a mean far enough to hide itself.
  'week-over-week tokens' compares token volume in the last complete UTC week with
  the week before it.

How to read it
  A spike is a prompt to go look, not a fault. A migration, a long refactor, or a big
  one-off analysis legitimately burns more than a normal day, and none of that is waste.
  A rise in week-over-week tokens is a direction, not an anomaly or a cost figure.

What to do about it
  Open the flagged day and ask what ran. The findings worth catching are the ones nobody
  intended: a loop that retried forever, a backfill re-ingested twice, an agent left
  running against an empty task, or a script that called the model in a tight loop.

Limits
  Days are bucketed in UTC, so late local-evening work can land on the next day and split
  one working session across two buckets. A window with very few active days has no
  stable "typical day" to compare against, and the test stays quiet rather than inventing
  one.
  Tools with no row in the window on or before the first day of the earlier week are
  left out of both sums. The note states the share of volume left out. The trend
  prints '—' with a reason when the window, the store's history, or the volume cannot
  support a direction; its floor is one typical day of this window.`

const explainCacheHygiene = `Cache Hygiene

What it measures
  How much of your billed input was served from the prompt cache instead of re-sent as
  fresh input, plus whether cache writes are actually being reused afterwards.

How to read it
  High reuse means repeated context -- system prompts, file contents, conversation
  history -- is being served cheaply rather than re-billed every turn. This is a cost
  signal, not a quality one. A big one-shot task legitimately shows low reuse because
  there was nothing to reuse yet.

What to do about it
  Low reuse across many sessions usually means context is being rebuilt each turn rather
  than carried. Cache writes that are never read back are the clearer waste: you paid the
  write premium and got none of the discount.

Limits
  Reuse is approximated at day grain.
  Codex and Gemini CLI record no cache writes. The write count and both sides of the
  comparison with reads exclude such sources. If no source in the window records cache
  writes, the figure is '—'. The price table lists higher long-context rates for some
  models. Daily totals omit request sizes, so every request is priced at the base rate.
  This underestimates cost for requests above a model's long-context threshold. Where
  a source records the 1-hour cache-write tier, assaio prices it at its own rate.`

const explainConcentration = `Spend Concentration

What it measures
  How token spend spreads across projects, and -- more usefully -- where a project's share
  of the tokens outruns its share of the AI-written lines.

How to read it
  Concentration by itself is neither good nor bad. One project can legitimately own most
  of the work for a whole quarter. Read the gap instead: a project holding a far larger
  share of the tokens than of the lines is where spend is not converting into code.

What to do about it
  Look at the widest gap first. Common causes are a repository the agent has to re-read
  constantly, a task that is mostly investigation, or an automation pointed at a project
  nobody is actively shipping.

Limits
  Lines are only counted for sources that report them, so a project worked on mainly
  through one that does not will show tokens with no lines and read as a false gap. Check
  Coverage, or 'assaio-agent signals coverage', before drawing conclusions.`

const explainCoverage = `Coverage & Confidence

What it measures
  How much of this window rests on complete data: the share of tokens from tools that
  capture full activity, and the share of usage on models the price table knows.

How to read it
  This is the honesty backbone of every other metric. Low activity coverage means line and
  edit signals describe only part of your usage. Low priced coverage means some cost is
  excluded from every dollar figure -- a floor, never a real zero.

What to do about it
  Treat it as a gate rather than a goal. Before acting on any lines-based figure, check
  that activity coverage is high enough for it to mean anything. If pricing coverage is
  low, a new or renamed model is probably missing from the vendored table.

Limits
  Coverage describes what assaio could read, not whether the tools themselves recorded
  the truth. All on-disk log formats are internal and may change between tool versions.`

const explainModelFit = `Model Fit

What it measures
  The token share on premium versus cheaper models, the lines-per-token contrast between
  them, and the real sub-agent delegation share read from the logs' own markers.

How to read it
  A high premium share is not wrong on its own. The question is whether the work needed
  it: routine edits, renames, and boilerplate usually come out just as well on a cheaper
  model, and that is spend you can trim without losing output.

What to do about it
  Compare lines-per-token between the tiers. If the cheaper tier is producing comparably,
  route the routine work there and keep the premium model for the parts that genuinely
  need it. Delegating to sub-agents is another lever, since sub-agent work can run on a
  different tier than the main loop.

Limits
  Task difficulty is invisible in the logs, so a high premium share can be entirely
  justified. This is a prompt to look, never a verdict.`

const explainModelRightSizing = `Model Right-Sizing

What it measures
  Candidates are turns on a premium-priced model that made no tool calls and produced
  fewer than 300 output tokens.

How to read it
  These turns are candidates to review for a cheaper or faster model. A short answer
  can still require a premium model. On a flat subscription this is about speed and rate
  limits rather than dollars; on pay-as-you-go it is direct spend.

What to do about it
  Sample a few of the flagged turns before changing anything. If they are genuinely
  trivial, the fix is usually routing: a cheaper default model with escalation for hard
  work, rather than a premium default everywhere.

Limits
  A turn that called a tool is excluded because the work is in the call. If a source
  does not record tool calls, its turns cannot be assessed and are also excluded. The
  note gives both counts.
  Turns in terminal sessions, inside sub-agents, from scripts, and with a start that is
  not recorded or not one this build recognizes are counted together. The note gives
  the count for each group.
  Output size is a poor proxy for difficulty -- a one-line answer can require deep
  reasoning. This needs per-turn data, so it is reported for the window as a whole and is
  skipped in the per-project drill-down, where a window-wide constant would contradict
  the window-level verdict.`

const explainReasoningShare = `Reasoning Share

What it measures
  How much of the generated output is extended-thinking (reasoning) tokens, among the
  tools that report them, plus how much of your output that coverage even represents.

How to read it
  Reasoning tokens are billed as output. A high share means much of the model's work is
  internal deliberation rather than text or code you received, which can be overkill on
  routine tasks and exactly right on hard ones.

What to do about it
  If the share is high on work you consider routine, lower the thinking budget or pick a
  model tier whose default deliberation matches the task. Leave it alone for genuinely
  hard problems -- that is what it is for.

Limits
  Only some sources report reasoning separately, so the coverage figure is part of the
  reading, not a footnote -- 'assaio-agent signals coverage' says which do. Reasoning tokens are
  assumed to be included in output for costing.`

const explainSubscriptionFit = `Subscription Fit

What it measures
  'usage / plan price' divides the projected monthly API-equivalent cost by the plan
  price you configured. The projection divides this window's API-equivalent cost by the
  number of calendar days -- including idle days -- and multiplies by 30. The day count
  starts at the beginning of the window or the first usage, whichever came later.

How to read it
  Above 1x, the estimated monthly API cost exceeds the plan price. Below 1x, the
  estimate is lower. If some usage has no price, the ratio is a floor. This is a ratio
  of two prices, not a saving and not a return. The log cannot show what you would
  have used without the plan.

What to do about it
  Set config.pricing.monthly_subscription_cost, otherwise there is nothing to compare
  against and the metric will keep prompting you. If the ratio stays below 1x and all
  usage is priced, the estimated API cost stays below the plan price.

Limits
  The API figure estimates cost at public pay-as-you-go prices. It is not a bill.
  A quiet or unusually busy window can distort the monthly projection. The price table
  lists higher long-context rates for some models, but every request is priced at the
  base rate. This underestimates the cost of long-context usage.`

const explainTurnEfficiency = `Turn Efficiency

What it measures
  The one-shot rate and median number of turns cover sessions that produced code.
  The verdict also shows median output tokens per turn. Sessions recorded as run
  from a terminal take priority.

How to read it
  A one-shot session has at least one recorded file edit and at most 2 turns in the
  whole session, including turns after the first edit. The log counts turns but cannot
  tell an easy task from a good prompt. A long session can be deliberate, careful work
  on something hard. These figures say nothing about quality. No rate here is graded.

What to do about it
  A low one-shot rate means few sessions with a recorded file edit took 2 turns or
  fewer in all. The log cannot say why. Tasks may have been harder or larger, or the
  agent may have lacked context. For a session you remember, check whether the agent
  started with the files, conventions and constraints it needed. If anything was
  missing, you can give that context at the start.

Limits
  Task size is invisible here, so this is directional and never a per-person score. Small
  samples are gated: below the minimum session floor the metric reports neutral rather
  than grading a handful of sessions.
  If the window includes a terminal session, every figure counts only terminal sessions.
  Exclusions include sessions started by a script or an SDK caller, with a start this
  build does not recognize (possibly an editor, a desktop app or a script), recorded
  under more than one start, or with no start this build could read. With no terminal
  session, only sessions with no start this build could read count. Scripted runs among
  them cannot be told apart. If neither group exists, no sessions count. The label
  beside the verdict name is '—' and no figures are printed. The note still gives
  the scope and counts exclusions by reason.`
