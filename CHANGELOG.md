# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/).

## [Unreleased]

## [0.7.0] - 2026-12-19

Read with the records nagent added from v0.13.0 to v0.19.0. On a field
report of nagent v0.18.1, v0.6.0 counted 131 of them as unknown record
kinds.

### Added

- `main_calls.after_reset.model_switch`: the first main call after nagent's
  `/model` (from v0.19.0) sent the conversation to another main model,
  backend kind or destination (the attachments bucket aside), where a miss
  is expected. The row is
  printed for every runtime, as the other rows are. A switch that changed
  only another use (risk, summary) rebuilds the tools and the prompt and
  counts as `tools_or_prompt_changed`; a switch before a call that already
  has a reason (the session's start, a compaction, a resume, a clear)
  leaves it that reason.
- `main_calls.by_change.first_model_switch` (nagent): the call after a
  `/model`, which nagent writes as having nothing to compare with (from
  v0.19.0, whatever the switch changed). It was under `first_other`.
- `not_recorded.cut_risk_calls` (nagent): from v0.13.0 the second judgment
  of a risk review is cut off when the first does not approve, and the cut
  call writes no usage record, so it is missing from `tokens`.

### Fixed

- `anomalies.unknown_record_kinds` no longer counts nagent's `risk_cut`
  (v0.13.0), `title` and `title_failed` (v0.14.0) and `model_switch`
  (v0.19.0). None of them is a message, so turns and rounds read as before.
  The title, the model settings file's name and the destinations a switch
  names (projects, buckets, server addresses) are never read into the
  report.
- nagent's automatic titling call (`session_title`, v0.14.0) is counted
  under its own source in `tokens`, `model_call_time` and
  `retries.by_source`; it was under `other`.
- That titling call runs beside the main loop, and its usage record can
  land while the next main call is in flight. It no longer moves the start
  of that call's wait, nor drops that call's retries.
- `prompt_composition.by_cause` knows nagent's `model_switch` (v0.19.0); it
  was under `other`.

## [0.6.0] - 2026-12-09

### Added

Read from the records nagent added in v0.9.0 and v0.10.0 (RFP addendum B).
Each is in nagent's report only, and prints even with nothing counted.

- `notice_turns`: the turns that notices started with no text of the
  operator's — the runtime's records by outcome (`started`,
  `held_at_bound`), the notices they carried, the longest chain, and the
  rounds per turn. They are not in `turns`.
- `main_calls.by_change`: every main call by what nagent says changed in
  its request since the main call before — nothing (`unchanged`), the
  conversation (`history_*`), the system prompt or the declarations
  (`system_changed`, `tools_changed`, `both_changed`), or nothing to
  compare with (`first_*`); `unrecorded` for a call written before nagent
  v0.9.0. A miss in `unchanged` is one the runtime gives no reason for.
- `main_calls.unchanged_by_gap`: the `unchanged` calls by the time nagent
  measured since the main call before returned.
- `prompt_composition`: nagent's records of the prefix it composed (the
  system prompt and the tool declarations) — how many, by how the prefix
  differed from the one before (`by_prefix`), by what recomposed it and
  how often that left it the same (`by_cause`), and the size of the prefix
  each session started with (`first`): the system prompt's bytes, its
  parts, and the declarations' counts and bytes, each as n / p10 / p50 /
  p90 / max. Bytes, not tokens.
- `model_call_time`: how long the model calls took as nagent measured them
  inside the call, per call source (the keys of `tokens`) — calls, those
  that carry a time, the call's length (n / p50 / p90 / max, and the
  total), the total of the attempts that answered (the difference is time
  spent on retries), and the time to the first piece of a streamed answer.
- `background`: nagent's records of background jobs and alarms, by event
  (`alarm_set`, `alarm_fired`, `job_started`, `job_stopped`, …) and for
  each event by who caused it. Counts only: how long a job ran and how
  late an alarm fired are not read.
- `not_recorded` (nagent): `main_call_changes` and `model_call_time` say
  from which nagent version the two items above have anything to read.

### Fixed

- `anomalies.unknown_record_kinds` counted the three record kinds nagent
  added from v0.9.0 on (`prompt_composition`, `background`, `notice_turn`)
  as kinds no runtime writes. They are known now.
- `turns.rounds_per_turn` (nagent): since nagent v0.10.0 notices that arrive
  with no text of the operator's start a turn of their own, and its rounds
  were added to the operator's turn before it. That turn now ends where the
  notices' turn starts. `turns.count` is unchanged.
- The Homebrew formula's description names nagent beside gem-agent and
  lagent.

## [0.5.0] - 2026-12-04

### Added

- `--by-version` adds `by_version`: one row per runtime version, with its
  sessions, first-call prompt, main calls, prompt and cached tokens, hits,
  `cached_share`, calls right after a load and their wait. A call goes
  under the version of the build writing the session when it was made, so
  a resumed session counts under each version (RFP addendum A). For
  comparing versions in the field: `agent-report --runtime nagent
  --by-version`, then paste the output.
- `main_calls.first_call_prompt_tokens`: each session's first main call's
  prompt (n / p10 / p50 / p90 / max) — the fixed part a session carries
  before anything is done.
- `main_calls.after_mcp_load`: the main call right after MCP tools were
  loaded with nothing else rebuilding the prompt — whether a load still
  costs the cache.

These are added to report schema 1; nothing was renamed or removed.

### Fixed

- A usage record whose fields have the wrong types (a number where the
  model id goes, say) was an unreadable line and out of `tokens`, yet still
  counted as a main call in `main_calls`. Both now decode it the same way,
  so it is an unreadable line and no call.
- A usage record whose `source` is present but empty is no longer counted
  as a main call toward `context` (`max_prompt_tokens_per_session`,
  `cached_share_of_prompt`) while `main_calls` left it out. It names no
  use, so both now leave it out; its tokens still count under
  `tokens.unrecorded`. Only a record with no `source` (written before the
  field existed) or `main` is the main loop's.

### Documentation

- README: `anomalies.files_without_header` is expected from nagent's
  development measuring tools, whose header-less usage files let
  gem-usage-lens count their cost; they are not agent use and must not be
  deleted.

## [0.4.1] - 2026-12-04

### Fixed

- `main_calls.after_reset`: a load of MCP tools in nagent v0.8.0 or later
  (its `mcp_advertise` record) no longer counts as
  `tools_or_prompt_changed`. From v0.8.0 nagent calls loaded tools through
  `mcp_call` and its declarations and system prompt stay as they were, so
  the call after a load repeats the one before it and is sorted by time.
  A session resumed by another build follows the build writing it; a
  nagent build whose version is not a release tag keeps the older rule.
- Calls through nagent's `mcp_call` (v0.8.0) count as calls of the MCP tool
  they reached — under `tools.mcp`, with their times — instead of as calls
  to an unknown name. The approval records that name the tool now match the
  call, so they no longer count as `anomalies.unmatched_decisions` and the
  call's run time and the wait at the prompt are measured. A call that
  reached no tool counts under `tools.builtin.mcp_call`; its record
  `mcp_call_unresolved` is a known kind, and like an unparsable call it
  does not change its response's kind. `mcp_call` is a `with_mcp_or_web`
  call.
- nagent's runbook tools (`runbook_options`, `propose_runbook`,
  `save_runbook`) and the worker child's `report_result` and `submit_task`
  are known built-ins instead of unknown names; `save_runbook` waits on the
  operator and is not a read-only call.
- nagent's intake records — the evaluator calls its worker makes when it
  takes in a task, written to a file with no session header — were skipped
  as `anomalies.files_without_header`, so their tokens were missing. Their
  usage now counts under `tokens.intake` and in the token tables by model
  and by backend kind; they are not sessions.
- `approvals.gate.by_source`: nagent's `unattended` (the gate of a one-shot
  or worker run, which asks no one) is its own source instead of `other`.

## [0.4.0] - 2026-11-30

### Added

- nagent, the runtime that unites gem-agent and lagent, as a third runtime:
  `--runtime nagent` (and in `all`), transcripts under
  `~/.local/state/nagent/sessions` or `NAGENT_STATE_DIR`. Its shell calls
  that name no lane count as reads and its sessions as recording retries
  from its first release; its resume and late-return notes do not start a
  turn; `not_recorded` says that its OpenAI-compatible backend cannot tell
  "nothing cached" from "no count reported".
- For nagent: `tokens_by_backend_kind`, `main_calls.by_backend_kind` (the
  main calls by the kind of backend that served them, so an
  OpenAI-compatible server's unreported cache counts stay apart from
  Vertex's), and `uses` (per use, the sessions by kind of backend and by
  model). nagent's profile names, GCP project and location are never read.
- `retries.by_cause` keeps `connection` (nagent: a dropped connection to an
  OpenAI-compatible server) apart from `other`.

### Fixed

- `not_recorded.calls_without_usage`: a model call whose response carried
  no token counts (in practice an OpenAI-compatible server that ignores
  `include_usage`) leaves no usage record and is missing from `tokens` and
  `main_calls`.
- `retries.by_cause` counted gem-agent's `error` (a failed attempt with no
  HTTP status, which nagent writes too) as `other`; it is now its own cause.
- lagent from v0.34.2 writes `tool_args_invalid` when it answers a call whose
  arguments did not parse without running it. The record was counted as an
  unknown record kind and the call entered `run_sec`; it is now a known kind,
  the call counts as not run, and `tools.args_invalid` counts such calls.
  A refused call no longer widens its response's kind in
  `multi_call_by_kind`. `not_recorded` says that lagent before v0.34.2 and
  gem-agent write no such record.
- A shell call with no `args` in the record was counted in the `other`
  lane; it is now `unrecorded`, a call that named no lane, as every
  runtime's `ParseLane` reads it. The runtimes leave `args` out both when
  the arguments were empty (all runtimes) and when they did not parse
  (lagent, nagent): lagent before v0.34.2 then ran the call in the read
  lane, while later lagent and nagent refuse it.
- The default transcript location now follows `GEMAGENT_STATE_DIR` and
  `LAGENT_STATE_DIR`, the variables the runtimes move their state with. A
  user who had set one saw that runtime reported `missing`.

### Changed

- `make package` runs `make vuln` (`govulncheck ./...`) first and stops on a
  finding, so a release cannot be built past one. The target existed; nothing
  ran it on the way to a release.
- The home directory is needed only for a default location that no
  state-root variable moved, and `--help` names those variables.

## [0.3.0] - 2026-11-14

### Added

- `main_calls`: the main loop's model calls taken one at a time — the
  seconds each kept the operator waiting, the seconds lost to retries, and
  tables of calls, prompt and cached tokens, cache hits and waits: by prompt
  size, after whatever reset the prompt (session start, compaction, resume,
  clear, a change of tools or system prompt), and by how long ago the call
  before ended (`by_idle`) and started (`by_prefix_age`). It reads records
  the runtimes have always written, so it works on transcripts that already
  exist.
- `tokens_by_model`: calls and tokens per model, beside the existing
  per-source `tokens`.
- `retries`: backoff retries of model calls by status, by kind of call and by
  model, with the seconds of backoff. gem-agent records a retry from v0.102.0
  and lagent does not; `sessions_recording` says how many sessions could hold
  one, and `not_recorded` says the rest.
- `not_recorded` for lagent now says that a cached count of 0 may mean the
  server reported none.

## [0.2.0] - 2026-11-03

### Added

- `run_sec` per built-in tool and for MCP calls: the time from the call's
  last approval decision to its result, leaving out the risk review and the
  wait at the prompt; calls that did not run are left out.
- `approvals.gate.operator_wait_sec`: how long approval prompts waited for
  the operator's answer.
- `tools.multi_call_by_kind`: responses with several calls by kind
  (`read_only`, `with_mcp_or_web`, `other`), with the seconds their calls
  took one after another and would have taken at once.
- `anomalies.unmatched_decisions`: decision records that do not name the
  call awaiting its result.

These fields are added to report schema 1; nothing was renamed or removed.

### Fixed

- gem-agent's `connection_lost` and `library_log` and lagent's
  `window_full` records were counted as unknown record kinds.
- A shell lane written in another case or with surrounding space (`"Read"`)
  was counted as `other`, and an empty one as `other` rather than
  `unrecorded`; lanes are now read the way the runtimes read them.

## [0.1.0] - 2026-10-30

### Added

- First release. Command line: `--runtime`, `--since`, `--json`,
  `--mcp-names`, `--sessions-dir`, `--version` (and `version`);
  darwin/arm64 only.
- Transcript reading for gem-agent and lagent (schema 2), tolerant of torn
  and unreadable lines and of model-written arguments of the wrong type; the
  sessions root may be a symbolic link, links below it are not followed, and
  unreadable directories are counted.
- Aggregation into a fixed report (sessions, turns, context, tokens, tools,
  shell lanes, approvals, interventions, modes, anomalies), with the facts
  the transcripts do not hold listed under `not_recorded` with their reason.
  Strings from a transcript reach the report only as members of a closed set;
  version and model names are held to narrow patterns. Turns exclude the
  messages the runtimes inject. Report times are UTC.
- Table and JSON output from the same data; the table walks the JSON.
