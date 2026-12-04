# Design: comparing versions, and the first call's input (RFP addendum A)

> Status: approved (2026-12-04), as revised after the first independent verification (chapter 4)
> Requirements: [RFP addendum A](agent-report-rfp.md) (approved 2026-12-04)

How the three items of RFP addendum A (the split by version, the first call's input, the calls right after a load) are built. Chapter 1 is the conceptual design, chapter 2 the detailed design, chapter 3 the development plan.

## 1. Conceptual design

### 1.1 Components and what each carries

No new component. The existing ones gain:

| Component | Its job today | What it gains | RFP item |
|---|---|---|---|
| `internal/aggregate/maincalls.go` | takes the main calls one at a time and sorts them into tables | the first call's input, the calls right after a load, and filing each call under the version that wrote it | the three items of A.2 |
| `internal/aggregate/report.go` | the output's shape | two items in `MainCalls`, the by-version table in `Runtime`, a distribution type `Spread` | A.2's output |
| `internal/aggregate/aggregate.go` | one runtime's aggregation | whether to build the by-version table (`Options.ByVersion`) | A.2's split by version |
| `cmd/root.go` | flags and output | `--by-version` | A.2's split by version |
| `internal/render` | JSON and the table | unchanged: the table is built from the JSON's shape, so added items print as they are | — |

### 1.2 Contracts

- Only the records read today are read. No new kind of record is needed (RFP A.3, "no reliance on the runtimes").
- Only numbers and fixed words are shown. Version strings go through the same function as today's `versions` (`version()`): a release tag or `git describe` output is shown as written, anything else becomes `dev`, `unrecorded` or `other`.
  - RFP A.2 says strings without a version's shape count as "other". Keeping `dev` (an untagged build) and `unrecorded` (no version) apart from `other` is a reading aligned with today's `versions`. All are fixed words; no free text comes out.
- Only items are added to the output (schema 1); nothing is renamed or removed. The schema version stays 1, as with earlier additions.
- Without `--by-version` the output differs only by the two new items (`first_call_prompt_tokens`, `after_mcp_load`).

### 1.3 Out of scope

- Cost in money.
- Judging differences between versions as better or worse.
- Reading the new records of nagent's RFP addendum D (the dependency in RFP A.5).

## 2. Detailed design

### 2.1 The version that wrote a call

- Each record in a session belongs to the version of the build writing the session at that point:
  - the header's `version` at the start;
  - from a `resumed` record that carries a `version`, that version.
- Like today's `loadDeclares`, it follows the last writer. `sessionState` holds `writer` (the version string through `version()`), set from the header and updated at `resumed`.
- A `resumed` whose version cannot be read is also handled as `loadDeclares` handles it:
  - no `version`: `version("")`, so `unrecorded` (`loadDeclares` also decides on the empty version);
  - broken JSON: `writer` stays as it was (`loadDeclares` also keeps its state).
  - So the by-version rows and the `after_reset` sorting follow the same version for the same records.

### 2.2 The first call's input

- **Definition**: the prompt tokens of the session's first main call (a `usage` record whose `source` is `main` or absent).
- Whether a call is the first is decided by whether the session has shown a main call yet (`sawMain`), counting calls outside the period too.
- A first call is counted only when the session's first main call itself is inside the period (as for today's `main_calls`). If the session's start (its header) is before the period but its first main call is inside, it counts. If the first main call is before the period, no call in the period counts.
- **Limit**: a main call with no usage record (one that gave up after its last retry, or a server that returns no token counts) is invisible. If the first call is such a call, the second is counted as the first. The README says so.
- A `compaction` or `clear` before the first call does not stop it being the first call. The first call's input includes the operator's first message.
- **Output**: `main_calls.first_call_prompt_tokens`, of a new type `Spread` (`n`, `p10`, `p50`, `p90`, `max`). Ranks are taken as in today's `dist` (sorted ascending, the ⌈p·n⌉-th value).
  - Adding `p10` to `Dist` would change every distribution in today's output, hence a type of its own.
  - The field measurement (2026-12-04) compared p10, p50 and p90, so the same ranks are shown.

### 2.3 The calls right after a load

- **Definition**: the next main call when, since the previous main call, an `mcp_advertise` record was written and nothing else that rebuilds the prefix was (start, `compaction`, `resumed`, `clear`, `mcp_reload`, `skills_reload`, a directory grant).
  - A directory grant is only an `added_directories` record that carries `granted`. `added_directories` is also written at the start and after `/clear`, where it changes nothing (as in today's `after_reset`).
  - Calls that coincide with another rebuild are left out so that only the load's own effect is seen. They go, as today, into `after_reset` under the stronger reason.
  - Counted for every version (gem-agent writes `mcp_advertise` too; lagent does not, so it shows 0). In versions whose load changes the declarations (gem-agent, nagent before v0.8.0, and a nagent whose version is not a release tag) such a call is also in `after_reset` under `tools_or_prompt_changed`. In nagent from v0.8.0 it is also in `by_idle`, and in `by_prefix_age` when the previous call's start is known. `after_mcp_load` is a cut across those tables, not a share of a total counted twice.
- **How**: `sessionState` holds two marks.
  - `loaded`: raised on `mcp_advertise`.
  - `rebuilt`: raised on any other rebuild in the list above, and at the start (the first call is never a call after a load).
  - A main call is counted when `loaded && !rebuilt`. Both marks are lowered at every main call, outside the period too. Calls of other uses (risk, summary and so on) do not lower them.
- **Output**: `main_calls.after_mcp_load`, of today's type `CallCell` (`bucket` is `after_mcp_load`): the calls, the prompt and cached tokens, the calls that hit the cache (at least half the prompt cached, today's rule), and the waits on a hit and on a miss.

### 2.4 The by-version table (`--by-version`)

- **Flag**: `--by-version`. Only with it does each runtime gain `by_version`.
  - Without it the item stays nil and does not appear (`omitzero`).
  - With it an empty array is shown even when there are no rows, so "no rows" can be told from "no flag" (or an older agent-report), as with today's `tokens_by_backend_kind`.
- **Rows**: one per version: `version` (the string of 2.1) and these numbers.
  - `sessions`: sessions in which this version wrote at least one main call in the period. A session resumed by another version counts once under each.
  - `first_call_prompt_tokens` (`Spread`): each first call goes under the version that wrote it (2.1). That is usually the header's version; in a session resumed by another version before its first main call, it is the resuming version.
  - `main_calls`, `prompt`, `cached`, `hit_calls`: totals of the main calls this version wrote.
  - `cached_share`: `cached ÷ prompt` (3 decimals); 0 when the prompt is 0.
  - `after_mcp_load` (`CallCell`): the calls of 2.3 under the version that wrote each.
  - `wait_sec` (`Dist`): the waits of the main calls this version wrote.
- **Order**: a JSON array, so the table prints in the same order.
  - By release number ascending (the three numbers `releaseRe` reads). Numbers compare by digit count, then character by character, so a number too large for `int` still has a place.
  - Within one release the tag itself comes first, then `git describe` output by its count of commits since the tag (compared the same way), then by the version string.
  - A version with only `-dirty` added (`v0.8.0-dirty`, say) takes the tag's place and falls after the tag by the string, before `git describe` output (stated after the second, pre-release verification).
  - Then `dev`, `other` and `unrecorded`.
- **Relation to today's items**: `versions` (sessions per header version) stays as it is. The total of `by_version`'s `sessions` can differ from `sessions.count` in both directions; the README says so.
  - Above: a session resumed by another version counts under each.
  - Below: a session with records in the period but no usage record of a main call in the period is in no row (a session that ended before any call, a server that returns no token counts).

### 2.5 The size of the output

- With `--by-version` the by-version table comes at the end of each runtime's output (after `anomalies`), so there is more to paste in the field.
- There is no flag that prints only the by-version table. The person pasting can then check the by-version numbers against the totals in the same output (and it keeps today's rule that the table and the JSON come from one aggregation).
- The number of rows is the number of versions in the records, with no cap (as for today's `versions`). One session can add no more versions than its header and its resumes.

### 2.6 Hostile and broken input

- Version strings go through `version()`: newlines, paths and long strings become `other`.
- A broken `version` in `resumed`: `unrecorded`, as in 2.1.
- A broken `usage`: an unreadable line, as today, and not a call.
- Negative token counts: added as received, as the current aggregation does, so the new items do not disagree with the existing ones; distributions sort them as they are.
- Records out of time order: waits stop at 0, as today.

### 2.7 Test design

All with synthetic records.

- **The first call**:
  - Only the first main call goes in, even when a call of another use (risk, for example) came first.
  - Both sides of the period's edge: with the header before the period and the first main call inside it, the call goes in; with the first main call before the period, the second call, inside it, does not.
  - p10, p50, p90 and max follow the same rank rule as `dist` (checked with ten known values).
- **Right after a load**:
  - The call right after a load goes in; the call after that does not.
  - A call that coincides with a resume, compaction, clear, reload or directory grant does not go in; nor does the first call when a load comes right after the start.
  - A call that coincides with an `added_directories` without `granted` does go in.
  - After a load before the period and a main call before the period, a call inside the period does not go in (the marks are lowered outside the period too).
  - A risk or other call between the load and the main call does not stop it going in (calls of other uses do not lower the marks).
  - With nagent v0.7.x, nagent v0.8.0 and gem-agent, the same call goes into `after_mcp_load`, and its place in `after_reset` or the time tables is as today.
- **By version**:
  - Without `--by-version`, the output has no `by_version`.
  - In a session resumed by another version, calls go under each version and `sessions` is 1 under both; the first call goes under the header's version. In a session resumed before its first main call, the first call goes under the resuming version.
  - After a `resumed` with no `version` the version is `unrecorded`; after a `resumed` with broken JSON it stays as it was.
  - With `--by-version` and no rows, `by_version` is an empty array.
  - Version strings from a tag, `git describe`, `dev` and a broken string (with a newline, a path) come out per 2.1. A marker string of free text appears nowhere in the output (added to today's leak test).
  - The order (`v0.10.0` after `v0.8.0`; `-10-g…` after `-9-g…`; a tag before `git describe` output of its release; a number too large for `int`; `dev`, `other`, `unrecorded` last).
  - The by-version `main_calls` add up to the overall `main_calls.calls`.
- **Table**: the table printed with `--by-version` carries the same values as the JSON (in the form of today's `cmd` tests).
- **Mutation check**: break the main conditions one at a time (`loaded && !rebuilt`, `sawMain`, the version update, the order) and confirm some test fails.

## 3. Development plan

- **Stage 0 (this document)**: write the design, pass one independent verification, get approval. Done when: approved.
- **Stage 1a: fix today's defect** (chapter 4, finding 10): a `usage` whose `source` is the empty string is non-main to `track` and main to `record`. One function decides whether a call is main, and only an absent `source` or `main` is main. The empty string still counts as `unrecorded` usage, but neither as a main call nor toward the context size. Tests added; one `fix:` commit. Done when: the tests pass and breaking the function fails them.
- **Stage 1: implementation and tests**: build chapter 2 and write the tests of 2.7. Done when: `make test` and `go vet` pass and no mutant survives the mutation check.
- **Stage 2: check against the maintainer's records**: on the maintainer's own records, the first-call distribution, the calls right after a load and the by-version numbers match an independently written script that counts the same way. The script and the local numbers do not go into the repository.
- **Stage 3: documentation and release**: update the README (English and Japanese), CHANGELOG and AGENTS.md, and move RFP addendum A's items into §2's list of items shown. Put the one command for the field (`agent-report --runtime nagent --by-version`) in the README. One independent verification before release. The version is v0.5.0 (a feature).

## 4. Independent verification record

### First pass (2026-12-04)

One subagent looked for errors in this design against RFP addendum A and the current code. It reported 10 findings, all accepted.

| # | Finding | Severity | Handling |
|---|---|---|---|
| 1 | Filing the first call under "the header's version" contradicts the definition "the version that wrote it" (when the session is resumed before its first call) | medium | Aligned to "the version that wrote it", with a test (2.4, 2.7) |
| 2 | The total of by-version `sessions` can also fall below `sessions.count` | medium | Stated that it differs in both directions (2.4) |
| 3 | The wording on sessions that started before the period reads against the `sawMain` definition | low to medium | Rewritten as decided by whether the first main call is in the period, with tests on both sides of the edge (2.2, 2.7) |
| 4 | An unreadable `resumed` is handled differently from today's `loadDeclares` | low | Aligned with `loadDeclares` (2.1) |
| 5 | Missing tests: marks not lowered outside the period, lowered on other uses, raised by `added_directories` without `granted` | medium | Three tests added and the directory grant defined (2.3, 2.7) |
| 6 | Gaps in the order rule (`-10-g` against `-9-g`, numbers too large for `int`) | low | Rule stated (2.4, 2.7) |
| 7 | With the flag and no rows, the output cannot be told from one without the flag | low | An empty array is shown (2.4, 2.7) |
| 8 | Imprecise notes in 2.3 (untagged nagent, the condition for `by_prefix_age`) | low | Rewritten (2.3) |
| 9 | Showing `dev` and `unrecorded` is a reading of the RFP's wording | low | Stated as a reading (1.2) |
| 10 | Today's defect: `track` and `record` disagree on a `usage` whose `source` is the empty string; also the wording of 2.5 and the limit of a first call with no usage record | low | The defect is fixed in stage 1a (chapter 3); the wording fixed and the limit written (2.2, 2.5) |

### Second pass: before release (2026-12-04)

One subagent checked the implementation against this design. It reported 8 findings, all accepted.

| # | Finding | Severity | Handling |
|---|---|---|---|
| 1 | A `usage` with wrongly typed fields (a number for `model`, say) was an unreadable line and out of `tokens`, yet a main call in `main_calls` and the new items, against 2.6. An older defect the new items inherited | low to medium | `track` now decodes as `record` does (one `fix:` commit, with a test) |
| 2 | Two surviving mutants: marking a version on a call outside the period, and putting an untimed call into a version's wait | medium | Two tests added; both mutants are caught |
| 3 | The test that the table carries the JSON's values compared no values | low | It now compares the rows' values |
| 4 | The cross-version test did not look at the time tables | low | It now checks `by_idle` too |
| 5 | In the README's table of items, the `by_version` row came before `anomalies` | low | Rows swapped |
| 6 | The Japanese README said the totals do not match (the English: need not) | low | Reworded to "need not" |
| 7 | AGENTS.md said three marks and listed four | low | Fixed |
| 8 | The design did not place a version with only `-dirty` added | note | Added to 2.4 |
