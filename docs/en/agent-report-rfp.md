# RFP: agent-report

> Generated: 2026-10-30
> Status: Draft

## 1. Problem Statement

When a third party who uses gem-agent, lagent or nagent (the runtime that unites the two) reports a defect or asks for an improvement, the maintainer has no way to learn the scale of that person's environment (tool count, context size, session length) or how they use the runtime. Their session transcripts hold business data, so they cannot be handed over as they are. agent-report reads the local transcripts and produces a fixed set of numbers that the person can inspect before attaching them to a report. The main users are external users of the runtimes; the maintainer also uses it to re-measure their own usage.

## 2. Functional Specification

### Commands / API Surface

```
agent-report [--runtime gem-agent|lagent|nagent|all] [--since <period>] [--json]
             [--mcp-names] [--by-version] [--sessions-dir <path>]
```

| Flag | Default | Meaning |
|---|---|---|
| `--runtime` | `all` | Which runtime to report on |
| `--since` | `30d` | Period (`30d`, `2026-09-01`, `all`) |
| `--json` | off | Emit JSON instead of the human-readable table |
| `--mcp-names` | off | Include per-MCP-server call counts (Phase 2) |
| `--by-version` | off | Split the main calls by the version that wrote them (addendum A) |
| `--sessions-dir` | each runtime's default | Read transcripts from another place (only with a single `--runtime`) |

Default transcript locations:

- gem-agent: `~/.local/state/gem-agent/sessions`
- lagent: `~/.local/state/lagent/sessions`
- nagent: `~/.local/state/nagent/sessions`

Each runtime moves its state root with an environment variable (`GEMAGENT_STATE_DIR`, `LAGENT_STATE_DIR`, `NAGENT_STATE_DIR`); when one is set, the default location is `sessions` under it, the way the runtime itself resolves it. `--sessions-dir` still wins.

### Input / Output

- **Input**: JSONL session transcripts (schema 2) under the directories above. Read only; nothing is written, moved or deleted.
- **Output**: stdout. The table and the JSON are rendered from the same aggregate, so what the person checks in the table is exactly what the JSON carries.
- **Items** (per runtime, all derived from facts the transcripts record):
  - Period, session count, versions and model names seen in headers
  - Distribution of rounds per turn
  - Maximum prompt tokens per session, cache ratio, compaction count
  - Calls and tokens per model
  - The main loop's model calls one at a time: the wait of each, the time lost to retries, and calls, prompt and cached tokens, cache hits and waits by prompt size, by what reset the prompt, and by how long ago the call before ended and started
  - The distribution of each session's first main call's input (p10 / p50 / p90 / max), and the main call right after MCP tools were loaded (addendum A)
  - Only with `--by-version`: the main numbers above split by the version that wrote each call (addendum A)
  - Backoff retries of model calls by status, by kind of call and by model, and how many sessions come from a build that records them
  - Calls and duration (p50 / p90 / max) per built-in tool, both from the call's start and from its last approval decision
  - How long approval prompts waited for the operator
  - Responses with several calls by kind (read-only / with MCP or web / other), with the seconds their calls took in sequence and would have taken at once
  - Shell calls per lane, shell timeouts
  - Approval decisions (operator / auto, approved / denied, tier)
  - Round-limit interventions, mode changes
  - MCP calls, server count, tool count
  - Calls to an offered tool refused because their arguments did not parse (lagent from v0.34.2 and nagent)
  - Count of unknown record kinds and unreadable lines
  - nagent only: calls and tokens by backend kind (`vertex` / `openai`), the main loop's model calls by backend kind, and, per use (main, risk, summary, librarian), how many sessions assigned it to each backend kind and which models
  - nagent only (addendum B; read from the records nagent writes from v0.9.0 and v0.10.0):
    - the main calls by what nagent wrote had changed in the request since the call before, and the calls with nothing changed by the gap nagent measured
    - the records of the part that starts every request (the system prompt and the tool declarations): how many, how many by the cause of a recomposition, and its size as each session started (the distribution of the bytes of each part and of the declarations' count and bytes)
    - how long the model calls took (per call source: the call's length, the total of the attempts that answered, the time to the first chunk)
    - background jobs and alarms, counted by event and, for each event, by who caused it
    - the turns that notices started (records by outcome, the notices they carried, the longest chain, rounds per turn); they are not counted as operator turns
- **Never emitted**: any free text in a transcript — conversation, commands, paths, declared purposes, notices, error messages, and nagent's profile names (`backend`), GCP project and location. Built-in tool names are matched against one known list covering every runtime; anything else counts as "other". MCP names appear only with `--mcp-names`.
- **Facts the transcripts do not hold**: how a run was launched (`-p`, `--auto`, `--allow`, …) is not recorded by the runtimes, so the report says "not recorded".

### Configuration

No configuration file. Everything is a flag.

### External Dependencies

None. Go standard library only; no network access.

## 3. Design Decisions

- **Go, standard library only**: a signed and notarized single binary spares a third party from running a script they cannot vet, and having no dependencies adds no supply-chain surface.
- **Outside the runtimes**: gem-agent ADR-0061 keeps analysis outside the runtime. A tool that measures does not change what it measures: a fact the subject does not record is reported as "not recorded", never filled by adding records to the subject.
- **No sending**: no receiving server. Three reasons: guarding a public endpoint is a heavy burden for a one-person organization, anyone could feed it fabricated data, and for users doing security work a tool that sends data out on its own erodes trust. The person hands the report over themselves.
- **Fixed numeric items only**: rules about what to redact grow without end. Limiting the output to numbers and known names from the start removes the need for such rules.
- **Separate from gem-usage-lens**: gem-usage-lens shows one's own spending; agent-report is what a third party attaches to a report — different users, different purpose. Transcript reading is reimplemented rather than shared as a library, so neither tool forces the other into a release.
- **Tolerant of format drift**: check the header schema; count and skip unknown record kinds; keep one known built-in tool list for every runtime (their declared names overlap almost entirely; a separate list per runtime would only move a name another runtime declares from built-in to unknown).
- **nagent is a runtime of its own**: it unites gem-agent and lagent and writes the same transcript format, but its versions are its own series and it records shell lanes and retries from its first release, so it is reported as a third runtime rather than folded into either. Its profile names are chosen by the user and cannot be narrowed to a closed set or a safe pattern, so only the backend kind is read.
- **Out of scope**: sending and a receiving server, changes to the runtimes, Claude Code transcripts, cost calculation (gem-usage-lens's job), GUI, free-text output, reading configuration files (revisited in Phase 2 only if a need shows).

## 4. Development Plan

### Phase 1: Core

- Transcript reading for both runtimes, aggregation, table and JSON output, `--runtime` / `--since` / `--sessions-dir`
- Tests use synthetic transcripts only; no real data enters the repository
- Run on the maintainer's own transcripts and check the numbers against the 2026-10-30 measurement script

### Phase 2: Features

- `--mcp-names` (small enough to be brought forward into Phase 1)
- Configuration reading, with defined items, only if using the Phase 1 output in real reports shows a need
- Execution time apart from approval waits, the operator's wait at the prompt, and the kinds of responses with several calls (added 2026-11-03; see the Discussion Log)
- The main loop's model calls one at a time, tokens per model, and retries (added 2026-11-13; see the Discussion Log)
- nagent, the runtimes' state-root variables, and refused calls with invalid arguments (added 2026-11-30; see the Discussion Log)
- Comparing versions, the first call's input, and the calls right after a load (added 2026-12-04; addendum A)
- Reading the records nagent added: why a call missed, what the prefix is made of, call times, background jobs and alarms, and the turns notices started (added 2026-12-09; addendum B)

### Phase 3: Release

- README (en/ja), CHANGELOG, AGENTS.md
- Independent pre-release verification (subagent)
- Signed and notarized release, homebrew tap, util-series integration
- Asking gem-agent and lagent to point reporters at this tool in their READMEs is done by filing an issue in each project

Phase 1 and Phase 2 can each be reviewed on their own.

## 5. Required API Scopes / Permissions

None. The tool reads only files under the user's own home directory.

## 6. Series Placement

Series: util-series
Reason: util-series already holds the lens tools that read and aggregate local data (gem-usage-lens, claude-usage-lens, …). This is not a client for an external service, so cli-series does not fit.

## 7. External Platform Constraints

No external services. Two constraints:

- **Transcript format**: lagent includes its transcript and usage-record formats in its stability promise (lagent ADR-0023). gem-agent does not state whether its transcript format is part of its promise. agent-report becomes the second consumer after gem-usage-lens; whether to make the format a promise is gem-agent's decision, requested by issue if needed. nagent does not state it either; the same applies.
- **darwin/arm64 only**: the runtimes are macOS-only, so the tool matches them. This is an exception to the util-series standard of four targets and is recorded in the series CLAUDE.md at integration.

## Addendum A: comparing versions, and the first call's input (2026-12-04)

> Status: approved (2026-12-04); implemented (moved into §2 and §4)
> Origin: the comparison before and after nagent v0.8.0 (2026-12-04) and the maintainer's instruction (2026-12-04)

### A.1 Problem Statement

When the effect of a nagent improvement (nagent RFP addendum C) was checked in the field, this tool's output was not enough, and the maintainer wrote a one-line tally on the spot. Three things were needed:

- Numbers split by the version that wrote each session.
- The distribution of each session's first main call's input (the size of the fixed part carried before anything is done).
- The cache rate of the main call right after MCP tools were loaded.

A tally written on the spot counts a little differently each time, so whether it compares with the previous numbers is uncertain. And its output gets pasted without anyone checking that it holds no free text.

### A.2 Functional Specification

- **Split by version**:
  - With a flag (for example `--by-version`; the design decides the name), sessions are split by the version written in their records, and the main items are shown for each.
  - Items shown: the number of sessions, the first call's input distribution, the main calls' count, input and cache rate, the count and cache rate of calls right after a load, and the distribution of the main calls' wait.
  - A version string is shown only when it has the shape of a version (for example `v0.8.0`); others are counted as "other".
  - How a session whose version changed on resume is handled is decided in the design.
- **The first call's input** (a new item): the distribution (p10, p50, p90) and count of the prompt tokens of each session's first main call. Shown without the version split too.
- **Calls right after a load** (a new item): the count and cache rate of the main call right after MCP tools were loaded (`mcp_advertise`). Split by version, it compares versions whose loads change the declarations with versions whose loads do not.
- **Output**: numbers and fixed words only, under the current rule, unchanged.
- **Use in the field**: run one fixed command (for example `agent-report --runtime nagent --by-version`) and paste its output. The README says so.

### A.3 Design Decisions

- **Split by version**: the unit of comparison when checking an improvement's effect is the version. Splitting by period mixes both on the day versions were switched.
- **Filter version strings by shape**: a version is a string from the records, so showing it as written would break the rule against showing free text. Only strings with a version's shape are shown.
- **No reliance on the runtimes**: all three items can be counted from the current records. The runtimes are not asked to record more (§3, kept outside the runtimes).
- **Out of scope**:
  - Cost in money (gem-usage-lens's domain).
  - Judging differences between versions as better or worse. This tool only sets the numbers side by side.

### A.4 Development Plan

- Before implementing, write how things are counted into the design: what the first call is, sessions whose version changed on resume, and what "right after a load" means. Pass one independent verification and get approval before implementing.
- Tests use synthetic records only. On the maintainer's own records, the numbers must match an independently written script that counts the same way.
- One independent verification before release.
- Update the README (English and Japanese), CHANGELOG and AGENTS.md, and move the items into §2's list of items shown.

### A.5 Dependencies and outlook

**Dependencies (other repositories' decisions; not stages of this plan)**:

- nagent has a proposal, in its RFP addendum D (2026-12-04, draft), to record for its own development the composition of the prefix, whether and why the prefix changed, and the model calls' times.
- Once nagent emits them, whether this tool reads them is decided anew and written into this RFP. Until then this tool counts by its current inference. It does not ask nagent to record anything for this tool's sake (§3).

## Addendum B: reading the records nagent added (2026-12-08)

> Status: approved (2026-12-08); its design is approved too ([design addendum B](design-addendum-b.md)); implemented (moved into §2 and §4)
> Origin: a reading of thirty days of field output (2026-12-08), and the dependency in addendum A.5

### B.1 Problem Statement

Addendum A.5 said that once nagent emitted records for its own development, whether this tool reads them would be decided anew. nagent has since emitted these:

| nagent version | Records added | nagent's own grounds |
|---|---|---|
| v0.9.0 | A new kind, `prompt_composition`. The `usage` fields `prefix`, `history`, `history_cause` and `since_prev_ms` (main calls only), and `call_ms`, `attempt_ms` and `first_chunk_ms` (every call) | nagent RFP addendum D, design §19 |
| v0.10.0 | New kinds `background` and `notice_turn` | nagent RFP addendum E, design §20.15 |
| v0.11.0 | The `usage` field `cache_write` | nagent design §21.4 |

This tool (v0.5.0) reads none of them. A reading of field output (2026-12-08, nagent, thirty days, 5,190 main calls) left three questions the current items cannot answer:

1. 255 cache misses had no rebuild to explain them. They grow once the time since the call before passes two minutes, but the current tables show how misses fall, not why. They cannot tell a miss with the prefix and the conversation both unchanged from one where either had changed.
2. The first call's input had a median of about 108 thousand tokens. What takes up that size is unknown.
3. An MCP tool call took a median of 5.2 seconds from the response to its result, and 0.6 seconds for the tool itself. The difference reads as the risk review, but the time the review's model calls took is nowhere in the output.

All three are already written in nagent's records.

Two things in the current output are also wrong:

- **"Unknown record kinds" counts records that are not anomalies**: the field output showed 65. They are the three kinds above, and the records are not broken. The number can no longer tell "the tool is behind the records" from "the records are odd".
- **Rounds per turn are miscounted**: from nagent v0.10.0, a notice from an alarm or a background job starts a turn. Not counting the notice message (it opens with `note from nagent:`) as an operator turn is right, but that turn's rounds are added to the operator turn before it. `turns.rounds_per_turn` comes out too large in sessions with notices.

### B.2 Functional Specification

nagent only. The output for gem-agent and lagent does not change.

- **Why a call missed** (records from v0.9.0): add a table that splits the main calls by facts the runtime wrote.
  - Three facts split them: whether the prefix changed since the call before (`prefix`), whether the conversation was rewritten and why (`history`, `history_cause`), and, for calls where neither changed, the time since the call before ended (`since_prev_ms`, sorted into the current time rows).
  - Each row shows the same numbers as the current tables (calls, prompt and cached tokens, hits, and the wait of a hit and of a miss).
  - A call without the fields (a record from before v0.9.0) goes in a "not recorded" row. The rows add up to the current `main_calls.calls`.
  - How the rows are divided, and which row takes a call whose prefix and conversation both changed, is decided in the design.
- **What the prefix is made of** (records from v0.9.0):
  - For each session's first prefix, the distribution of the bytes of each part of the system prompt (the nine words nagent fixed), and the count and bytes of the declarations (built-in and MCP apart).
  - The number of recompositions by cause word, and how many of them left the prefix unchanged.
- **The time of model calls** (records from v0.9.0): for each kind of call (main, risk and so on, divided as `tokens` is now), the distribution and total of the time taken, the time of the last attempt, and the distribution of the time to the first chunk. A call without the time fields is only counted.
- **Turns that notices started** (records from v0.10.0):
  - The number of `notice_turn` records by outcome word (started, held at the bound), and the longest chain.
  - A turn a notice started is counted apart from operator turns, and its rounds are not added to the operator turn before it (the fix for the miscount in B.1).
- **Background jobs and alarms** (records from v0.10.0): the number of `background` records for each event word, split by the word for who caused the event.
  - Corrected 2026-12-08. It first said "by the word for who ended it", but nagent's `by` names who caused the event, not only who ended something (design addendum B, 2.6; finding 1 of the independent verification).
- **Unknown record kinds**: the three kinds become known.
- **By version**: which of the above join the `--by-version` rows is decided in the design.
- **Output**: numbers and fixed words only, under the current rule, unchanged.
  - A word from a record (`prefix`, `history`, `history_cause`, cause words, part words, `op`, `by`, `outcome`) is matched against the set nagent fixed; one that does not match is counted as `other`.
  - `id` and `origin_session` of `background` are not read.
- **Use in the field**: the same one command as now (`agent-report --runtime nagent --by-version`), unchanged.

### B.3 Design Decisions

- **The runtimes are not changed**: only records nagent already writes are read. This tool did not ask for them (A.5; nagent design §19.15 and §20.15).
- **The current tables stay**: `after_reset`, `by_idle` and `by_prefix_age` are what this tool infers from the order of the records. For gem-agent, lagent and nagent before v0.9.0 they are the only lead, and they compare with output pasted earlier. The new table is added as another cut, by facts the runtime wrote.
- **The composition stays in bytes**: nagent counts the parts in bytes. The ratio to tokens varies with language and content (nagent design §19.12), so this tool does not convert them.
- **Before the version that began recording, "not recorded"**: a call without the fields is not counted as 0 or as "unchanged".
- **Out of scope**:
  - Cost in money, and judging the numbers as better or worse (as now).
  - The distributions of job durations and alarm lateness. If a case arises where the counts are not enough, it is decided anew.
  - `cache_write`. nagent puts a count in this field only for an OpenAI-compatible destination; on Vertex it is always 0. All field use is on Vertex, and the maintainer's own records hold no record with the field (counted 2026-12-08). No item is added without records to check its reading against.
  - Reading nagent's telemetry (the local log, OTLP, Cloud Logging).
  - The size of each MCP server, and the time of each call of an agentic_file_search child. nagent does not write them to the transcript.

### B.4 Development Plan

- Before implementing, write the design (conceptual design, detailed design, development plan). Pass one independent verification and get approval before implementing.
- The fix for the rounds miscount is its own `fix:` commit, apart from the new items.
- Tests use synthetic records only.
- On the maintainer's own records, the numbers must match an independently written script that counts the same way. Those records are thin, though (counted 2026-12-08: 41 main calls with the new fields, 13 `prompt_composition` records, no `background` and no `notice_turn`). The reading of `background` and `notice_turn` is checked against real records made with the maintainer's own configuration, without changing nagent (the same way as the pre-release check of 2026-11-30).
- On field records, the output is shaped so that the new tables' totals can be checked against the current items inside the output itself (the rows of the why-missed table against `main_calls.calls`, and so on).
- One independent verification before release.
- Update the README (English and Japanese), CHANGELOG and AGENTS.md, and move the items into §2's list of items shown.

### B.5 Dependencies

No item depends on another repository's decision. The shape of nagent's records is not part of a stability promise (§7), so when it changes, this tool follows.

---

## Discussion Log

- **Origin (2026-10-30)**: six proposals for extending gem-agent as an autonomous runtime were drafted; at the user's choice their frequencies were measured first. A read-only count over local transcripts gave no support for three of them (edit journal, background jobs, parallel calls), and real use in October was a single session.
- **What is missing**: the first framing was "a usage-measurement feature is missing". gem-agent already has audit telemetry (ADR-0035), and sending to Cloud Logging was enabled; what was missing was a place for the data to accumulate and a record of how runs were launched. The user then narrowed the point: what is missing is a way for complete third parties to provide data.
- **Third-party scale**: 429 downloads over 146 releases, recently 3–6 per release including the maintainer's own verification; 0 stars; all issues filed by the maintainer. External reports arrive outside GitHub. The value lies less in statistics than in environment facts that do not reproduce locally (one external operator ran 367 tools and 130k tokens).
- **Rejected alternatives**:
  - A stats subcommand inside gem-agent: conflicts with keeping analysis outside the runtime (ADR-0061); a separate tool was the user's proposal.
  - Automatic sending to the maintainer: see "No sending" in §3.
  - Merging into gem-usage-lens: different users and purpose.
  - Adding records to the runtimes to fill gaps: the measuring tool would change its subject — the lesson from cancelling agent-activity-lens.
- **User decisions**: name agent-report; lagent included; MCP names only on request; Phase 1 reads transcripts only; default period of the last 30 days; darwin/arm64 only.
- **When it gets used**: a standing request for data is never acted on (the agent-board precedent). The tool is tied to the moment of reporting and pointed to from each runtime's README and issue template.
- **Phase 1 check (2026-10-30)**: run on the maintainer's transcripts, every number checked against the measurement script matched — gem-agent: 1821 responses with calls, 42 with several, 497 shell calls with the same per-lane split, 2 timeouts, 333 MCP calls; lagent: 149 shell calls, 46 auto-approved / 460 escalated, 456 / 4 at the prompt, 29 empty responses.
- **Independent verification (2026-10-30)**: no pass was run when the design was fixed; the design-time and pre-release passes were run together after Phase 1, as two subagents — one on code correctness against the runtimes' writers, one on the organization's rules and lessons. Accepted and fixed: lagent's per-session facts message and both runtimes' late-return notes were counted as operator turns (turns inflated by about half on real lagent data); a non-string `access` lost its whole message; the version and model patterns admitted GCP resource paths and e-mail addresses (narrowed: a version is a tag or `git describe` output, a model id has at most one `/` and no `@`); a symlinked root read as empty; unreadable subdirectories were not counted; a timeout was matched anywhere in the output; two record kinds were missing; `mode_start` was counted per process; `/clear` was not countable (moved to `not_recorded`); the `--since` boundary produced false anomalies; unreadable decision records were miscounted; `not_recorded` now states its reason; times are UTC; a missing `--sessions-dir` is an error; README status banner removed, Documents section, `.claude/` and real-data ignores, `govulncheck` target. Accepted residue: a model id the user chose is shown as written; the README asks the user to read the `models` section before sending. Deferred to the release: the `[0.1.0]` CHANGELOG entry and the series-level record of the darwin/arm64 exception.
- **First third-party report (2026-11-03)**: one user's v0.1.0 report (30 days, gem-agent and lagent) showed far heavier use than the maintainer's: 42% of gem-agent responses held several calls, 5,766 MCP calls with a median of 9.5 s, and long tails up to 36 hours. Two of the six autonomy proposals (operator notification and parallel read-only calls) could not be decided from it: elapsed time mixes the wait at the approval prompt with execution, and nothing said which responses with several calls held only reads. Added at the user's request: run seconds that start at the call's last approval decision, the operator's wait at the prompt, and responses with several calls by kind with their sequential and at-once seconds. Read-only follows the runtimes' own `Mutating` flag (MCP and web tools are marked mutating there, so they form their own kind). The decision records were checked on the maintainer's transcripts to always name the first call awaiting its result (gem-agent 1,179, lagent 1,041, no exception); a mismatch is counted as an anomaly rather than trusted. Checked against a separate script over all local transcripts: every new number matched.
- **Independent verification of the addition (2026-11-03)**: one subagent checked the new items against both runtimes' writers and the local transcripts. Confirmed: decision records always come between the response and that call's result and name the first call awaiting it; every call gets exactly one result; the read-only list matches the runtimes' `Mutating` flags across their history; nothing new copies free text. Accepted and fixed: a shell call that names no lane runs in the read lane (lagent always, gem-agent since v0.69.0), so it now counts as a read where the version shows lanes; `ceiling_refused` marks a call as not run; the documents claimed interrupted responses were left out, but the runtimes answer every call (an interrupted one at once), so they now say such calls count with almost no time; one-shot runs deny at the prompt without asking and record it as the operator's answer, which is now stated; `if_parallel_sec` now says it assumes every call could start together. Fixed separately as a v0.1.0 defect: `connection_lost` and `window_full` were counted as unknown record kinds. Accepted residue: refusals that leave no record (gem-agent's loop-guard skip, interruption before execution, invalid arguments, unknown names) enter run seconds at almost zero; a dialog without a gate record (lifting the read-only ceiling) folds into the next operator wait; `ask_user`'s run seconds are the operator's answer time.
- **Model time, cache and retries (2026-11-13)**: the maintainer asked where gem-agent's time and cost go. A count by hand over the maintainer's own transcripts (30 days, 5 sessions outside test directories, 215 main-loop calls, almost all on one model) put 88% of the list-price cost in prompt tokens that were not served from the cache, and showed the share of cache hits falling as the time between calls grew. That is one account and one month: it says what is worth counting, not what holds elsewhere. The maintainer's use is small beside the third party's, so the count has to be something a third party can run. Added to schema 1: `tokens_by_model`, `main_calls` (the wait of each call, the time lost to retries, and tables by prompt size, after a reset, and by time since the call before) and `retries`. Everything but `retries` reads records the runtimes have written all along, so it works on transcripts that already exist.
- **The retry record and the rule against changing the runtimes (2026-11-13)**: the order of events, because the rule is at stake. In the same investigation, on the same day, the maintainer — who maintains both projects — first decided that gem-agent should write a `model_retry` record (gem-agent ADR-0116: its transcripts could not tell a wait on a rate limit from a slow answer, and two of its modes show no retry at all), and then asked for this tool to count it. The gem-agent change was made in gem-agent under its own decision record and ships in its release after v0.101.0; this tool reads the record, asks lagent for nothing and reports "not recorded" there. This tool's `retries` item is of no use until that gem-agent release exists, so this tool's release follows it. The two decisions were minutes apart and answer one question; whether that keeps the rule or bends it is the maintainer's to say, and it is written here as it happened rather than argued either way. **Ruling (2026-11-14):** the maintainer, given this account, judged that there is no conflict with the rule. Of the record, only the HTTP status (an enumerated value), the kind of call (the usage record's closed set) and the model (the model pattern) are read out.
- **Independent verification of the addition (2026-11-14)**: one subagent on this tool and one on the gem-agent record, each told to look for what is wrong. On this tool: a recount by an independent script matched every row on 2,383 gem-agent and 1,298 lagent main-loop calls, so the code did what the documents defined; the findings were about the definitions. Adopted: (1) the table "by gap" measured to the call's own end, so a slow call sorted itself into a late row — 139 of 199 calls changed row when measured to the call's start — and the documents read its rows as cache idle time; it is replaced by two tables measured to the call's start, `by_idle` and `by_prefix_age`, and the README now says the tables show how hits and misses fall and not why; (2) the wait held the operator's time at the round-limit dialog, so `round_intervention` now moves the start; (3) a session resumed by a newer build was judged by its first header, so the resume record's version and the presence of a retry record now count; (4) a retry was matched to a main call by model name, which is every call's name when no slot is set, so it is matched by the record's source instead; (5) lagent writes a cached count of 0 when the server reports none (919 of 1,298 calls on models that never reported one), now said in `not_recorded`; (6) 12 of 26 mutants of the first tests survived, because two start-movers shared a timestamp in the fixtures; the fixtures were rewritten and 13 of 13 mutants are now killed. Accepted as limits and written in the README: tool-list changes that leave no record, reload records written when nothing changed, and a call that gave up after its last attempt being absent from `main_calls`.
- **nagent (2026-11-30)**: nagent v0.1.4 lists, among its dependencies, that gem-usage-lens and agent-report learn to read its transcripts (each repository's own work; nagent RFP §4). Checked against nagent's writer (`internal/session/session.go`, design §6.3), the record kinds and fields of all three runtimes extracted mechanically from their sources (gem-agent v0.110.5, lagent v0.34.4, nagent v0.1.4), and 15 real nagent sessions. The same as gem-agent: the header and record shape, `usage`, the decision records, `model_retry`, messages and the order of results, the built-in tool names and the read-only list, the shell marker and lane parsing. Different: the versions are a series of their own, so read as gem-agent the version checks failed (no session counted as recording retries, an undeclared shell lane not taken as a read); the resume note and late-return note open with `nagent:`; the OpenAI-compatible backend writes a cached count of 0 when the server reports none, as lagent does, so in nagent's report two meanings of 0 would mix with the Vertex calls; retries add the cause `connection`, and `error` (which gem-agent also writes) was counted as other. Added at the user's decision: `--runtime nagent`; `tokens_by_backend_kind`, `main_calls.by_backend_kind` and `uses` for nagent; profile names are never read. Found while checking and fixed in the same work: lagent from v0.34.2 writes `tool_args_invalid`, which this tool counted as an unknown record kind and whose call it did not mark as not run; and the runtimes' state-root variables were not read, so a user who set one saw the transcripts reported missing. At the user's decision, the refused calls are counted (`tools.args_invalid`) and the variables are read.
- **Independent verification of the nagent design (2026-11-30)**: one subagent, told to look for what is wrong, checked the plan against the three runtimes' writers and the real transcripts. Confirmed: nagent's injected notes have had their wording since its first commit and the `!` prefix is its only other injected user message; the timeout line, lane parsing, `/clear`, `mode_start` and the usage sources match gem-agent; lanes, retry records and `tool_args_invalid` exist from nagent's first release, dev builds included; `backend_kind` is on every real usage record; `tool_args_invalid` comes between the response and the call's result and names the first call awaiting it; `uses[].model` adds nothing `modelRe` does not already hold. Adopted: a call whose arguments did not parse carries no `args`, so a shell call among them was counted in the `other` lane — it is now in no lane (lagent had the same defect); `args_invalid` counts only calls to an offered tool, and `not_recorded` says gem-agent never records one and lagent before v0.34.2 did not; `uses` is the assignment at the session's start, which a resume does not rewrite, and says so; `error` is a cause gem-agent writes too, so it is a fix to gem-agent's count as well; the leak test plants the marker in `args_error` and `tool_args_invalid.reason`; a relative state-root variable and a variable left set for a test are described; the home directory is needed only where no variable moved the transcripts. Open: the real nagent transcripts hold no retry, resume, late-return note or refused call, so those paths are checked only on synthetic transcripts.
- **Pre-release checks (2026-11-30)**: real nagent records were made in a separate state directory (`NAGENT_STATE_DIR`) from the maintainer's own configuration, without changing nagent: one session run and resumed, and one run whose main backend pointed at a closed port, which wrote four `model_retry` records with the cause `connection`. agent-report, reading them through the variable, matched a separate count on every item (sessions, resumes, turns, retries by cause, backoff, sessions recording, main calls, the resume row, calls and uses by backend kind) with no anomaly. A refused call with invalid arguments and a late-return note cannot be made on purpose, so they are checked on synthetic transcripts only. A subagent then reviewed the whole release diff, mutating the code in a copy: no high finding, no leak path. Adopted: `omitempty` dropped nagent's empty items, so they now use `omitzero` and print even when empty; a call whose arguments did not parse still widened its response to `other` in `multi_call_by_kind`, and now counts as a read (it ran nothing); `not_recorded.calls_without_usage` says that lagent and nagent write no usage record when an OpenAI-compatible server reports no token counts; the help names the state-root variables; tests now pin the order of `by_backend_kind` and the error when there is no home directory; "both runtimes" wording in this RFP.
  The second pass, on the fix alone, found that the fix itself was wrong for older lagent: before v0.34.2 a call whose arguments did not parse ran on empty arguments and left no refusal, so "ran nothing" did not hold. Reworked: only a `tool_args_invalid` record keeps a call from widening its response; a call's missing `args` reads as naming no lane (`unrecorded`), as the runtimes read an empty `access`, instead of being left out of the lanes; `calls_without_usage` is said for every runtime (gem-agent skips an empty usage the same way, though Vertex reports counts). Kept as it is, for the maintainer to decide separately: a call denied at the gate or by a hook, skipped, excluded, not advertised or refused at the ceiling still widens its response's kind (a call to an MCP tool that was never loaded makes its response `with_mcp_or_web` though it ran nothing). A third pass on the rework found only wording: the CHANGELOG now tells the eras of lagent apart and says that a shell call with empty arguments also has no `args` (in every runtime), and this list of what is kept names every refusal. A response whose calls were all refused counts as `read_only` with no seconds, which a test now pins.
- **Comparing versions and the first call's input (addendum A, 2026-12-04)**: when the effect of nagent v0.8.0 was checked in the field, the maintainer wrote a one-line tally on the spot on top of this tool's output (numbers by version, the first call's input, the cache right after a load). The same day the maintainer asked for the requirements for advancing nagent's telemetry and decided that field numbers travel by pasting this tool's output. Addendum A replaces the on-the-spot tally with items of this tool. nagent's proposal to record more for its own development (nagent RFP addendum D) stands on nagent's own reasons and was not requested by this tool; whether to read those records is decided once nagent emits them. The maintainer approved the addendum as written (2026-12-04).
- **Reading the records nagent added (addendum B, 2026-12-08)**: thirty days of field output (v0.5.0, `--by-version`) were read. They confirmed nagent v0.8.0's fix, and left questions this tool's items could not answer: why a call misses the cache when nothing was rebuilt, what the first call's input is made of, and how long the risk review takes. The records that answer them were already being written by nagent, from v0.9.0 and v0.10.0 (nagent RFP addenda D and E — added by nagent for its own reasons, not asked for by this tool); this tool only counted them as record kinds it did not know. Looking into it also showed that, in records from v0.10.0 on, the rounds of a turn that notices started were added to the operator's turn before it. The maintainer approved the scope as written (background jobs as counts only; how long a job ran, how late an alarm fired, and `cache_write` out of scope). The design went through one independent verification (twelve findings, all accepted; chapter 4 of the design). The three points put to the maintainer were each approved as written; one of them corrects a misreading in this addendum's B.2 (`by` names who caused the event, not who ended it).
- **Checking addendum B (2026-12-09)**: for the two fixes, the tests that fail on the code before the fix were written first. Eighty-two mutants, each breaking one of the main conditions, were all killed by a test (three survived at first, and tests were added). On the maintainer's own records, a recount by a script written independently from the design's text agreed with every new item. Those records held no background or notice record at all, so a real one was made without changing nagent: nagent v0.12.0's TUI was driven through a pseudo-terminal under a state root of its own (`NAGENT_STATE_DIR`) in an empty project, and one alarm was let fire. On that record too every item agreed, with no unknown record kind. Read by v0.5.0, the same record has the notice turn's rounds added to the operator's turn (rounds at most 3; after the fix the operator's turn has 2 and the notice turn 1) and five records of the three new kinds counted as unknown. The records made, the script and the maintainer's numbers are not in the repository.
- **Verifying addendum B before the release (2026-12-09)**: one sub-agent held the change since v0.5.0 against the design, the code on nagent's writing side, and this repository's rules. It found nothing high and no path for a leak. Accepted and fixed: a few hundred records with an absurd number in a time field added up beyond a float's range and the report could not be printed at all (v0.5.0 printed it), so a time is read only when it is 1 or more and fits an int64; a notice record split turns whatever the runtime, and now does so only in nagent's transcripts; two rules no test pinned got tests; the README's account of `alarm_fired` was corrected. Left as it is and put to the maintainer: the total of `notices` leaving the range of an integer on absurd values (the weakness today's token totals have). The findings are listed in chapter 4 of the design.
- **The records nagent added from v0.13.0 to v0.19.0 (2026-12-19)**: a field report of nagent v0.18.1 read by v0.6.0 counted 131 unknown record kinds. The kinds were taken from nagent's source at each tag (its `tools/work/coverage/extract` tool, then the calls whose kind is a variable by hand): `risk_cut` (v0.13.0), `title` and `title_failed` (v0.14.0), the usage source `session_title` (v0.14.0), and, in v0.19.0 released the same day, `model_switch` and the cause word `model_switch` — the last kind was missed by the extraction and found in the maintainer's own records. None is a message, so the turns do not change. Treated as fixes within the existing items, not as a new addendum: the kinds are known; `session_title` gets its own key where `other` held it; the titling call runs beside the loop (nagent design §26.5: the operator does not wait for it), so its usage record no longer moves the start of a main call's wait; one row is added to `after_reset`, `model_switch`, for the first main call after `/model` moved main to another model, backend kind or destination (a switch that changed only another use counts as `tools_or_prompt_changed`; a reason already waiting keeps the call); and `not_recorded.cut_risk_calls` says a cut risk call writes no usage record. Read only to compare, never printed: a switch's destinations (projects, buckets, origins). On the maintainer's records (93 nagent sessions, written by v0.15.0 to v0.18.1 and by builds between v0.18.1 and v0.19.0), unknown kinds went from 25 to 0 with turns, main calls and the total wait unchanged; six main calls moved out of `by_idle` and `by_prefix_age`, five to `model_switch` and one to `tools_or_prompt_changed`, all misses; the mutants of the new conditions tried by the implementer were killed by a test (three more, found by the verification below, survived until tests were added).
- **Verifying the v0.13.0–v0.19.0 change before the release (2026-12-19)**: one sub-agent traced every write path of nagent v0.18.1 and v0.19.0 and found no kind still unknown, no new injected user message, and no path for a leak. Accepted and fixed: nagent writes `history_cause: "model_switch"` on the call after every `/model` (in its code, not its design), which fell into `by_change.first_other` — it now has the row `first_model_switch`; a switch that changed only main's bucket (where attachments go) counted as `model_switch` — the bucket is no longer compared; three mutants survived (the backend kind alone, a destination of `null`, an unreadable switch before the period) — tests were added; a code comment and the README's wording (the backend kind is part of the test; on an OpenAI-compatible backend the risk judgments still run in order and nothing is cut) were corrected. A second pass on the fix alone found nothing high or medium; its four low findings (the README's account of how `first_model_switch` and `after_reset` can differ, the rows in design addendum B, a code comment, and that it is the risk use's backend that decides whether the judgments run at once) were applied.
