package aggregate

import (
	"encoding/json"
	"testing"
	"time"
)

// Tests for RFP addendum B (design-addendum-b §2.11): the records nagent
// added from v0.9.0 on.

// nagent writes prompt_composition before a main call whose prefix it
// composed, background for an alarm or a job, and notice_turn when
// notices start a turn of their own.
func TestTheKindsNagentAddedAreKnown(t *testing.T) {
	s := newSession("v0.11.0", mainModel).
		add(1, "prompt_composition", map[string]any{"causes": []string{"start"}, "prefix": "first"}).
		add(2, "background", map[string]any{"op": "alarm_set", "by": "model"}).
		add(3, "notice_turn", map[string]any{"outcome": "held_at_bound", "notices": 1}).
		add(4, "some_later_kind", map[string]any{})
	if rt := runNagent(Options{}, s); rt.Anomalies.UnknownRecordKinds != 1 {
		t.Errorf("unknown kinds = %d; want 1 (only the kind no runtime writes)", rt.Anomalies.UnknownRecordKinds)
	}
}

// note is the runtime note that carries notices into the conversation.
func note() map[string]any {
	return user("note from nagent: a background job ended")
}

func noticeTurnRecord(outcome string) map[string]any {
	return map[string]any{"outcome": outcome, "notices": 1, "chain": 1}
}

func wantTurns(t *testing.T, rt Runtime, count int, max, p50 float64) {
	t.Helper()
	if d := rt.Turns.RoundsPerTurn; rt.Turns.Count != count || d.N != count || d.Max != max || d.P50 != p50 {
		t.Errorf("turns %d, rounds per turn %+v; want %d turns, p50 %v, max %v", rt.Turns.Count, d, count, p50, max)
	}
}

// The rounds of a turn that notices started answer the notices. They are
// no rounds of the operator's turn before it.
func TestANoticeTurnEndsTheOperatorsTurn(t *testing.T) {
	rt := runNagent(Options{}, newSession("v0.10.0", mainModel).
		add(0, "message", user("first")).
		add(1, "message", answer()).
		add(10, "notice_turn", noticeTurnRecord("started")).
		add(10, "message", note()).
		add(11, "message", answer()).
		add(12, "message", answer()).
		add(13, "message", answer()).
		add(20, "notice_turn", noticeTurnRecord("started")).
		add(20, "message", note()).
		add(21, "message", answer()).
		add(30, "message", user("second")).
		add(31, "message", answer()).
		add(32, "message", answer()))
	wantTurns(t, rt, 2, 2, 1)
}

// Notices that arrive with the operator's text are the operator's turn:
// nagent writes no notice_turn, and the note comes before the text.
func TestNoticesWithTheOperatorsTextAreTheOperatorsTurn(t *testing.T) {
	rt := runNagent(Options{}, newSession("v0.10.0", mainModel).
		add(0, "message", user("first")).
		add(1, "message", answer()).
		add(10, "message", note()).
		add(10, "message", user("second")).
		add(11, "message", answer()).
		add(12, "message", answer()))
	wantTurns(t, rt, 2, 2, 1)
}

// Notices held back at the bound start no turn, so the operator's turn
// goes on.
func TestNoticesHeldAtTheBoundEndNoTurn(t *testing.T) {
	rt := runNagent(Options{}, newSession("v0.10.0", mainModel).
		add(0, "message", user("first")).
		add(1, "message", answer()).
		add(2, "notice_turn", noticeTurnRecord("held_at_bound")).
		add(3, "notice_turn", noticeTurnRecord("a word of a later version")).
		add(4, "notice_turn", map[string]any{}).
		add(5, "message", answer()))
	wantTurns(t, rt, 1, 2, 2)
}

// A notice_turn that cannot be read is an unreadable line and ends nothing.
func TestAnUnreadableNoticeTurnEndsNoTurn(t *testing.T) {
	s := newSession("v0.10.0", mainModel).
		add(0, "message", user("first")).
		add(1, "message", answer())
	s.f.Records = append(s.f.Records,
		recordRaw(2, "notice_turn", `"started"`),
		recordRaw(3, "notice_turn", `{"outcome":7}`))
	s.add(4, "message", answer())
	rt := runNagent(Options{}, s)
	wantTurns(t, rt, 1, 2, 2)
	if rt.Anomalies.UnreadableLines != 2 {
		t.Errorf("unreadable lines = %d; want 2", rt.Anomalies.UnreadableLines)
	}
}

// A notice turn that started before the period is not the operator's
// either: its rounds inside the period go nowhere.
func TestANoticeTurnFromBeforeThePeriod(t *testing.T) {
	rt := runNagent(Options{Since: t0.Add(15 * time.Second)}, newSession("v0.10.0", mainModel).
		add(0, "message", user("first")).
		add(1, "message", answer()).
		add(10, "notice_turn", noticeTurnRecord("started")).
		add(10, "message", note()).
		add(16, "message", answer()).
		add(30, "message", user("second")).
		add(31, "message", answer()))
	wantTurns(t, rt, 1, 1, 1)
}

// Records out of time order: a notice_turn stamped before the period, in
// the middle of an operator's turn inside it, still ends that turn — as a
// message stamped before the period does.
func TestANoticeTurnStampedBeforeThePeriodEndsTheTurn(t *testing.T) {
	rt := runNagent(Options{Since: t0.Add(15 * time.Second)}, newSession("v0.10.0", mainModel).
		add(20, "message", user("first")).
		add(21, "message", answer()).
		add(5, "notice_turn", noticeTurnRecord("started")).
		add(22, "message", note()).
		add(23, "message", answer()).
		add(24, "message", answer()))
	wantTurns(t, rt, 1, 1, 1)
}

func noticed(notices, chain int) map[string]any {
	return map[string]any{"outcome": "started", "notices": notices, "chain": chain}
}

// notice_turns: the turns notices started, apart from the operator's.
func TestNoticeTurns(t *testing.T) {
	s := newSession("v0.10.0", mainModel).
		add(0, "message", user("first")).
		add(1, "message", answer()).
		add(10, "notice_turn", noticed(2, 1)).
		add(10, "message", note()).
		add(11, "message", answer()).
		add(12, "message", answer()).
		add(13, "message", answer()).
		add(20, "notice_turn", noticed(1, 2)). // a second one right after: its own turn
		add(20, "message", note()).
		add(21, "message", answer()).
		add(22, "notice_turn", noticeTurnRecord("held_at_bound")). // starts nothing
		add(23, "notice_turn", noticeTurnRecord("a word of a later version")).
		add(24, "notice_turn", map[string]any{"notices": 9, "chain": 9}).
		add(25, "message", answer()).
		add(30, "message", user("second")).
		add(31, "message", answer()).
		add(40, "notice_turn", noticed(-5, -3)). // open at the session's end
		add(40, "message", note())
	rt := runNagent(Options{}, s)
	wantTurns(t, rt, 2, 1, 1)
	nt := rt.NoticeTurns
	if nt == nil {
		t.Fatal("nagent's report has no notice_turns")
	}
	if want := map[string]int{"started": 3, "held_at_bound": 1, Other: 1, Unrecorded: 1}; !equal(nt.ByOutcome, want) {
		t.Errorf("by_outcome = %v; want %v", nt.ByOutcome, want)
	}
	// The held and unread records carry numbers too; only a started turn's count.
	if nt.Notices != 3 || nt.MaxChain != 2 {
		t.Errorf("notices %d max chain %d; want 3, 2 (a negative count is none)", nt.Notices, nt.MaxChain)
	}
	if want := (Dist{N: 3, P50: 2, P90: 3, Max: 3}); nt.RoundsPerTurn != want {
		t.Errorf("rounds per turn = %+v; want %+v", nt.RoundsPerTurn, want)
	}
	if nt.RoundsPerTurn.N != nt.ByOutcome["started"] {
		t.Errorf("turns counted %d, started records %d", nt.RoundsPerTurn.N, nt.ByOutcome["started"])
	}
}

// A notice turn from before the period is counted nowhere, nor are its
// rounds inside the period; one inside it is, and the operator's text
// ends it.
func TestNoticeTurnsCountOnlyThePeriod(t *testing.T) {
	rt := runNagent(Options{Since: t0.Add(15 * time.Second)}, newSession("v0.10.0", mainModel).
		add(10, "notice_turn", noticed(4, 7)).
		add(10, "message", note()).
		add(16, "message", answer()).
		add(20, "notice_turn", noticed(1, 1)).
		add(20, "message", note()).
		add(21, "message", answer()).
		add(30, "message", user("go")).
		add(31, "message", answer()).
		add(32, "message", answer()))
	nt := rt.NoticeTurns
	if want := map[string]int{"started": 1}; !equal(nt.ByOutcome, want) || nt.Notices != 1 || nt.MaxChain != 1 {
		t.Errorf("notice turns = %+v; want one started turn of 1 notice, chain 1", nt)
	}
	if want := (Dist{N: 1, P50: 1, P90: 1, Max: 1}); nt.RoundsPerTurn != want {
		t.Errorf("rounds per turn = %+v; want %+v", nt.RoundsPerTurn, want)
	}
	wantTurns(t, rt, 1, 2, 2)
}

// A notice turn stamped before the period ends the turn that was open and
// is itself not counted (records out of time order).
func TestANoticeTurnStampedBeforeThePeriodIsNotCounted(t *testing.T) {
	rt := runNagent(Options{Since: t0.Add(15 * time.Second)}, newSession("v0.10.0", mainModel).
		add(20, "notice_turn", noticed(1, 1)).
		add(20, "message", note()).
		add(21, "message", answer()).
		add(5, "notice_turn", noticed(1, 2)).
		add(22, "message", note()).
		add(23, "message", answer()))
	nt := rt.NoticeTurns
	if want := (Dist{N: 1, P50: 1, P90: 1, Max: 1}); nt.RoundsPerTurn != want || nt.ByOutcome["started"] != 1 || nt.MaxChain != 1 {
		t.Errorf("notice turns = %+v; want the one turn inside the period, of 1 round", nt)
	}
}

// An unreadable notice_turn is counted nowhere but in the unreadable lines.
func TestAnUnreadableNoticeTurnIsNotCounted(t *testing.T) {
	s := newSession("v0.10.0", mainModel)
	s.f.Records = append(s.f.Records,
		recordRaw(1, "notice_turn", `{"outcome":"started","notices":"two"}`),
		recordRaw(2, "notice_turn", `[]`))
	s.add(3, "message", answer())
	rt := runNagent(Options{}, s)
	if nt := rt.NoticeTurns; len(nt.ByOutcome) != 0 || nt.RoundsPerTurn.N != 0 || rt.Anomalies.UnreadableLines != 2 {
		t.Errorf("notice turns %+v, unreadable lines %d; want nothing counted, 2 lines", nt, rt.Anomalies.UnreadableLines)
	}
}

// The items nagent alone has are absent from the other runtimes' reports
// and present in nagent's with nothing counted.
func TestAddendumBItemsAreNagentsOnly(t *testing.T) {
	withNotice := func() *builder {
		return newSession("v0.10.0", mainModel).
			add(0, "notice_turn", noticed(1, 1)).
			add(1, "message", answer())
	}
	for _, name := range []string{"gem-agent", "lagent"} {
		if rt := runAs(name, Options{}, withNotice()); rt.NoticeTurns != nil {
			t.Errorf("%s: notice_turns = %+v; want none", name, rt.NoticeTurns)
		}
	}
	rt := New("nagent", Options{}).Result()
	if rt.NoticeTurns == nil || rt.NoticeTurns.ByOutcome == nil {
		t.Errorf("nagent with nothing counted: notice_turns = %+v; want the item, empty", rt.NoticeTurns)
	}
}

// Result can be asked twice and answers the same.
func TestResultLeavesTheAggregatorAlone(t *testing.T) {
	a := New("nagent", Options{})
	a.Add(newSession("v0.10.0", mainModel).
		add(0, "notice_turn", noticed(1, 1)).
		add(1, "message", answer()).f)
	first, second := a.Result(), a.Result()
	if first.NoticeTurns.RoundsPerTurn != second.NoticeTurns.RoundsPerTurn || first.NoticeTurns == second.NoticeTurns {
		t.Errorf("two results: %+v and %+v", first.NoticeTurns, second.NoticeTurns)
	}
}

// changed is a main call's usage record with nagent's words on it; a
// word left empty is left out of the record.
func changed(prefix, history, cause string, prompt, cached int) map[string]any {
	u := usage("main", mainModel, prompt, cached)
	for k, v := range map[string]string{"prefix": prefix, "history": history, "history_cause": cause} {
		if v != "" {
			u[k] = v
		}
	}
	return u
}

func with(u map[string]any, k string, v any) map[string]any {
	u[k] = v
	return u
}

func buckets(cells []CallCell) []string {
	out := make([]string, 0, len(cells))
	for _, c := range cells {
		out = append(out, c.Bucket)
	}
	return out
}

func sameStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// Every pair of words nagent writes has its row; the rows print in a
// fixed order, the empty ones too.
func TestChangeRow(t *testing.T) {
	for _, c := range []struct{ prefix, history, cause, want string }{
		{"same", "kept", "", "unchanged"},
		{"same", "rewritten", "compaction", "history_compaction"},
		{"same", "rewritten", "unknown", "history_unknown"},
		{"same", "rewritten", "", "history_other"},
		{"same", "rewritten", "resume", "history_other"},
		{"same", "rewritten", "/a/word/of/a/later/version", "history_other"},
		{"system", "kept", "", "system_changed"},
		{"tools", "kept", "", "tools_changed"},
		{"both", "kept", "", "both_changed"},
		// The prefix and the conversation both changed: the prefix names it.
		{"system", "rewritten", "compaction", "system_changed"},
		{"tools", "rewritten", "unknown", "tools_changed"},
		{"both", "rewritten", "compaction", "both_changed"},
		{"first", "first", "start", "first_start"},
		{"first", "first", "resume", "first_resume"},
		{"first", "first", "clear", "first_clear"},
		{"first", "first", "", "first_other"},
		{"first", "first", "compaction", "first_other"},
		{"first", "first", "unknown", "first_other"},
		// Written before v0.9.0, whatever else the record says.
		{"", "", "", Unrecorded},
		{"", "kept", "start", Unrecorded},
		// Words outside the sets, a record with no history, and the
		// pairs nagent does not write.
		{"/a/word/of/a/later/version", "kept", "", Other},
		{"same", "/a/word/of/a/later/version", "", Other},
		{"same", "", "", Other},
		{"system", "", "", Other},
		{"same", "first", "start", Other},
		{"first", "kept", "", Other},
		{"first", "rewritten", "compaction", Other},
		{"system", "first", "start", Other},
		{"tools", "first", "", Other},
		{"both", "first", "", Other},
	} {
		if got := changeRow(c.prefix, c.history, c.cause); got != c.want {
			t.Errorf("changeRow(%q, %q, %q) = %q; want %q", c.prefix, c.history, c.cause, got, c.want)
		}
	}
}

func TestByChangePrintsEveryRowInOrder(t *testing.T) {
	mc := New("nagent", Options{}).Result().MainCalls
	want := []string{"unchanged", "history_compaction", "history_unknown", "history_other",
		"system_changed", "tools_changed", "both_changed",
		"first_start", "first_resume", "first_clear", "first_other", "unrecorded", "other"}
	if got := buckets(mc.ByChange); !sameStrings(got, want) {
		t.Errorf("by_change rows = %v; want %v", got, want)
	}
	want = []string{"under_30s", "30s_to_60s", "60s_to_120s", "120s_to_300s", "300s_to_900s", "900s_and_over", "unrecorded"}
	if got := buckets(mc.UnchangedByGap); !sameStrings(got, want) {
		t.Errorf("unchanged_by_gap rows = %v; want %v", got, want)
	}
	// And again: drawing the rows must not grow the list they are drawn from.
	if got := buckets(New("nagent", Options{}).Result().MainCalls.ByIdle); len(got) != 6 {
		t.Errorf("by_idle rows = %v; want the six gaps", got)
	}
	for _, name := range []string{"gem-agent", "lagent"} {
		if mc := New(name, Options{}).Result().MainCalls; mc.ByChange != nil || mc.UnchangedByGap != nil {
			t.Errorf("%s: by_change %v, unchanged_by_gap %v; want neither", name, mc.ByChange, mc.UnchangedByGap)
		}
	}
}

// Each main call is in exactly one row of by_change, with its tokens, its
// hit and its wait as the other tables have them.
func TestByChange(t *testing.T) {
	s := newSession("v0.9.0", mainModel).
		add(0, "message", user("go")).
		add(2, "usage", changed("first", "first", "start", 1000, 0)).
		add(3, "usage", with(changed("same", "kept", "", 2000, 1900), "since_prev_ms", 1000)).
		add(7, "usage", with(changed("same", "kept", "", 3000, 0), "since_prev_ms", 4000)).
		add(8, "usage", changed("same", "rewritten", "compaction", 500, 0)).
		add(9, "usage", changed("tools", "rewritten", "compaction", 600, 0)).
		add(10, "usage", usage("main", mainModel, 700, 700)). // before v0.9.0
		add(11, "usage", changed("same", "first", "", 800, 0)).
		add(12, "usage", with(changed("same", "kept", "", 900, 900), "source", "risk")) // not a main call
	mc := runNagent(Options{}, s).MainCalls
	for bucket, want := range map[string]CallCell{
		"first_start":        {Calls: 1, Prompt: 1000, WaitSecMiss: Dist{N: 1, P50: 2, P90: 2, Max: 2}},
		"unchanged":          {Calls: 2, Prompt: 5000, Cached: 1900, HitCalls: 1, WaitSecHit: Dist{N: 1, P50: 1, P90: 1, Max: 1}, WaitSecMiss: Dist{N: 1, P50: 4, P90: 4, Max: 4}},
		"history_compaction": {Calls: 1, Prompt: 500, WaitSecMiss: Dist{N: 1, P50: 1, P90: 1, Max: 1}},
		"tools_changed":      {Calls: 1, Prompt: 600, WaitSecMiss: Dist{N: 1, P50: 1, P90: 1, Max: 1}},
		"unrecorded":         {Calls: 1, Prompt: 700, Cached: 700, HitCalls: 1, WaitSecHit: Dist{N: 1, P50: 1, P90: 1, Max: 1}},
		"other":              {Calls: 1, Prompt: 800, WaitSecMiss: Dist{N: 1, P50: 1, P90: 1, Max: 1}},
		"system_changed":     {},
	} {
		want.Bucket = bucket
		if got := row(t, mc.ByChange, bucket); got != want {
			t.Errorf("by_change %s = %+v; want %+v", bucket, got, want)
		}
	}
	if mc.Calls != 7 || total(mc.ByChange) != mc.Calls {
		t.Errorf("calls %d, by_change adds up to %d; want 7 and 7", mc.Calls, total(mc.ByChange))
	}
	if got := total(mc.UnchangedByGap); got != row(t, mc.ByChange, "unchanged").Calls {
		t.Errorf("unchanged_by_gap adds up to %d; want unchanged's %d", got, row(t, mc.ByChange, "unchanged").Calls)
	}
}

// The unchanged calls by the gap nagent measured. A call with no gap, or
// one of zero or less, is unrecorded; a call that is not unchanged is in
// no row.
func TestUnchangedByGap(t *testing.T) {
	s := newSession("v0.9.0", mainModel).add(0, "message", user("go"))
	at := 1.0
	call := func(u map[string]any) { s.add(at, "usage", u); at++ }
	for _, ms := range []any{1, 29_999, 30_000, 59_999.5, 60_000, 119_999, 120_000, 299_999, 300_000, 899_999, 900_000, 86_400_000} {
		call(with(changed("same", "kept", "", 1000, 1000), "since_prev_ms", ms))
	}
	call(changed("same", "kept", "", 1000, 0))                              // no gap
	call(with(changed("same", "kept", "", 1000, 0), "since_prev_ms", 0))    // not measured
	call(with(changed("same", "kept", "", 1000, 0), "since_prev_ms", -5))   // not measured
	call(with(changed("same", "kept", "", 1000, 0), "since_prev_ms", "40")) // no number
	call(with(changed("same", "kept", "", 1000, 0), "since_prev_ms", nil))  // no number
	call(with(changed("same", "kept", "", 1000, 0), "since_prev_ms", []int{40_000}))
	call(with(changed("tools", "kept", "", 1000, 0), "since_prev_ms", 1000)) // not unchanged
	call(with(changed("first", "first", "start", 1000, 0), "since_prev_ms", 1000))
	call(with(usage("main", mainModel, 1000, 0), "since_prev_ms", 1000)) // before v0.9.0
	rt := runNagent(Options{}, s)
	mc := rt.MainCalls
	for bucket, want := range map[string]int{
		"under_30s": 2, "30s_to_60s": 2, "60s_to_120s": 2, "120s_to_300s": 2, "300s_to_900s": 2, "900s_and_over": 2,
		"unrecorded": 6,
	} {
		if got := row(t, mc.UnchangedByGap, bucket).Calls; got != want {
			t.Errorf("unchanged_by_gap %s = %d calls; want %d", bucket, got, want)
		}
	}
	if got, want := total(mc.UnchangedByGap), row(t, mc.ByChange, "unchanged").Calls; got != 18 || got != want {
		t.Errorf("unchanged_by_gap adds up to %d, unchanged is %d; want 18 and 18", got, want)
	}
	if got := row(t, mc.UnchangedByGap, "unrecorded"); got.Prompt != 6000 || got.HitCalls != 0 {
		t.Errorf("unchanged_by_gap unrecorded = %+v; want 6000 prompt tokens, no hit", got)
	}
	if rt.Anomalies.UnreadableLines != 0 || mc.Calls != 21 {
		t.Errorf("unreadable lines %d, calls %d; want 0, 21", rt.Anomalies.UnreadableLines, mc.Calls)
	}
}

// A new field of the wrong type loses nothing that was counted before the
// field existed: the record is no unreadable line, its tokens and its
// call count, and only the new tables read it as carrying nothing.
func TestAnOddNewUsageFieldLosesNoRecord(t *testing.T) {
	odd := func(prompt int) map[string]any {
		u := usage("main", mainModel, prompt, prompt)
		for _, k := range []string{"prefix", "history", "history_cause"} {
			u[k] = 7
		}
		for _, k := range []string{"since_prev_ms", "call_ms", "attempt_ms", "first_chunk_ms"} {
			u[k] = "soon"
		}
		return u
	}
	build := func(u func(int) map[string]any) Runtime {
		return runNagent(Options{}, newSession("v0.9.0", mainModel).
			add(0, "message", user("go")).
			add(1, "usage", u(1000)).
			add(2, "mcp_advertise", map[string]any{}).
			add(40, "usage", u(2000)).
			add(41, "compaction", map[string]any{}).
			add(42, "usage", u(3000)))
	}
	rt := build(odd)
	plain := build(func(prompt int) map[string]any { return usage("main", mainModel, prompt, prompt) })
	if rt.Anomalies.UnreadableLines != 0 || rt.Tokens["main"].Calls != 3 || rt.MainCalls.Calls != 3 {
		t.Fatalf("unreadable lines %d, tokens calls %d, main calls %d; want 0, 3, 3",
			rt.Anomalies.UnreadableLines, rt.Tokens["main"].Calls, rt.MainCalls.Calls)
	}
	if got := row(t, rt.MainCalls.ByChange, "unrecorded").Calls; got != 3 {
		t.Errorf("by_change unrecorded = %d; want 3", got)
	}
	// The tables that were there before read the same with and without.
	a, _ := json.Marshal([]any{rt.Tokens, rt.MainCalls.AfterReset, rt.MainCalls.ByIdle, rt.MainCalls.ByPrefixAge, rt.MainCalls.AfterMCPLoad, rt.MainCalls.ByPromptSize})
	b, _ := json.Marshal([]any{plain.Tokens, plain.MainCalls.AfterReset, plain.MainCalls.ByIdle, plain.MainCalls.ByPrefixAge, plain.MainCalls.AfterMCPLoad, plain.MainCalls.ByPromptSize})
	if string(a) != string(b) {
		t.Errorf("with odd new fields:\n%s\nwithout:\n%s", a, b)
	}
}

// The words nagent writes change no table that was there before them.
func TestTheNewWordsLeaveTheOldTablesAlone(t *testing.T) {
	build := func(u func(prefix, history, cause string, prompt, cached int) map[string]any) MainCalls {
		return runNagent(Options{}, newSession("v0.9.0", mainModel).
			add(0, "message", user("go")).
			add(1, "usage", u("first", "first", "start", 1000, 0)).
			add(2, "mcp_advertise", map[string]any{}).
			add(40, "usage", with(u("same", "kept", "", 2000, 2000), "since_prev_ms", 900_000)).
			add(41, "compaction", map[string]any{}).
			add(42, "usage", u("tools", "rewritten", "compaction", 3000, 0))).MainCalls
	}
	mc := build(changed)
	plain := build(func(_, _, _ string, prompt, cached int) map[string]any {
		return usage("main", mainModel, prompt, cached)
	})
	a, _ := json.Marshal([]any{mc.AfterReset, mc.ByIdle, mc.ByPrefixAge, mc.AfterMCPLoad, mc.ByPromptSize, mc.WaitSec})
	b, _ := json.Marshal([]any{plain.AfterReset, plain.ByIdle, plain.ByPrefixAge, plain.AfterMCPLoad, plain.ByPromptSize, plain.WaitSec})
	if string(a) != string(b) {
		t.Errorf("with the words:\n%s\nwithout:\n%s", a, b)
	}
	// By the records' timestamps the second call started as the first
	// ended; nagent's own gap puts it in the top row. Neither table is
	// read from the other's measure.
	if row(t, mc.ByIdle, "under_30s").Calls != 1 || row(t, mc.UnchangedByGap, "900s_and_over").Calls != 1 {
		t.Errorf("by_idle %+v, unchanged_by_gap %+v", mc.ByIdle, mc.UnchangedByGap)
	}
}

// A call outside the period is in neither table.
func TestByChangeCountsOnlyThePeriod(t *testing.T) {
	mc := runNagent(Options{Since: t0.Add(10 * time.Second)}, newSession("v0.9.0", mainModel).
		add(0, "message", user("go")).
		add(1, "usage", changed("first", "first", "start", 1000, 0)).
		add(2, "usage", with(changed("same", "kept", "", 1000, 1000), "since_prev_ms", 500)).
		add(20, "usage", with(changed("same", "kept", "", 1000, 1000), "since_prev_ms", 18_000))).MainCalls
	if total(mc.ByChange) != 1 || total(mc.UnchangedByGap) != 1 || row(t, mc.ByChange, "first_start").Calls != 0 {
		t.Errorf("by_change %+v\nunchanged_by_gap %+v\nwant the one call inside the period", mc.ByChange, mc.UnchangedByGap)
	}
}
