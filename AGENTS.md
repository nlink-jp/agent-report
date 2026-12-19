# AGENTS.md — agent-report

## What this is

A util-series CLI that reads the session transcripts of gem-agent, lagent and
nagent (the runtime that unites the two) on the user's machine and prints a fixed set of numeric items — a usage
summary a third party can inspect and attach to a report. It sends nothing and
emits no free text from the transcripts.

## Build & test

```sh
make build    # → dist/agent-report (signed when a Developer ID cert is present)
make test     # or: go test ./...
make vet
make vuln     # govulncheck; `make package` runs it first and stops on a finding
make package  # darwin-arm64 zip + notarization (release only)
make verify-release
```

## Structure

```
main.go                       version injection, calls cmd.Execute
cmd/root.go                   flags, default transcript locations, wiring
internal/transcript/          JSONL reading (read only; no line limit)
internal/aggregate/report.go  the report's shape — field order is print order
internal/aggregate/aggregate.go  counting; the closed sets live here
internal/aggregate/maincalls.go  main_calls and retries, with their buckets
internal/aggregate/nagentrecords.go  nagent's v0.9.0+ records: composition,
                              call time, background, notice turns
internal/render/              JSON, and the table drawn by walking that JSON
docs/{en,ja}/    RFP; design-addendum-a (--by-version, first call, after load);
                 design-addendum-b (the records nagent added from v0.9.0)
scripts/         codesign / notarize / brew — vendored byte-identical
                 from nlink-jp/.github templates; do not edit here
```

## Inputs

- gem-agent: `~/.local/state/gem-agent/sessions/**/*.jsonl`
- lagent: `~/.local/state/lagent/sessions/**/*.jsonl`
- nagent: `~/.local/state/nagent/sessions/**/*.jsonl`

When a runtime's state-root variable (`stateRootEnv` in `cmd/root.go`) is set
and not empty, its transcripts are under `<cleaned value>/sessions` instead —
the runtimes' own `statedir.Root`. Tests clear these variables (`setHome`) so
they never read the machine's real transcripts.

All three are JSONL with a `session` header record (`schema` 2) followed by
records of the form `{"ts", "kind", "data"}`. lagent includes this format in
its stability promise (lagent ADR-0023); gem-agent and nagent do not state
whether they do, and gem-usage-lens is their other consumer.

## Gotchas

- **darwin/arm64 only** — an exception to the util-series four-target
  standard, because the runtimes are macOS-only (RFP §7).
- **`--version` and `version` print the same line** — `brew test` runs
  `--version`; a test pins both.
- **Exit codes** — 0 success, 1 runtime error, 2 usage error.
- **gem-agent tool-call ids collide within a session** (short Vertex ids) —
  identify a call by file and position, not by id.
- **Launch mode is not recorded** by either runtime (`-p`, `--auto`,
  `--allow`); report it as not recorded.
- **Closed sets, not redaction.** A string from a transcript reaches the
  report only as an enumerated value, a name on `BuiltinTools`, or a name
  that matches `versionRe` / `modelRe` / `serverRe`; else `other`. The
  patterns are deliberately narrow (a version is a tag or `git describe`
  output; a model id has at most one `/` and no `@`) — a character-set
  pattern let GCP resource paths and e-mail addresses through. A model id
  the user chose is still shown as written; that residue is accepted and the
  README tells the user to read the `models` section before sending. A new
  report item that needs a string must fit one of these. The leak test in
  `cmd/root_test.go` plants a marker in every free-text field of a gem-agent
  and a lagent transcript, including values a looser pattern would pass —
  extend it when a new field is read. Mutating `modelRe` back to a
  character-set pattern, or passing an unknown lane through, makes it fail.
- **New runtime record kinds** show up as `anomalies.unknown_record_kinds`;
  add the kind to `knownKinds` (and count it if it matters).
- **nagent's intake records** (worker, from its v0.6.0, design §15.7):
  `<project>/worker/<id>.jsonl` with no `session` header, holding only
  `intake` records (task identifiers — never decoded) and `usage` records
  with source `intake`. `isIntake` recognises such a header-less nagent
  file (only those two kinds, at least one `intake`) and `Add` counts its
  usage through `addTokens` — tokens, by model, by backend kind — without
  a session, turns or main calls. Any other header-less file stays
  `anomalies.files_without_header`. The worker's child sessions in the
  same directory carry a header and are ordinary sessions.
- **nagent's measuring tools** (`tools/work/intakemeasure`,
  `tools/work/mcpgroup-pick` in the nagent repository) write header-less
  files of only `usage` records (sources `intake`, `main`) into nagent's
  sessions, under project names of their own, so that gem-usage-lens
  counts the paid calls. They are development measurements, not agent use:
  they stay `anomalies.files_without_header` and out of the tokens — do
  not widen `isIntake` to take them (it requires an `intake` record).
  README tells the reader not to delete them.
- **nagent's runbook and worker tools**: `runbook_options`,
  `propose_runbook`, and the worker child's `report_result` and
  `submit_task` are not Mutating (read-only kind); `save_runbook` waits
  on the operator like `ask_user` and is left out of `readOnlyTools`.
- **New built-in tools** in either runtime show up as
  `tools.unknown_name_calls`; add the name to `BuiltinTools`. Models also
  invent names (`default_api:write_file`, `mcp__web-fetch` with no tool) —
  those stay unknown.
- **Elapsed seconds**: both runtimes run a response's calls sequentially and
  write results in call order, so results are matched to calls in order and
  a call's time runs from the previous result (from the response for the
  first call). It includes approval waits; `ask_user` can show hours.
- **Run seconds and operator waits** rely on the order the runtimes write
  today: `auto_decision` and `gate_decision` (and `hook_denied`,
  `tool_skipped`, `tool_excluded`, `tool_not_advertised`) come after the
  response and before the result, and name the first call still awaiting its
  result. Run starts at the call's last decision; a denied or stopped call has
  none. A decision naming any other call is counted as
  `anomalies.unmatched_decisions` and changes nothing — if that count rises,
  the order changed and the run times are no longer trustworthy.
  `ceiling_refused` and `tool_args_invalid` also mark a call as not run.
  Refusals that leave no record — gem-agent's loop-guard skip, an
  interruption before execution, a call to an unknown name — enter
  `run_sec` at almost zero; that residue is accepted. A call whose
  arguments did not parse carries `args_error` and no `args` in the
  message (lagent from its first release, nagent). Before lagent v0.34.2 it
  ran on empty arguments and left no refusal, so it is a call like any
  other; only `tool_args_invalid` marks it as not run. Its missing `args`
  read as naming no lane (`unrecorded`), as the runtimes' `ParseLane`
  reads an empty `access`; a refused call does not widen its response's
  kind (`refused`), one that ran does. One-shot runs deny at the gate without
  asking; gem-agent and lagent record `source: operator`, so
  `operator_wait_sec` holds near-zero samples from them (launch mode is not
  recorded), while nagent records `source: unattended` (one-shot and worker
  runs), which is its own source and no wait.
- **Undeclared shell lanes**: both runtimes' `ParseLane` reads a missing or
  empty `access` as the read lane — lagent always, gem-agent since v0.69.0
  (ADR-0073). `laneDefaultRead` uses the header version; a version that is
  not a release tag cannot be placed and is not taken as read.
- **Call kinds** (`multi_call_by_kind`): `readOnlyTools` mirrors the
  built-ins whose `Mutating` flag is false in both runtimes, minus
  `ask_user` (it waits on the operator). MCP tools, `web_fetch` and
  `web_search` are Mutating in the runtimes (egress) and get their own kind.
  When a runtime adds a built-in, decide its kind from that flag.
- **Main calls** (`main_calls`, `internal/aggregate/maincalls.go`): a call
  starts at the last `message`, `compaction`, `round_intervention` or
  non-main `usage` record and ends at its own `usage` record — both runtimes
  write the usage record just before the assistant message, and
  `round_intervention` after the operator answered the round-limit dialog.
  Records that can land while a call is in flight (`notice`, `mode_change`,
  `model_retry`) do not move the start. A hit is half the prompt cached or
  more. `track` runs for every record, counted or not, so a call just inside
  the period is still compared with the one before it. `by_idle` and
  `by_prefix_age` are measured to the call's *start*: a table measured to
  its end sorted a slow call by its own length and was withdrawn before
  release. The bucket lists are fixed and every row is printed; adding or
  renaming a bucket changes what two reports can compare.
- **Resets** (`after_reset`): `mcp_advertise` is written only when a tool is
  newly advertised, and is a reset only where a load changes the
  declarations — gem-agent, and nagent before v0.8.0 (`loadDeclares`).
  From nagent v0.8.0 (its design §18) a load declares nothing and the
  record is not a reset. The build writing the session decides: the header
  version, then each `resumed` record's (both ways, unlike `recording`); a
  nagent version that is not a release tag keeps the older rule.
  `mcp_reload` and `skills_reload` are written on every reload, changed or
  not; `added_directories` counts only with `granted` (the same
  record is written at start). No record exists for lagent's `mcp_load` or
  for a tool gem-agent stops advertising — those calls sit in the time
  tables as plain misses (README says so).
- **First call, after a load, by version** (RFP addendum A,
  `docs/en/design-addendum-a.md`): four fields in `mainCallState`.
  `sawMain` is set by every main call, counted or not, so a session whose
  first call is before the period has no first call in it. `loaded` (an
  `mcp_advertise`) and `rebuilt` (start, compaction, resume, clear, reload,
  a granted directory) are lowered at every main call, counted or not, and
  never by a call of another use. `writer` follows the build writing the
  session like `loadDeclares`: a `resumed` with no version is
  `unrecorded`, one whose JSON is broken keeps the version before.
  `isMain` is the one rule for whether a usage record is the main loop's
  (absent `source` or `main`); an empty `source` is not. `by_version` is
  nil without the flag (left out) and an empty list with it.
- **nagent's `mcp_call`** (from v0.8.0, its design §18): the runtime routes
  the call to the registered MCP tool before anything decides on it, so
  `gate_decision` / `auto_decision` / refusals name the MCP tool while the
  assistant message keeps `mcp_call`; the result carries it as
  `routed_to`. `speaksFor` lets a record naming an MCP tool speak for a
  pending `mcp_call` (never for a built-in). The call is counted at its
  result (`uncounted`), as the tool `routed_to` names when that is an MCP
  name; with no such name — `mcp_call_unresolved` (no server or tool,
  arguments not an object; carries only model text and no name, so it is
  matched to a pending `mcp_call` and never read), `tool_args_invalid`, or
  no result before the next response or the end (`dropPending`) — as
  `mcp_call`. Its kind is `with_mcp_or_web`; both refusals set `refused`.
- **nagent is its own runtime**, not a gem-agent: its versions are a
  separate series (v0.1.x), so every version check is per runtime —
  `laneDefaultRead` and `recordsRetries` are true for every nagent build,
  untagged ones included (both came over before its first release). Its
  injected notes open with `nagent:` / `note from nagent:`. Its retry causes
  add `connection` and `error` (`openaiRetryCause`, `retryCause`).
- **nagent's backend kind and uses**: `usage.backend_kind` and the
  header's `uses[]` are read through closed sets (`backendKinds`,
  `purposes`); `uses[].model` through `modelRe`. `backend` is the profile
  name the user chose — free text that no closed set or pattern can hold —
  and is never decoded (`transcript.Header` and the usage struct leave it
  out); nor are the header's `project` and `location`. The three nagent
  items are nil for the other runtimes and left out of their reports
  (`byNagent`, `omitzero` — not `omitempty`, which would also drop nagent's
  empty maps); the leak test plants the marker in all of
  these fields of a nagent transcript.
- **Retries**: gem-agent writes `model_retry` from v0.102.0 (its ADR-0116)
  — `retryEra`; lagent writes none; nagent always does. A session can hold one if its header,
  a `resumed` record's version, or a retry record itself says so. Only
  `cause` and `source` (closed sets) and `model` (through `modelRe`) are
  read out; any other field stays unread. A retry is charged to a main call
  only when its `source` is `main` and no start-mover came between — the
  model name cannot tell calls apart when no slot is set.
- **lagent's cached count** (and nagent's on an OpenAI-compatible backend)
  is 0 both for "nothing cached" and for "the server reported none" (lagent
  internal/llm, nagent internal/llm/openai.go); `not_recorded.cache_misses`
  says it, and hit/miss on lagent is read with that in mind.
- **The period**: records before `--since` are still walked, uncounted, so a
  call before the cutoff pairs with its result after it. Report times are UTC.
- **Records written before gem-agent ADR-0057** carry no `source`; they are
  counted under `unrecorded` and treated as main-loop calls for context size.
- **Turns**: a user-role message starts one, except the runtime's own
  injected messages, matched by prefix in `runtimeNotePrefixes`: the `!`
  shell escape, gem-agent's and nagent's resume notes, lagent's "Runtime
  facts for this session:" (written at start, resume and /clear), and every
  runtime's "note from <runtime>:" late-return notes. A new injected message in either
  runtime inflates turns until its prefix is added. nagent's notices also
  arrive as "note from nagent:" messages; whether they started a turn of
  their own is told by the `notice_turn` record before them, not by the
  message (see nagent's v0.9.0+ records above).
- **Lenient decoding**: message content and tool arguments are decoded as raw
  JSON; a model writing a non-string `access` must not lose the message.
  The usage fields nagent added from v0.9.0 (`prefix`, `history`,
  `history_cause`, `since_prev_ms`, `call_ms`, `attempt_ms`,
  `first_chunk_ms`) are `json.RawMessage` for the same reason and read
  afterwards with `text` / `millis`: typing one would turn a record that
  counted before the field existed into an unreadable line. The fields
  that were there before stay typed.
- **nagent's v0.9.0+ records** (RFP addendum B,
  `docs/en/design-addendum-b.md`; `nagentrecords.go`). Six items, nagent
  only, printed even when empty: maps and tables through `byNagent` as
  before; the items made of numbers and distributions (`notice_turns`,
  `background`, `prompt_composition`) are **pointers**, nil for the other
  runtimes — a struct value would drop out under `omitzero` when nothing
  was counted. `Result` copies what a pointer holds before filling in the
  distributions, so it can be called twice.
  - `by_change`: `changeRow` gives a row of its own only to the pairs of
    `prefix` and `history` nagent's `prefixtrack.go` writes; everything
    else is `other`. A changed prefix names the call whatever the history
    did (the prefix comes first in the request). `unchanged_by_gap` reads
    nagent's `since_prev_ms`, not this tool's own idle time.
  - `prompt_composition.first`: two marks, `sawMain` and `sawComposition`,
    both moved outside the period too — the first record of its kind with
    no main call before it, counted only if it is in the period. A
    malformed record is an unreadable line and moves no mark.
  - `model_call_time` is counted in `addTokens`, under the key the tokens
    use, so its `calls` cannot drift from `tokens` (intake files included).
    `millis` reads a time only when it is 1 ms or more and fits an int64 —
    what nagent writes; anything else is "not measured". Without the upper
    bound a few hundred absurd values add up to +Inf and `json.Marshal`
    refuses the whole report.
  - `background`: `by` is who *caused* the event (nagent sets `model` on
    `alarm_set`, `alarm_fired`, `job_started`), so it is counted per `op`,
    never flat. `id`, `origin_session`, `lane`, `exit_status`,
    `duration_ms`, `late_ms` are not in the struct and are never read.
  - `notice_turn` (`started`) ends the operator's turn and opens a notice
    turn (`inNotice`, never set together with `inTurn`); operator text
    ends it. Like `message`, it is handled before `record`'s early return
    for uncounted records, so a record stamped before the period still
    ends what was open. `held_at_bound` changes no turn state. Only in
    nagent's transcripts: for another runtime the record ends no turn, so
    its turns read as before the kind was known.
  - The closed sets (`prefixWords`, `causeWords`, `partNames`,
    `backgroundOps`, `backgroundBy`, `noticeOutcomes`) mirror nagent's
    code as of v0.19.0 (v0.19.0 added the cause `model_switch`, in
    `causeWords` and as `history_cause` → `by_change.first_model_switch`;
    the history-cause word was in nagent's code only, not its design). A word nagent adds later counts under `other`
    until it is added here; a non-zero `other` is the signal.
  - The leak test for these (`plantAddendumB` in `cmd/root_test.go`)
    plants a path-shaped marker in every string field, read or not.
- **nagent's v0.13.0–v0.19.0 records** (found by extracting the record
  kinds from nagent's source at each tag with its
  `tools/work/coverage/extract` `records` mode, then following the calls
  whose kind is a variable — `.Record(`, `sessionTitle.write`, `log(` —
  by hand; `model_switch` was found only in the real transcripts first):
  - `risk_cut` (v0.13.0), `title`, `title_failed` (v0.14.0) are known and
    counted nowhere. `title.title` is free text and is never decoded. A
    cut risk call writes no usage record (`not_recorded.cut_risk_calls`).
  - The usage source `session_title` (v0.14.0, `sourceSessionTitle`) is
    the automatic titling call. It runs on its own goroutine after an
    operator turn, and the next turn may start before it returns, so its
    usage record does **not** move a main call's start (`track`). Every
    other non-main source still does.
  - `model_switch` (v0.19.0): `track` decodes only `cause` and `uses`.
    `uses[].dest` (project, location, bucket, origin) is kept as raw
    bytes in `transcript.Use.Dest` and only compared (`mainOf`,
    `mainMoved`: the dest as a map without `bucket` — where attachments
    go, not what the cache follows — re-marshalled with sorted keys;
    compared only when the assignment before has a dest — nagent's
    `AssignmentDiffers` rule; backend kind and model always). `s.main` follows the
    header, then every switch record (cause `resume` included). Cause
    `switch` sets `rebuilt`; if main moved, the reset is `model_switch`
    unless a stronger reset is waiting, else it is `declared()`. The
    header's `set` and the record's `set` and `version` are never read.
  - The leak test for these is `plantLaterNagent` in `cmd/root_test.go`.
- **/clear is not countable**: gem-agent's normal /clear opens a new file and
  writes no record, so the report lists it under `not_recorded`.
- **`mode_start` is written once per process**, so a resumed session has
  several; modes count once per session.
- **A missing `--sessions-dir` is an error** (exit 1, path not echoed); a
  missing default location is `missing`.

## Design reference

- RFP: `docs/en/agent-report-rfp.md` (`docs/ja/agent-report-rfp.ja.md`)
- Design for RFP addendum A: `docs/en/design-addendum-a.md` (`docs/ja/design-addendum-a.ja.md`)
- Design for RFP addendum B: `docs/en/design-addendum-b.md` (`docs/ja/design-addendum-b.ja.md`)
