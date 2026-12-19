# agent-report

A usage summary of [gem-agent](https://github.com/nlink-jp/gem-agent),
[lagent](https://github.com/nlink-jp/lagent) and
[nagent](https://github.com/nlink-jp/nagent) sessions, made on your own
machine for you to attach to a report.

[日本語版 README](README.ja.md)

## Why

When you report a problem with gem-agent, lagent or nagent, the maintainer cannot see
how large your setup is or how you use it — and your session transcripts hold
your own work, so you cannot simply send them. agent-report reads those
transcripts and prints a fixed set of numbers: session counts, rounds per turn,
context size, per-tool call counts and durations, approval decisions, MCP
server and tool counts.

- **Numbers only.** No conversation, command, path, declared purpose or other
  free text from a transcript appears in the output. Built-in tool names are
  matched against a known list; anything else is counted as "other". MCP
  server names appear only with `--mcp-names`.
- **Nothing is sent.** The tool has no network access. You read the output,
  then hand it over yourself.
- **Read only.** Transcripts are never written, moved or deleted.
- **What is not recorded is said to be not recorded.** For example, how a run
  was launched (`-p`, `--auto`) is not in the transcripts, so the report says
  so, and says why.

## Install

```sh
brew install nlink-jp/tap/agent-report
```

Or download `agent-report-v<version>-darwin-arm64.zip` from the
[releases page](https://github.com/nlink-jp/agent-report/releases) — Developer ID
signed and Apple-notarized.

## Usage

```sh
agent-report                          # all three runtimes, last 30 days, as a table
agent-report --runtime lagent --since all
agent-report --json > report.json     # the same items as JSON
agent-report --runtime nagent --by-version   # compare versions: paste this output
agent-report version                  # same as --version
```

| Flag | Default | Meaning |
|---|---|---|
| `--runtime gem-agent\|lagent\|nagent\|all` | `all` | Runtime to report on |
| `--since <n>d\|YYYY-MM-DD\|all` | `30d` | Period to count (a date is midnight in your local time) |
| `--json` | off | Emit JSON instead of the table |
| `--mcp-names` | off | Include call counts per MCP server name |
| `--by-version` | off | Add `by_version`: the main calls split by the version that wrote them |
| `--sessions-dir <path>` | each runtime's default | Read transcripts from another directory (single `--runtime` only) |
| `--version` | | Print the version |

Default transcript locations: `~/.local/state/gem-agent/sessions`,
`~/.local/state/lagent/sessions` and `~/.local/state/nagent/sessions`. When
you moved a runtime's state with its variable (`GEMAGENT_STATE_DIR`,
`LAGENT_STATE_DIR`, `NAGENT_STATE_DIR`), the default is `sessions`
under it, as the runtime itself reads it; `--sessions-dir` still wins. A
relative value is read from the directory you run agent-report in, which
may not be where the runtime ran. The runtimes use these variables to keep
test runs apart, so in a shell where one is still set for a test, the
report counts that test's sessions. A
runtime whose default location does not exist is reported as `missing`; a
`--sessions-dir` that does not exist is an error.

Exit codes: `0` success, `1` runtime error, `2` usage error.

## What the report holds

At the top: `schema` (the report format version), `tool`, `tool_version`, and
`period` (`since` and `until`, in UTC — the report does not carry your time
zone). Then, per runtime:

| Section | Items |
|---|---|
| `transcripts` | `found` or `missing` (the path itself is never printed) |
| `sessions` | sessions with activity in the period, resumes |
| `versions`, `models` | sessions per runtime version and per model |
| `turns` | operator turns and rounds per turn (n / p50 / p90 / max) |
| `notice_turns` | nagent only: the turns that notices of a background job or an alarm started with no message of yours — the runtime's records by outcome, the notices they carried, the longest chain, and rounds per turn. They are not in `turns` |
| `background` | nagent only: background jobs and alarms, counted by event and, for each event, by who caused it |
| `context` | largest prompt per session, cached share of prompt, compactions |
| `tokens` | calls and tokens per call source (main loop, risk review, …). For nagent this includes `intake`, the evaluator calls its worker makes when it takes in a task: they are written to a file of their own with no session header, counted here and in the other token tables but not as sessions. From v0.14.0 it includes `session_title`, the one call that gives a session its title |
| `tokens_by_model` | the same calls and tokens per model the runtime asked |
| `tokens_by_backend_kind` | nagent only: the same calls and tokens per kind of backend (`vertex`, `openai`) |
| `uses` | nagent only: for each use (`main`, `risk`, `summary`, `librarian`), how many sessions started with it on each kind of backend, and on which model — your profile names are never read. It is the assignment at the session's start: a session resumed with another one keeps it here, while `tokens_by_backend_kind` follows the calls. A session from a build that did not record its assignment counts under `unrecorded` |
| `main_calls` | the main loop's model calls one at a time: seconds each kept you waiting, seconds lost to retries, and — by prompt size, by what reset the prompt, and by how long ago the call before ended and started — calls, prompt and cached tokens, cache hits, and the wait of a hit and of a miss (for nagent also by kind of backend, and by what the runtime says changed in the request since the call before) |
| `prompt_composition` | nagent only: what the fixed start of every request is made of — the system prompt by part and the tool declarations, in bytes, as each session started with it — and how often it was recomposed, by cause |
| `model_call_time` | nagent only: how long the model calls took as the runtime measured them inside the call, per call source — the call's length, the time lost before the attempt that answered, and the time to the first piece of a streamed answer |
| `retries` | backoff retries of model calls by status, by kind of call and by model, the seconds of backoff, and how many of the sessions come from a build that records retries at all |
| `tools` | responses with calls, responses with several calls (and, by kind, their calls and the seconds they took one after another and would have taken at once), calls and elapsed / run seconds per built-in tool, calls to unknown names, calls answered without running because their arguments did not parse (`args_invalid`: a call to a tool the model was offered; lagent records it from v0.34.2, nagent always, gem-agent never — see `not_recorded`), MCP calls / servers / tools / elapsed / run seconds. A call through nagent's `mcp_call` (from v0.8.0) counts as a call of the MCP tool the runtime routed it to, whether that tool then ran or was refused, like a call made by that tool's name; one routed to no tool (no such server or tool, arguments that did not parse or are not an object, or no answer before the session ended) counts under `mcp_call` |
| `shell` | shell calls per lane (read / write / operator / unconfined / unrecorded / other — `unrecorded` is a call that named no lane, including one whose arguments did not parse), timeouts |
| `approvals` | auto-approve decisions by tier, approval-prompt decisions by source, seconds spent waiting for your answer at the prompt, hook denials |
| `interventions` | round-limit and loop interventions |
| `modes` | sessions that started with auto-approve or read-only (counted once per session, resumes included), mode changes |
| `empty_model_responses` | model responses that came back empty |
| `not_recorded` | facts the transcripts do not hold, each with the reason |
| `anomalies` | unreadable directories, files and lines, missing headers, unsupported schema, unknown record kinds, unmatched tool results, approval decisions that name a call other than the one awaiting its result. Missing headers are expected from nagent's development measuring tools, run in its repository (`tools/work/`): they write their paid model calls' usage, with no header, into nagent's sessions so that gem-usage-lens counts the cost. Those calls are measurements, not agent use, so they are left out of the tokens and counted here; do not delete the files, or gem-usage-lens loses the cost |
| `by_version` | only with `--by-version`, after `anomalies`: one row per version — see below |

Strings from a transcript appear only when they belong to a closed set: an
enumerated value the runtimes write, a known built-in tool name, or a
version, model or MCP server name that matches a narrow pattern — a version
is a release tag or `git describe` output (a bare commit hash is shown as
`dev`), a model is an id with at most one publisher prefix (`google/…`).
Anything else is counted under `other` (or `unrecorded` when the field is
absent). A model id you chose yourself is shown as you wrote it, so read the
`models`, `tokens_by_model`, `retries.by_model` and (nagent) `uses` sections
before you send the report.

Turns start at a message you typed; the messages the runtimes inject (session
facts, resume notes, `!` shell escapes, notes about interrupted calls) do not
start one. In nagent (from v0.10.0) a notice that a background job ended or
an alarm fired can start a turn while you are away: that turn is counted in
`notice_turns`, not in `turns`, and it ends the turn of yours before it. A
notice that arrives together with your next message is part of your turn.

The runtimes run the calls of one model response one after another. A call's
elapsed seconds run from the end of the previous call in that response (from
the response itself for the first call) to the call's result, so they include
time spent waiting for an approval or for your answer to `ask_user`.

Run seconds start instead at the call's last approval decision, when it had
one, so they leave out the risk review and the wait at the prompt; a call
that did not run (denied at the prompt or by a hook, or skipped) is left out
of them. `ask_user` has no approval, so its run seconds are the wait for your
answer. `operator_wait_sec` is the other side: from the call's start (or its
auto-approve decision) to your answer at the prompt, whether you approved or
denied.

A one-shot run (`-p`) denies at the prompt without asking you. gem-agent and
lagent record that as your answer; since how a run was launched is not
recorded, those denials sit in `operator_wait_sec` as waits of almost
nothing. nagent records it as `unattended` (so do its worker's runs): those
denials are counted under that source and are not waits.

`multi_call_by_kind` sorts the responses with several calls into
`read_only` (built-in tools the runtimes mark as changing nothing,
read-lane shell calls — including a shell call that names no lane, which
runs in the read lane; a call the runtime refused because its arguments did
not parse, or a call through nagent's `mcp_call` that named no tool, ran
nothing and does not change a response's kind), `with_mcp_or_web` (those
plus MCP, `mcp_call`, `web_fetch` or `web_search` calls) and `other`. For each kind, `sequential_sec` adds up the
run seconds of every call and `if_parallel_sec` adds up only each response's
longest call — what the calls would have taken had they run at once,
assuming they would not slow one another and could all start together (a
call that needs a tool loaded by an earlier call in the same response could
not). The runtimes answer every call, an interrupted one at once, so it
counts with almost no time; only a response whose results are missing
(the runtime stopped mid-response) is left out, so these responses can add
up to fewer than `multi_call_responses`.

`main_calls` looks at where the model's time and the prompt tokens went. A
call starts at the record that ended the work before it — the message it
answers, a compaction, a round-limit decision, or another model call (but
not nagent's titling call, which runs beside the loop: the next turn can
start while it is still out) — and ends at its own usage record, so its wait is the model's time, with any
retry inside it. A call is a *hit* when at least half of its prompt was
served from the provider's cache. The same calls are sorted several ways,
and every row is printed even when empty:

- `by_prompt_size` — every call, by the size of its prompt
  (`under_100k` … `600k_and_over`).
- `after_reset` — calls whose prompt could not have been sent before, where
  a miss is expected: the session's first (`session_start`), the first after
  a `compaction`, a `resume` or a `clear`, and the first after the tool list
  or the system prompt changed (`tools_or_prompt_changed`), and in nagent
  from v0.19.0 the first after `/model` sent the conversation to another
  main model, backend kind or destination (`model_switch`; the bucket
  attachments go to does not count, as the cache does not depend on it; a
  switch that changed only
  another use rebuilds the tools and the prompt, so it counts as
  `tools_or_prompt_changed`; a switch before a call that already has one
  of the other reasons leaves it that reason). From nagent
  v0.8.0, loading an MCP server's tools changes neither — they are called
  through `mcp_call` — so a load there is not a reset; a reload still is.
- `by_idle` and `by_prefix_age` — all the other calls, which repeat what the
  main call before them sent, by how long ago that was when they started
  (`under_30s` … `900s_and_over`). `by_idle` counts from the end of the call
  before: the time between the two calls (tools, approvals, you).
  `by_prefix_age` counts from its start: the same plus how long that call
  took. Neither includes the call's own length, so a slow call does not move
  itself down the table.
- `by_backend_kind` (nagent only) — every call, by the kind of backend that
  served it (`vertex`, `openai`). An OpenAI-compatible server may report no
  cached count at all, which reads as a miss, so look at its hits apart from
  Vertex's.
- `by_change` (nagent only) — every call, by what nagent says changed in its
  request since the main call before. From v0.9.0 nagent compares the two
  requests itself and writes the answer on the call's record, so this is
  the runtime's own account, where `after_reset` is this tool's reading of
  the records around the call. The rows run from "nothing changed" to "all
  of it is new":
  - `unchanged` — the system prompt, the tool declarations and the
    conversation so far are the same.
  - `history_compaction`, `history_unknown`, `history_other` — the system
    prompt and the declarations are the same and the conversation was
    rewritten: by a compaction, by something nagent could not name, or with
    a cause this tool does not know.
  - `system_changed`, `tools_changed`, `both_changed` — the system prompt,
    the declarations, or both changed. They come first in the request and a
    cache serves only what matches from the start, so a call is here
    whatever happened to its conversation.
  - `first_start`, `first_resume`, `first_clear`, `first_model_switch`,
    `first_other` — nothing to compare with: the first call of a session,
    after a resume, after a clear, after a `/model` (from v0.19.0; nagent
    forgets the request it compares with at every switch, even one that
    left main as it was, and the switch's cause replaces the one before it,
    so this row can hold calls that `after_reset` counts under another
    row: `tools_or_prompt_changed`, or the reason already waiting when the
    switch came after a start, a compaction, a resume or a clear).
  - `unrecorded` — a call written before nagent v0.9.0. `other` — words, or
    a pair of words, nagent does not write.

  The rows add up to `main_calls.calls`. A miss in `unchanged` is a miss the
  runtime's side gives no reason for.
- `unchanged_by_gap` (nagent only) — the `unchanged` calls, by the time
  nagent measured from the return of the main call before to the sending of
  this one (`under_30s` … `900s_and_over`, then `unrecorded` for a call
  that carries no such time). It shows whether the misses with no reason
  are the ones that waited. `by_idle` sorts by the same gap as this tool
  reads it from the records' timestamps, so the two need not agree row by
  row.

Two more items cut across those tables rather than sharing their calls out:

- `first_call_prompt_tokens` — the prompt of each session's first main call
  (n / p10 / p50 / p90 / max): what a session carries before anything is
  done, plus your first message. It is the session's own first call, so a
  session whose first call came before the period is not in it. A first
  call the runtime wrote no usage record for (it gave up after its last
  retry, or the server returned no token counts) is invisible, and the
  second call stands in for it.
- `after_mcp_load` — the main call right after MCP tools were loaded, when
  nothing else (a compaction, resume, clear, reload or directory grant)
  rebuilt the prompt since the call before. Comparing it across versions
  shows whether a load still cost the cache. lagent writes no load record,
  so it shows 0.

These tables show how hits and misses fall; they do not say why. The
providers do not document how long a cached prompt is kept, and a miss in a
late row and a miss in an early one are both just misses. `by_change` says
what nagent compared, not how the provider keeps its cache. Three things the
transcripts cannot show limit them further: some changes to the tool list
leave no record (lagent's `mcp_load`, a tool gem-agent stops advertising),
so their calls sit in the time tables as plain misses; gem-agent writes its
reload records whether or not anything changed; and lagent writes a cached
count of 0 both when nothing was cached and when the server reported no
count, so a lagent "miss" may be a call whose cache use is unknown; nagent
does the same on an OpenAI-compatible backend.

The runtimes write no usage record at all for a model call whose response
carried no token counts — in practice an OpenAI-compatible server that
ignores `include_usage` (lagent, nagent) — so such calls are absent from
`tokens` and `main_calls`; `not_recorded.calls_without_usage` says so.
nagent's own items (`tokens_by_backend_kind`, `uses`,
`main_calls.by_backend_kind`, `main_calls.by_change`,
`main_calls.unchanged_by_gap`, `notice_turns`, `background`,
`prompt_composition`, `model_call_time`) are printed even when empty, and
left out of the other runtimes' reports.

`retry_sec_total` is the part of `wait_sec_total` spent before the attempt
that answered began — the refused attempts and the backoff after each.

`retries` can only count what the runtime wrote. gem-agent records a retry
from v0.102.0, nagent in every release; lagent does not. `sessions_recording` says how many of the
counted sessions could hold a retry record (started or resumed by such a
build), so a zero in `retries.count`, `main_calls.calls_with_retry` or
`main_calls.retry_sec_total` beside `sessions_recording: 0` means "not
recorded", not "none". A call that gave up after its last attempt is in
`retries` and in nothing under `main_calls`: the runtimes write no usage
record for it. Only a retry's cause (an HTTP status, `connection` for a dropped connection
to an OpenAI-compatible server, or `error`), the kind of call and the model
are read; nothing else of the record is printed.

### What nagent's newer records add

From v0.9.0 nagent writes more about each request and each call, and from
v0.10.0 about its background jobs and alarms. The items below are read from
those records and are in nagent's report only. A session written by an older
nagent has none of them; `not_recorded.main_call_changes` and
`not_recorded.model_call_time` say so in the report itself.

`prompt_composition` looks at the part of a request that comes before the
conversation: the system prompt and the tool declarations. nagent writes a
record of it before a session's first main call, and again before the first
main call after anything recomposed it.

- `records` counts them. `by_prefix` sorts them by how the result differed
  from the one sent before (`first`, `same`, `system`, `tools`, `both`).
- `by_cause` sorts them by what recomposed it (`start`, `resume`, `clear`,
  `mcp_reload`, `mcp_settings`, `skills_reload`, `grant`, `mcp_load`, and
  from v0.19.0 `model_switch`), with
  `prefix_same` — how many of those left it exactly as it was. A record
  that names two causes counts under both, so the causes can add up to more
  than `records`.
- `first` is the size each session started with: the system prompt
  (`system_bytes`), its parts under nagent's names (`security`, `base`,
  `project_instructions`, `skills`, `memory`, `mcp_servers`, `mcp_forms`,
  `mcp_trigger`, `other`; `unlisted` adds up parts this tool has no name
  for), and the declarations (`decl_builtin` and `decl_mcp` are how many,
  the `_bytes` items their size), each as n / p10 / p50 / p90 / max.

Read `first` with three things in mind. The sizes are bytes, not tokens.
Each distribution is taken on its own, so the parts' medians do not add up
to the median of `system_bytes`. And it is the session's own first prefix: a
session that began under an older nagent and was resumed by a newer one is
not in it, while a session whose first call failed, or whose server returned
no token counts, still is — the record is written before the call.

`model_call_time` is nagent's own clock on each model call, per call source
(the keys of `tokens`). `calls` is the same number as in `tokens`; `timed`
is how many of them carry a time, and the rest is taken from those.
`call_sec` runs from the start of the call to its return, retries and
backoff included. `attempt_sec_total` adds up only the attempt that
answered, so `call_sec_total` minus it is time spent before that attempt
began. `first_chunk_sec` is the time to the first piece of a streamed
answer; its `n` is the calls that streamed.

Some calls carry no time: every call before v0.9.0, a call that failed and
wrote no usage record, and `agentic_file_search`, whose record is the sum of
its child calls. `web_search` and `web_fetch` have a call time and no first
chunk. `main_calls.wait_sec` is another measure of the main loop's calls —
this tool's, from the end of the work before the call to its usage record —
and so the longer of the two.

`background` counts nagent's records of background jobs and alarms: how
often each thing happened, not how long a job ran or how late an alarm
fired. `by_op` is keyed by the event (`alarm_set`, `alarm_fired`,
`alarm_cancelled`, `job_started`, `job_ended`, `job_stopped`,
`job_timed_out`, `job_failed`, `swept`), and under each event `by` says who
caused it, in nagent's words. The model sets an alarm and starts a job, so
an alarm set, an alarm fired and a job started carry `model`; a cancel, a
stop, a timeout and a sweep carry who ended the thing (`model`, `operator`,
`session_end`, `clear`, `timeout`, `ceiling`, `startup_sweep`). A job that ended or failed by itself names no
one and counts under `none`.

`notice_turns` counts the turns those notices started. `by_outcome` is the
runtime's records: `started`, or `held_at_bound` where nagent held the
notices back rather than chain another turn. `notices` adds up the notices
the started turns carried, `max_chain` is the longest run of such turns one
after another, and the `n` of `rounds_per_turn` is the turns counted.

From v0.13.0 to v0.19.0 nagent added four record kinds. None of them is a
message, so none starts or ends a turn; they are known, so they are not in
`anomalies.unknown_record_kinds`.

- `title` and `title_failed` (v0.14.0): a session's title, and an automatic
  titling that gave none. The title is your words and is never read. The
  titling call itself is a usage record with the source `session_title`.
- `risk_cut` (v0.13.0): the risk review now runs its two judgments at once
  (when the risk use's backend is Vertex; on an OpenAI-compatible one, or
  when the second request cannot be built, they still run one after the
  other and nothing is cut) and cuts the second off when the
  first does not approve. The cut call
  writes no usage record, so it is missing from `tokens`;
  `not_recorded.cut_risk_calls` says so.
- `model_switch` (v0.19.0): the conversation moved to another model, with
  `/model` or on a resume. Only its cause and, for the main use, whether
  the model, the backend kind or the destination changed are read; the model settings
  file's name and the destinations (projects, buckets, server addresses)
  are never printed.

### Comparing versions (`--by-version`)

To check whether a new runtime version changed cost or cache use, run one
command and paste its output:

```sh
agent-report --runtime nagent --by-version
```

`by_version` has one row per runtime version: its sessions, first-call
prompt (as above), main calls with their prompt, cached tokens, hits and
`cached_share`, `after_mcp_load`, and the wait of its calls. Each call goes
under the version of the build writing the session when it was made — the
header's, then each resume's — so a session resumed by another version
counts under each. That is why the rows' `sessions` need not add up to
`sessions.count`: above it for resumed sessions, below it for sessions with
no main call's usage in the period. Versions show as in `versions` (a
release tag or `git describe` output; else `dev`, `other`, `unrecorded`),
oldest release first. With the flag and nothing to count, `by_version` is
an empty list.

The table and `--json` are drawn from the same data; the table is the JSON
laid out as indented lines.

## Supported platform

macOS on Apple Silicon only, like the runtimes whose transcripts it reads.

## Build

```sh
make build    # outputs dist/agent-report
make test
make vuln     # govulncheck
```

## Documents

- [RFP](docs/en/agent-report-rfp.md) — the specification and the decisions behind it
- [Design: comparing versions](docs/en/design-addendum-a.md) — how `--by-version`, `first_call_prompt_tokens` and `after_mcp_load` count
- [Design: nagent's newer records](docs/en/design-addendum-b.md) — how `by_change`, `prompt_composition`, `model_call_time`, `background` and `notice_turns` count

## License

MIT — see [LICENSE](LICENSE).
