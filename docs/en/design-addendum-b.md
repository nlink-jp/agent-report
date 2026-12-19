# Design: reading the records nagent added (RFP addendum B)

> Status: approved (2026-12-08), as revised after the first independent verification (chapter 4). The three points put for decision were approved as written. Implemented (2026-12-09; what was checked is in the RFP's discussion log)
> Requirements: [RFP addendum B](agent-report-rfp.md) (approved 2026-12-08)

How the items of RFP addendum B (why a call missed, what the prefix is made of, the time of model calls, turns that notices started, background jobs and alarms, unknown record kinds) are built. Chapter 1 is the conceptual design, chapter 2 the detailed design, chapter 3 the development plan.

The nagent it was held against is v0.12.0 (`internal/session/session.go`, `internal/agent/prefixtrack.go`, `internal/agent/agent.go`, `internal/background`, `internal/tui/notices.go`, design §19 and §20).

## 1. Conceptual design

### 1.1 Components and what each carries

No new component. The existing ones gain:

| Component | Its job today | What it gains | RFP item |
|---|---|---|---|
| `internal/aggregate/aggregate.go` | one runtime's aggregation; the closed sets of words | three kinds become known; turns that notices started; counts of background events; call time; the word sets | B.2's notices, background, time and unknown kinds |
| `internal/aggregate/maincalls.go` | takes the main calls one at a time and sorts them into tables | the two why-missed tables; the composition of the prefix | B.2's why-missed and composition |
| `internal/aggregate/report.go` | the output's shape | the new items' types | B.2's output |
| `cmd/root.go` | flags and output | unchanged; no flag is added | B.2's use in the field |
| `internal/render` | JSON and the table | unchanged: the table is built from the JSON's shape | — |

### 1.2 Contracts

- **What is read**: only records nagent already writes. The three kinds `prompt_composition`, `background` and `notice_turn`, and the `usage` fields `prefix`, `history`, `history_cause`, `since_prev_ms`, `call_ms`, `attempt_ms` and `first_chunk_ms`.
- **What is not read**: `id`, `origin_session`, `lane`, `exit_status`, `duration_ms` and `late_ms` of `background`; `cache_write` of `usage` (out of scope, RFP B.3).
- **What is shown**: numbers and fixed words only. A word from a record is matched against the sets of 2.1. A word that does not match is `other`; a field that is absent or empty is `unrecorded` (today's `closedSet`). The word itself is never copied to the output.
- **The new items appear only in nagent's output**: the output for gem-agent and lagent does not hold the items at all. For nagent an item is printed even when there is no record to count (so "none" reads apart from "an older agent-report").
  - The mechanism is that of today's `tokens_by_backend_kind` and `by_backend_kind`: `omitzero`, and a container that is non-empty only for nagent. Maps and tables (arrays) take that shape as they are. An item that holds only numbers and distributions (`notice_turns`, `prompt_composition`, `background`) would drop out at zero if it were a struct value, so it is held by a pointer (to an empty struct for nagent, nil for the other runtimes).
- **Only items are added to the output (schema 1)**: nothing is renamed or removed. The schema version stays 1.
- **Current items whose numbers change**:
  - `turns.rounds_per_turn` (2.5), for records that hold a `notice_turn` (nagent from v0.10.0).
  - `anomalies.unknown_record_kinds` (2.7), for records that hold the three kinds (nagent from v0.9.0).
  - A record of the three kinds whose shape is broken moves from the unknown kinds to the unreadable lines (`anomalies.unreadable_lines`).
  - No other current item changes. The new `usage` fields are read so that a field of the wrong type does not lose the record (2.2).
- **Before recording began, "not recorded"**: a call without the fields is not counted as 0 or as "unchanged".

### 1.3 Out of scope

As RFP B.3 says. And, decided in this design:

- **Nothing is added to the `--by-version` rows** (RFP B.2, "decided in the design"). The three questions addendum B started from are all answered by the totals. A split by version multiplies each table by the number of rows (ten versions in the field output that started this). The new fields exist only from v0.9.0, so few versions could be compared. To look at a narrower set of versions, narrow the period with `--since`. If a case arises that needs the split, it becomes an addendum then. This is a point for decision at approval (3.2).

## 2. Detailed design

### 2.1 The word sets

The words nagent's code writes today, taken as the sets.

| Field | Set | Where nagent defines it |
|---|---|---|
| `usage.prefix`, `prompt_composition.prefix` | `first`, `same`, `system`, `tools`, `both` | `Prefix*` in `prefixtrack.go` |
| `usage.history` | `first`, `kept`, `rewritten` | `History*` |
| `usage.history_cause` | `start`, `resume`, `clear`, `compaction`, `unknown` | `HistoryCause*` |
| `prompt_composition.causes` | `start`, `resume`, `clear`, `mcp_reload`, `mcp_settings`, `skills_reload`, `grant`, `mcp_load` | `CauseWords` |
| keys of `prompt_composition.parts` | `security`, `base`, `project_instructions`, `skills`, `memory`, `mcp_servers`, `mcp_forms`, `mcp_trigger`, `other` | `PartNames` |
| `background.op` | `alarm_set`, `alarm_fired`, `alarm_cancelled`, `job_started`, `job_ended`, `job_stopped`, `job_timed_out`, `job_failed`, `swept` | `Op*` in `background.go` and `jobs.go` |
| `background.by` | `model`, `operator`, `session_end`, `clear`, `timeout`, `ceiling`, `startup_sweep` | `By*` |
| `notice_turn.outcome` | `started`, `held_at_bound` | `tui/notices.go` |

- `job_failed` is not in the list of nagent's design §20.15, but the code writes it. The sets follow the code.
- When nagent adds a word later, it is counted as `other` until this tool follows. An `other` that is not 0 is the signal to follow.

### 2.2 Why a call missed (`main_calls.by_change`, `main_calls.unchanged_by_gap`)

- **Fields read**: `prefix`, `history`, `history_cause` and `since_prev_ms` of a main call's `usage`.
- **How the new fields are read**: the new `usage` fields (the time fields of 2.4 too) are taken untyped and read afterwards (the lenient reading today's `message` gives its `content`). A word that is not a string, and a time that is not a number, are treated as an absent field.
  - Why: today's `usageRecord` makes the whole record an unreadable line when the type of any one field is wrong. Adding the new fields typed would open a way for a record that is counted today to fall out of `tokens` and `main_calls` because a new field is broken. An added field must not lower today's numbers (1.2).
  - The reading of the current fields does not change. A record whose current field has the wrong type is an unreadable line, as today.
- **Table 1, `by_change`**: each main call goes in exactly one row. Only the combinations nagent writes get a named row; anything else is `other`. Applied from the top.

| Order | Row | Condition |
|---|---|---|
| 1 | `unrecorded` | `prefix` is absent or empty (a record from before v0.9.0) |
| 2 | `first_start`, `first_resume`, `first_clear`, `first_model_switch`, `first_other` | `prefix` and `history` are both `first`. `history_cause` of `start`, `resume`, `clear` or `model_switch` names the row; anything else is `first_other` (`first_model_switch` added 2026-12-19 for nagent v0.19.0, which writes that cause after every `/model`) |
| 3 | `both_changed`, `system_changed`, `tools_changed` | `prefix` is `both`, `system` or `tools`, and `history` is `kept` or `rewritten` |
| 4 | `history_compaction`, `history_unknown`, `history_other` | `prefix` is `same` and `history` is `rewritten`. `history_cause` of `compaction` or `unknown` names the row; anything else is `history_other` |
| 5 | `unchanged` | `prefix` is `same` and `history` is `kept` |
| 6 | `other` | none of the above (a word outside the sets, a record without `history`, a combination nagent does not write) |

  - **The combinations nagent writes** (`before` in `prefixtrack.go`): with nothing to compare against, `prefix` and `history` are both `first`. Otherwise `prefix` is one of `same`, `system`, `tools` and `both`, and `history` is `kept` or `rewritten`. It writes no other combination.
  - **Why this order**: a request holds the system prompt and the declarations (the prefix) first and the conversation after them. The cache serves only what matches from the head. When the prefix changed, the whole request is new; when the prefix is the same and the conversation was rewritten, the prefix can be reused. So the change nearer the head is taken first (the thinking behind today's `tools_or_prompt_changed`). A call whose prefix and conversation both changed goes in a row of 3.
  - **Row order** (as printed): `unchanged`, `history_compaction`, `history_unknown`, `history_other`, `system_changed`, `tools_changed`, `both_changed`, `first_start`, `first_resume`, `first_clear`, `first_model_switch`, `first_other`, `unrecorded`, `other` — from nothing changed to everything new. An empty row is printed too (as in today's tables).
  - **What a row holds**: today's `CallCell` (calls, prompt and cached tokens, hits, and the wait of a hit and of a miss). The wait is the one `main_calls` has today (timed from the records' timestamps), not `call_ms`.
  - **Total**: the `calls` of all rows add up to `main_calls.calls`.
- **Table 2, `unchanged_by_gap`**: the calls of table 1's `unchanged`, sorted by `since_prev_ms` into today's time rows (`under_30s` … `900s_and_over`, `gapBucket`).
  - A call whose `since_prev_ms` is absent or not above 0 goes in a row `unrecorded` (nagent does not write a time it could not measure). That row comes after the time rows.
  - The `calls` of all rows add up to the `calls` of table 1's `unchanged`.
  - `since_prev_ms` is what nagent measured: from the return of the main call before to the sending of this one. Today's `by_idle` is the same gap as this tool infers it from the records' timestamps. They are two rulers, so the rows' numbers do not line up.
- **The current tables**: `after_reset`, `by_idle`, `by_prefix_age` and `after_mcp_load` do not change. The two new tables are the same calls set out along another cut.
- **Where it is counted**: in `track`'s `usage` branch, the fields read are passed to where a main call is counted (`mainCall`). A call outside the period is not counted, as today.
- **How to read it (for the README)**: a call in `unchanged` that did not hit is a miss with no cause on nagent's side. `unchanged_by_gap` tells those after a long gap from those after a short one. The table shows what nagent compared, not how the destination keeps its cache.

### 2.3 What the prefix is made of (`prompt_composition`)

- **Record read**: `prompt_composition` — `causes` (a list of words), `prefix`, `system_bytes`, `parts` (word → bytes), `decl` (`builtin`, `builtin_bytes`, `mcp`, `mcp_bytes`).
- **A record that does not read**: when the record's JSON does not fit the shape (`causes` is not an array, `parts` is not a map, and so on), it counts as an unreadable line and goes nowhere else.
- **Output `prompt_composition`** (an item of `Runtime`; nagent only):
  - `records`: the records in the period.
  - `by_prefix`: the records by `prefix` word.
  - `by_cause`: for each cause word, `records` (the records holding the word) and `prefix_same` (those of them whose `prefix` is `same`).
    - A record holding two words counts under both (`/clear` holds `clear` and `mcp_reload`). So `by_cause` can add up to more than `records`.
    - One record counts once under one key of the output: the same word twice counts once, and two words outside the set count once under `other`. A record whose `causes` is absent or empty counts under `unrecorded`.
    - Only the words counted are printed (as in today's word maps such as `by_tier` and `by_lane`).
  - `first`: the size of each session's first prefix.
    - **Definition**: the first `prompt_composition` in the session's file, with no main call seen before it.
    - Two marks are used: today's `sawMain` (a main call was seen) and a new one, "a composition record was seen". Both advance on records outside the period too (the rule of the first call's input). It is counted only when the record itself is in the period. If the first record is outside the period, the second, inside it, is not counted.
    - Contents: `n` (the records counted), `system_bytes`, `parts` (the nine words of 2.1 and `unlisted`), `decl_builtin`, `decl_builtin_bytes`, `decl_mcp`, `decl_mcp_bytes`. Each is a `Spread` (`n`, `p10`, `p50`, `p90`, `max`).
    - A key of `parts` outside the set of 2.1: its bytes are added to `unlisted` (the unknown keys of one record make one value). The key's string is not shown. A word with no key in the record counts as 0.
    - **Limits (for the README)**:
      - A session begun before v0.9.0 and resumed after it is not in `first` when its older part holds a main call's usage record (as `first_call_prompt_tokens` counts only the session's own first call).
      - nagent writes this record before the call, and writes a usage record only when token counts came back. So the first record is in `first` even for a session whose first call failed, and for one on a server that returns no counts. It is still the composition of the prefix nagent set out to send.
    - **How to read it (for the README)**: each part's distribution is taken on its own. The parts' `p50` do not add up to the `p50` of `system_bytes`. Bytes are not tokens (RFP B.3).
- **Where it is counted**: a `prompt_composition` branch in `track` (so that the two marks advance outside the period too). Only records in the period are counted.

### 2.4 The time of model calls (`model_call_time`)

- **Fields read**: `call_ms`, `attempt_ms` and `first_chunk_ms` of every `usage`, read leniently as in 2.2.
- **Output `model_call_time`** (an item of `Runtime`; nagent only): for each kind of call (the keys of today's `tokens`: `source` held to `tokenSources`), these numbers.
  - `calls`: the `usage` records of that kind. It equals `calls` under the same key of `tokens`.
  - `timed`: the records whose `call_ms` is 1 or more. The times below come from these records only.
  - `call_sec` (`Dist`) and `call_sec_total`: `call_ms` in seconds — from the start of the call to its return, retries and waits included (nagent design §19.5).
  - `attempt_sec_total`: the total of each `attempt_ms` that is 1 or more, in seconds. Its difference from `call_sec_total` is the time spent before the attempt that answered. nagent always writes `call_ms` and `attempt_ms` together.
  - `first_chunk_sec` (`Dist`): the distribution over records whose `first_chunk_ms` is 1 or more. Its `n` is the number of records holding a first chunk's time.
  - Seconds are rounded to one decimal (as today's `dist` and totals are).
- **A value not above 0**: nagent writes a measured value as 1 or more and leaves an unmeasured field out. A value not above 0 is taken as "not measured" and enters neither a distribution nor a total.
  - Made precise after the second verification (chapter 4): a time is read only when it is 1 or more and fits an int64. nagent writes milliseconds as an int64 whole number, so a smaller number (0.5, say) and one that does not fit were not written by nagent; both are taken as "not measured". Without the upper bound, a few hundred absurd values add up beyond a float's range and the report itself cannot be printed. `since_prev_ms` (2.2) is read the same way.
- **Files without a header**: the evaluator calls at intake (`intake`) count toward `tokens` today. Their time is counted along the same path.
- **Where it is counted**: `addTokens` — the same record and the same key as the tokens, so `calls` cannot disagree with `tokens`.
- **Limits (for `not_recorded` and the README)**:
  - Records from before v0.9.0 have no time fields. The difference between `calls` and `timed` shows them.
  - An `agentic_file_search` record is the sum of its child's calls and holds no time. `web_search` and `web_fetch` hold no first chunk's time (nagent design §19.5).
  - A call that failed and wrote no usage record has no time either (as in today's `calls_without_usage`).
- **The current items**: `main_calls.wait_sec` is the wait this tool times from the records' timestamps; it does not change. `model_call_time.main.call_sec` is the time nagent measured inside the call. The former runs from the end of the work before to the usage record, so it comes out longer than the latter.

### 2.5 Turns that notices started (`notice_turns`, and the fix to `turns`)

- **How nagent writes them** (`startNoticeTurn` in `tui/notices.go`, `RunNotices` in `agent.go`):
  - To start a turn of notices alone it first writes `notice_turn` (with `outcome` `started`), then adds a user-role message that opens with `note from nagent:`, and the model's rounds follow. The record is written synchronously inside the TUI's handling and the turn starts after it, so the order cannot change.
  - A notice delivered together with the operator's text belongs to the operator's turn: no `notice_turn` is written, and the operator's message follows the notice message.
  - When notices are held at the bound, only `notice_turn` (with `outcome` `held_at_bound`) is written, and no turn starts.
- **Today's miscount**: a message opening with `note from nagent:` does not start an operator turn (right). But it does not close the open operator turn either, so the rounds of the notice turn are added to the operator turn before it.
- **The fix**: `sessionState` holds whether a notice turn is open (`inNotice`) and its rounds.
  - `notice_turn` with `outcome` `started`: close the open operator turn (`endTurn`), close an open notice turn, and open a new notice turn. It is counted only when the record is in the period (the rule of operator turns).
  - `notice_turn` with any other `outcome`: the turns' state does not change.
  - A user-role message that the runtime did not inject (the operator's text): close the notice turn and open an operator turn, as today.
  - A model response: inside a notice turn it counts toward that turn's rounds; inside an operator turn, as today.
  - The end of the session (`finish`): close whichever turn is open.
  - **A `notice_turn` (`started`) outside the period**: close the open turns and open no notice turn. It is handled, like today's `message`, before `record`'s early return for records outside the period.
    - With records in time order this changes nothing (the operator turn open at a record outside the period began before the period and is already not counted). It matters only for records whose times run backwards. It is there to match today's `message`, which closes a turn outside the period too.
- **Output `notice_turns`** (an item of `Runtime`; nagent only; placed after `turns`):
  - `by_outcome`: the records by `outcome` word. A word outside the set is `other`; an absent or empty field is `unrecorded` (the rule of 1.2).
  - `notices`: the total of the notices the `started` records carried (their `notices` field).
  - `max_chain`: the largest `chain` among the `started` records.
  - `rounds_per_turn` (`Dist`): the rounds of the turns notices started. Its `n` is the number of notice turns counted.
- **What changes in `turns`**: `turns.count` does not change (a notice message still starts no turn, and a turn is counted once, when an open turn is closed). `turns.rounds_per_turn` no longer holds the rounds of notice turns. The CHANGELOG lists it as a fix.
- **Without the record**: for a runtime or version that writes no `notice_turn`, nothing changes.
  - Made precise after the second verification (chapter 4): turns are split only in nagent's transcripts. A record of the same name in a gem-agent or lagent transcript means nothing this tool knows, so it changes no turn state there (2.11: the `turns` of gem-agent and lagent do not change at all).

### 2.6 Background jobs and alarms (`background`)

- **What `by` means**: nagent's `by` is who caused the event (the comment on `By*` in `background.go`), not only who ended something. `alarm_set`, `alarm_fired` and `job_started` carry `model`; who ended it appears on `alarm_cancelled`, `job_stopped`, `job_timed_out` and `swept`. A job that ended by itself (`job_ended`) and one that failed (`job_failed`) carry none.
  - So counting the `by` of every record into one table would let the number of alarms set and jobs started decide the count of `model`. The count is split by event word.
  - RFP B.2 first said "by the word for who ended it". That misread the record, and it was corrected on approval (3.2, point 3).
- **Fields read**: `op` and `by` of `background`, nothing else.
- **Output `background`** (an item of `Runtime`; nagent only):
  - `records`: the records in the period.
  - `by_op`: for each `op` word, `records` (the records with that word) and `by` (those records by `by` word).
    - A record whose `by` is absent or empty counts under `none`. nagent leaves the field out for an event that carries none (`omitempty`), so its absence is not a gap.
    - A record whose `op` is absent or empty counts under `unrecorded`, a word outside the set under `other`. Only the words counted are printed.
- **Where it is counted**: `record` (records in the period only).

### 2.7 Unknown record kinds

- `prompt_composition`, `background` and `notice_turn` join `knownKinds`.
- `anomalies.unknown_record_kinds` no longer counts the three kinds. The CHANGELOG lists it as a fix.

### 2.8 `not_recorded`

Two entries are added for nagent.

- `main_call_changes`: `prefix`, `history` and `since_prev_ms` exist from nagent v0.9.0. Calls from before it are in the `unrecorded` row of `by_change`.
- `model_call_time`: the time fields exist from nagent v0.9.0. `agentic_file_search` is the sum of its child's calls and holds no time.

### 2.9 The size of the output

- nagent's JSON grows by about 700 lines (`CallCell`, 19 lines × 20; `Spread`, 7 lines × 15; the time of each kind; the word counts). Today's JSON with `--by-version` is about 1,700 lines.
- The table grows by about 450 lines. The table opens a nested item into a line for its key and one line per field, so a `CallCell` takes 16 lines and a `Spread` 6.

### 2.10 Hostile and broken input

- **Words**: matched against the sets of 2.1. A newline, a path or a long string becomes `other`. An unknown key of `parts` adds only its number to `unlisted`.
- **Fields not read**: `id`, `origin_session` and the like have no place in the structs. They are not read, so they cannot come out.
- **A new `usage` field of the wrong type**: treated as an absent field (2.2). The record is not lost.
- **A record of the three kinds with a broken shape**: an unreadable line. A `notice_turn` that does not read leaves the turns' state as it was.
- **Negative numbers**: byte and token counts are added as received, as in today's aggregation. A time (`*_ms`) under 1, or one that does not fit an int64, is "not measured" (2.4, 2.2). A negative `chain` or `notices` is taken as 0.

### 2.11 Test design

All on synthetic records.

- **Whether the items are present** (each of the six new items): absent from the output for gem-agent and lagent; printed for nagent even with nothing to count.
- **The current items do not change**:
  - A `usage` whose new field has the wrong type (`prefix` a number, `call_ms` a string, and so on) is no unreadable line and enters `tokens` and `main_calls` as today. It is `unrecorded` in `by_change` and outside `timed` in the times.
  - The numbers of the current tables (`after_reset`, `by_idle`, `by_prefix_age`, `after_mcp_load`) do not depend on whether the new fields are present.
  - `turns` for gem-agent and lagent does not change at all.
- **Why a call missed**:
  - Each row of 2.2's table (13 rows), and the order of the rows as printed.
  - Each condition of `other`: a `prefix` outside the set, a `history` outside the set, a record without `history`, the combinations nagent does not write (`same` with `first`, `first` with `kept`, `system` with `first`).
  - A call whose prefix and conversation both changed goes in a `*_changed` row.
  - The edges of the rows of `unchanged_by_gap` (29,999 ms and 30,000 ms, and so on). A call without `since_prev_ms`, and one with a value not above 0, go in `unrecorded`.
  - The two totals agree (the rows of `by_change` with `main_calls.calls`; the rows of `unchanged_by_gap` with `unchanged`).
  - A call outside the period is not counted.
- **What the prefix is made of**:
  - Only the first record before any main call enters `first`. Not entered: a second record (even before a main call), a record first seen after a main call, a record outside the period, the second record inside the period when the first is outside it, a record first seen inside the period after a main call outside it.
  - `by_prefix`. In `by_cause`: a record with two words counts under both, the same word twice counts once, two words outside the set count once under `other`, an absent or empty `causes` counts under `unrecorded`. The numbers of `prefix_same`.
  - An unknown key is added to `unlisted`. A word with no key is 0. The ranks follow today's `spread`.
  - A record whose `causes` is not an array, and one whose `parts` is not a map, is an unreadable line and enters nothing.
- **The time of model calls**:
  - Calls are split by kind. `calls` equals `tokens`. A record without a time is not in `timed`. A value not above 0 is not counted.
  - The values of `call_sec_total` and `attempt_sec_total` (they differ on a record with a retry).
  - A record without `first_chunk_ms` (a call that does not stream) is not in `first_chunk_sec`.
  - The time in an intake file without a header enters `intake`.
- **Turns that notices started**:
  - With an operator turn, a notice turn and an operator turn in a row, the rounds go to each (a test written before the fix confirms that today's code adds them to the first operator turn). `turns.count` does not change.
  - A notice delivered with the operator's text (no `notice_turn`; the operator's message follows the notice message) counts as an operator turn.
  - `held_at_bound` opens no turn. Two notice turns in a row are counted apart.
  - The rounds of a notice turn that began before the period go nowhere.
  - Records whose times run backwards: with a `notice_turn` (`started`) stamped outside the period in the middle of an operator turn inside it, the rounds after it are not added to the operator turn.
  - `by_outcome` (a word outside the set is `other`, an absent field `unrecorded`), the total of `notices`, `max_chain`. A negative `chain` or `notices` is taken as 0.
  - A `notice_turn` that does not read counts as an unreadable line and leaves the turns' state as it was.
- **Background**: the counts by `op` and, within each, by `by`. A record without `by` goes under `none`. An unknown word goes under `other`, a record without `op` under `unrecorded`. A record outside the period is not counted.
- **Unknown kinds**: the three kinds are not in `unknown_record_kinds`. An unknown kind still is.
- **`not_recorded`**: nagent has the two entries and the other runtimes do not.
- **Leak test** (added to today's): a marker is planted in every string field of the records newly read (`prefix`, `history`, `history_cause`, the entries of `causes`, the keys of `parts`, `op`, `by`, `lane`, `id`, `origin_session`, `outcome`). Markers have the shape of a path. None appears anywhere in the output.
- **Table**: the new items hold the same values in the table as in the JSON (the form of today's `cmd` tests).
- **Mutation check**: break the main conditions one at a time (the order of 2.2, the two marks, the opening and closing of `inNotice`, closing the turn on a `notice_turn` outside the period, the handling of a time not above 0, the lenient reading) and confirm that some test fails.

## 3. Development plan

### 3.1 Stages

- **Stage 0 (this document)**: write the design, pass one independent verification, get approval. Done when: approved.
- **Stage 1a: the fix for unknown kinds** (2.7): the three kinds become known. One `fix:` commit. Done when: the "unknown kinds" tests of 2.11 pass and fail on the code before the fix.
- **Stage 1b: the fix for rounds per turn** (the fix of 2.5): only `outcome` of `notice_turn` is read, and the turns are kept apart. No item is added to the output. One `fix:` commit (RFP B.4). Done when: the tests of 2.11's "turns that notices started" that concern `turns` pass and fail on the code before the fix.
- **Stage 2: the new items**: `notice_turns` (the output of 2.5), 2.2, 2.3, 2.4, 2.6 and 2.8. One `feat:` commit per item. Done when: every test of 2.11 passes; `make test` and `make vet` pass; the mutation check leaves no mutant alive.
- **Stage 3: holding it against real records**:
  - On the maintainer's own records, the numbers of the new items match an independently written script that counts the same way. The script and the numbers stay out of the repository.
  - Those records hold no `background` and no `notice_turn`. Without changing nagent, a real record with one alarm fired is made under another state root (`NAGENT_STATE_DIR`). A notice turn starts only in the TUI, so the TUI is driven through a pseudo-terminal. If that cannot be done, the maintainer is asked for one operation. The state root made for this is removed afterwards with the maintainer's consent.
  - Done when: the numbers match and `unknown_record_kinds` is 0.
- **Stage 4: documents and release**: update the README (English and Japanese), CHANGELOG and AGENTS.md, and move the items of RFP addendum B into §2's list of items shown. One independent verification before release. The version is v0.6.0 (a feature addition).

### 3.2 Points put for decision at approval

All three were approved as written (2026-12-08).

1. **Nothing is added to the `--by-version` rows** (1.3).
2. **A call whose prefix and conversation both changed goes in a prefix row** (the order of 2.2).
3. **RFP B.2's "by the word for who ended it" is corrected** (2.6). nagent's `by` is who caused the event, so the requirement becomes "for each event word, the count by the word for who caused it". The RFP is approved, so it was corrected only after approval.

## 4. Independent verification record

### First pass (2026-12-08)

One sub-agent looked for gaps and contradictions in this design, held against RFP addendum B, agent-report's current code, and the code on nagent's writing side. It reported 12 findings, none high. Each premise was checked against the code, and all were accepted.

| # | Finding | Weight | Handling |
|---|---|---|---|
| 1 | `by` is who caused the event, not who ended it; setting, firing and starting carry `model` too. Counting every record's `by` flat does not give the number the RFP names | Medium | The count is split by event word (2.6). The RFP's wording is put for decision (3.2, point 3) |
| 2 | The estimate of the table's growth was wrong (a `CallCell` takes 16 lines, not one) | Medium | Counted again (2.9) |
| 3 | The `fix:` commit mixed in new output items and another fix (against RFP B.4) | Medium | Split into stages 1a and 1b; the output item moved to stage 2 (3.1) |
| 4 | Adding the new fields to `usage` typed lets a field of the wrong type drop a record that is counted today, so "no other item changes" did not hold | Low to medium | The new fields are read leniently (2.2, 1.2). Tests added (2.11) |
| 5 | Some rules of chapter 2 had no test | Low to medium | Every one named was added to 2.11 |
| 6 | An item holding only numbers and distributions drops out at zero under today's mechanism | Low | Written as held by a pointer (1.2). A test added |
| 7 | The "first prefix" is not settled by `sawMain` alone (when the first call writes no usage record, a second record gets in too) | Low | A second mark is written in, with the limits (2.3) |
| 8 | The reason given for advancing state on a `notice_turn` outside the period does not arise with records in time order, and the test caught no mutant | Low | The reason is rewritten, and the test uses records whose times run backwards (2.5, 2.11) |
| 9 | Combinations nagent does not write were handled differently from row to row | Note | Only the combinations nagent writes get a named row (2.2) |
| 10 | `other_outcome` did not keep `other` and `unrecorded` apart as the rule says | Note | Made a word map, `by_outcome` (2.5) |
| 11 | What enters `attempt_sec_total`, and how `other` counts in `by_cause`, were not written | Note | Written (2.4, 2.3) |
| 12 | Wording (`turns` changes from v0.10.0; stage 1's condition for done) | Note | Corrected (1.2, 3.1) |

What the verifier checked and found as designed: the word sets of 2.1 match nagent's code with nothing missing and nothing extra; the versions in which the three kinds and the fields arrived; the rows of `by_change` neither overlap nor leave a call out, and add up to `main_calls.calls`; the order of `notice_turn` (`started`), the notice message and the rounds cannot change; no `notice_turn` is written for a notice delivered with the operator's text; late notices cannot be mixed in and miscounted; `turns.count` does not change; adding to `addTokens` keeps `calls` equal to `tokens`; gem-agent and lagent write neither the three kinds nor the new fields.

### Second pass (before the release, 2026-12-09)

One sub-agent looked for what is wrong in the implemented change (every commit since v0.5.0), held against this design, the code on nagent's writing side, and this repository's rules. It tried mutations on a copy and compared the output with v0.5.0's on synthetic records. It reported 8 findings, none high.

| # | Finding | Weight | Handling |
|---|---|---|---|
| 1 | A few hundred records with an absurd number in a time field add up beyond a float's range and the report cannot be printed at all (v0.5.0 printed it) | Medium | Fixed. A time is read only when it is 1 or more and fits an int64 (2.4, 2.10). The test that reproduces it was written first |
| 2 | `notice_turn` split turns whatever the runtime. A record of that name in a gem-agent transcript sent the rounds after it nowhere. No test pinned either behaviour | Low | Fixed. Turns are split only in nagent's transcripts (2.5). A test pins that the other runtimes' turns do not change |
| 3 | No test looked at what a row of `unchanged_by_gap` holds (hits, cached tokens, waits) | Low | Test added |
| 4 | No test looked at `records`, `by_prefix` and `by_cause` of `prompt_composition` counting only the period | Low | Test added |
| 5 | The README and a code comment did not explain the `model` on `alarm_fired` | Low | README (en/ja) and the comment corrected |
| 6 | The total of `notices` leaves the range of an integer on two absurd values and turns negative | For reference | Left as it is. It is the weakness today's token totals have, and closing it here alone would not make them agree. Put to the maintainer |
| 7 | The lower bound of a time: the design says "1 or more", the code read "above 0" | For reference | Aligned to "1 or more", together with 1 |
| 8 | An empty word inside `causes` counts under `unrecorded`. A record whose `data` is `null` counts as a readable record | For reference | Left as they are. The first follows the rule of 1.2 (empty is `unrecorded`); the second is how the record kinds that were there before are treated |

After the fixes, five of the six mutants the verifier listed as surviving are killed. The one left changes no result on records in time order.

What the verifier checked and found as designed: every key of the new maps passes through a closed set, and no string of a record reaches the output (five mutants that emit a raw key were killed by the leak test); the word sets of 2.1 match nagent v0.12.0's code with nothing missing and nothing extra; the order of the records (`notice_turn`, then the notice message, then the rounds; `prompt_composition` before the call); compared with v0.5.0 on 60 kinds of synthetic record × 3 runtimes × 2 sets of flags, the items that were there before differ only in `turns.rounds_per_turn`, `unknown_record_kinds` and `unreadable_lines`, and only where a record of the three new kinds is present; `turns.count` does not change; the sums agree (`by_change` and `main_calls.calls`, `unchanged_by_gap` and `unchanged`, the `calls` of `model_call_time` and `tokens`, the notice turns counted and the `started` records, `by_op` and `records`); standard library only, no network, no writing; the README's two languages say the same, and what they say matches the code.
