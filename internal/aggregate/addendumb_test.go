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

// The operator's text ends a notice turn, also where that text is stamped
// before the period (records out of time order): the rounds after it
// answer the operator, and are not the notices' turn's.
func TestOperatorTextStampedBeforeThePeriodEndsTheNoticeTurn(t *testing.T) {
	rt := runNagent(Options{Since: t0.Add(15 * time.Second)}, newSession("v0.10.0", mainModel).
		add(20, "notice_turn", noticed(1, 1)).
		add(20, "message", note()).
		add(21, "message", answer()).
		add(5, "message", user("go")).
		add(22, "message", answer()).
		add(23, "message", answer()))
	if want := (Dist{N: 1, P50: 1, P90: 1, Max: 1}); rt.NoticeTurns.RoundsPerTurn != want || rt.Turns.Count != 0 {
		t.Errorf("notice turns' rounds %+v, turns %d; want one notice turn of 1 round and no turn", rt.NoticeTurns.RoundsPerTurn, rt.Turns.Count)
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
	withComposition := func() *builder {
		return newSession("v0.9.0", mainModel).add(0, "prompt_composition", composed("first", 100, "start"))
	}
	for _, name := range []string{"gem-agent", "lagent"} {
		if rt := runAs(name, Options{}, withComposition()); rt.PromptComposition != nil {
			t.Errorf("%s: prompt_composition = %+v; want none", name, rt.PromptComposition)
		}
	}
	for _, name := range []string{"gem-agent", "lagent"} {
		if rt := runAs(name, Options{}, newSession("v0.10.0", mainModel).add(0, "background", bg("alarm_set", "model"))); rt.Background != nil {
			t.Errorf("%s: background = %+v; want none", name, rt.Background)
		}
	}
	if rt.Background == nil || rt.Background.ByOp == nil || rt.Background.Records != 0 {
		t.Errorf("nagent with nothing counted: background = %+v; want the item, empty", rt.Background)
	}
	timed := func() *builder {
		return newSession("v0.9.0", mainModel).add(0, "usage", timedCall("main", 1000, 1000, 100))
	}
	for _, name := range []string{"gem-agent", "lagent"} {
		if rt := runAs(name, Options{}, timed()); rt.ModelCallTime != nil {
			t.Errorf("%s: model_call_time = %+v; want none", name, rt.ModelCallTime)
		}
	}
	if rt.ModelCallTime == nil || len(rt.ModelCallTime) != 0 {
		t.Errorf("nagent with nothing counted: model_call_time = %+v; want the item, empty", rt.ModelCallTime)
	}
	if pc := rt.PromptComposition; pc == nil || pc.ByPrefix == nil || pc.ByCause == nil || pc.Records != 0 || pc.First.N != 0 {
		t.Errorf("nagent with nothing counted: prompt_composition = %+v; want the item, empty", pc)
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
		{"same", "kept", "compaction", "unchanged"}, // a cause says why a history is new; this one is not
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
		{"first", "first", "model_switch", "first_model_switch"}, // nagent v0.19.0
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
		"first_start", "first_resume", "first_clear", "first_model_switch", "first_other", "unrecorded", "other"}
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
	// Both unchanged calls came within 30 s, so that row of
	// unchanged_by_gap is the unchanged row under another name: the same
	// tokens, the same hit, the same waits.
	want := row(t, mc.ByChange, "unchanged")
	want.Bucket = "under_30s"
	if got := row(t, mc.UnchangedByGap, "under_30s"); got != want || got.HitCalls != 1 || got.WaitSecMiss.N != 1 {
		t.Errorf("unchanged_by_gap under_30s = %+v; want %+v", got, want)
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
	if got := rt.ModelCallTime["main"]; got != (CallTime{Calls: 3}) {
		t.Errorf("model_call_time[main] = %+v; want 3 calls, none timed", got)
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

// composed is a prompt_composition record whose system prompt is of
// system bytes, all of it in the base part.
func composed(prefix string, system int, causes ...string) map[string]any {
	return map[string]any{
		"causes": causes, "prefix": prefix, "system_bytes": system,
		"parts": map[string]int{"base": system},
		"decl":  map[string]int{"builtin": 20, "builtin_bytes": 9000, "mcp": 0, "mcp_bytes": 0},
	}
}

func one(v float64) Spread { return Spread{N: 1, P10: v, P50: v, P90: v, Max: v} }

func firstSizes(rt Runtime) []float64 {
	f := rt.PromptComposition.First
	if f.N != f.SystemBytes.N {
		panic("first.n is not the number of sizes")
	}
	// With one or two sessions the lowest and highest are all there is.
	switch f.N {
	case 0:
		return nil
	case 1:
		return []float64{f.SystemBytes.Max}
	}
	return []float64{f.SystemBytes.P10, f.SystemBytes.Max}
}

// The records by prefix and by cause. A record of two causes counts under
// both; a word twice, or two words this tool does not know, count once.
func TestPromptCompositionByPrefixAndCause(t *testing.T) {
	s := newSession("v0.9.0", mainModel).
		add(0, "prompt_composition", composed("first", 100, "start")).
		add(1, "prompt_composition", composed("same", 100, "clear", "mcp_reload")).
		add(2, "prompt_composition", composed("same", 100, "mcp_load", "mcp_load")).
		add(3, "prompt_composition", composed("tools", 100, "/a/later/word", "/another/later/word", "grant")).
		add(4, "prompt_composition", composed("both", 100)).
		add(5, "prompt_composition", map[string]any{"prefix": "system", "system_bytes": 100}).
		add(6, "prompt_composition", composed("/a/later/word", 100, "mcp_reload")).
		add(7, "prompt_composition", composed("", 100, "skills_reload", "mcp_settings", "resume"))
	pc := runNagent(Options{}, s).PromptComposition
	if pc.Records != 8 {
		t.Errorf("records = %d; want 8", pc.Records)
	}
	if want := map[string]int{"first": 1, "same": 2, "tools": 1, "both": 1, "system": 1, Other: 1, Unrecorded: 1}; !equal(pc.ByPrefix, want) {
		t.Errorf("by_prefix = %v; want %v", pc.ByPrefix, want)
	}
	want := map[string]CompositionCause{
		"start": {Records: 1}, "clear": {Records: 1, PrefixSame: 1},
		"mcp_reload": {Records: 2, PrefixSame: 1}, "mcp_load": {Records: 1, PrefixSame: 1},
		Other: {Records: 1}, "grant": {Records: 1}, Unrecorded: {Records: 2},
		"skills_reload": {Records: 1}, "mcp_settings": {Records: 1}, "resume": {Records: 1},
	}
	if len(pc.ByCause) != len(want) {
		t.Errorf("by_cause = %v; want %v", pc.ByCause, want)
	}
	for k, w := range want {
		if pc.ByCause[k] != w {
			t.Errorf("by_cause[%s] = %+v; want %+v", k, pc.ByCause[k], w)
		}
	}
}

// first holds a session's first prefix: the first record of its kind,
// with no main call before it, where that record is in the period.
func TestFirstCompositionIsTheSessionsFirstPrefix(t *testing.T) {
	since := Options{Since: t0.Add(10 * time.Second)}
	main := func() map[string]any { return usage("main", mainModel, 1000, 0) }
	for name, c := range map[string]struct {
		opts Options
		s    *builder
		want []float64
	}{
		"the first record": {Options{}, newSession("v0.9.0", mainModel).
			add(0, "prompt_composition", composed("first", 100, "start")).
			add(1, "usage", main()).
			add(2, "prompt_composition", composed("tools", 200, "mcp_reload")), []float64{100}},
		"a second record, before any main call": {Options{}, newSession("v0.9.0", mainModel).
			add(0, "prompt_composition", composed("first", 100, "start")).
			add(1, "prompt_composition", composed("first", 200, "start")), []float64{100}},
		"a first record after a main call": {Options{}, newSession("v0.9.0", mainModel).
			add(0, "usage", main()). // the session began under an older build
			add(1, "prompt_composition", composed("first", 100, "resume")), nil},
		"a first record after a call that is not the main loop's": {Options{}, newSession("v0.9.0", mainModel).
			add(0, "usage", usage("risk", sideModel, 10, 0)).
			add(1, "prompt_composition", composed("first", 100, "start")), []float64{100}},
		"a record outside the period": {since, newSession("v0.9.0", mainModel).
			add(0, "prompt_composition", composed("first", 100, "start")), nil},
		"the second record, the first outside the period": {since, newSession("v0.9.0", mainModel).
			add(0, "prompt_composition", composed("first", 100, "start")).
			add(20, "prompt_composition", composed("first", 200, "start")), nil},
		"a first record after a main call outside the period": {since, newSession("v0.9.0", mainModel).
			add(0, "usage", main()).
			add(20, "prompt_composition", composed("first", 200, "resume")), nil},
		"a first record inside the period": {since, newSession("v0.9.0", mainModel).
			add(0, "message", user("go")).
			add(20, "prompt_composition", composed("first", 200, "start")), []float64{200}},
	} {
		rt := runNagent(c.opts, c.s)
		if got := firstSizes(rt); len(got) != len(c.want) || (len(got) == 1 && got[0] != c.want[0]) {
			t.Errorf("%s: first sizes %v; want %v", name, got, c.want)
		}
	}
	// One prefix a session: two sessions, two.
	rt := runAs("nagent", Options{},
		newSession("v0.9.0", mainModel).add(0, "prompt_composition", composed("first", 100, "start")),
		newSession("v0.9.0", mainModel).add(0, "prompt_composition", composed("first", 300, "start")))
	if got := firstSizes(rt); len(got) != 2 || got[0] != 100 || got[1] != 300 {
		t.Errorf("two sessions: first sizes %v; want 100 and 300", got)
	}
}

// The parts of the first prefix: a part the record does not name is of
// no bytes, and the parts this tool has no name for are added up.
func TestFirstCompositionParts(t *testing.T) {
	rt := runNagent(Options{}, newSession("v0.9.0", mainModel).
		add(0, "prompt_composition", map[string]any{
			"causes": []string{"start"}, "prefix": "first", "system_bytes": 1000,
			"parts": map[string]int{
				"security": 1, "base": 2, "project_instructions": 3, "skills": 4, "memory": 5,
				"mcp_servers": 6, "mcp_forms": 7, "other": 9,
				"/a/later/part": 30, "/another/later/part": 12,
			},
			"decl": map[string]int{"builtin": 21, "builtin_bytes": 9000, "mcp": 4, "mcp_bytes": 700},
		}))
	want := FirstComposition{
		N: 1, SystemBytes: one(1000),
		Parts: CompositionParts{
			Security: one(1), Base: one(2), ProjectInstructions: one(3), Skills: one(4), Memory: one(5),
			MCPServers: one(6), MCPForms: one(7), MCPTrigger: one(0), Other: one(9), Unlisted: one(42),
		},
		DeclBuiltin: one(21), DeclBuiltinBytes: one(9000), DeclMCP: one(4), DeclMCPBytes: one(700),
	}
	if got := rt.PromptComposition.First; got != want {
		t.Errorf("first =\n%+v\nwant\n%+v", got, want)
	}
}

// The sizes are spread as the first call's prompt is.
func TestFirstCompositionSpread(t *testing.T) {
	var bs []*builder
	for i := 1; i <= 10; i++ {
		bs = append(bs, newSession("v0.9.0", mainModel).add(0, "prompt_composition", composed("first", i*100, "start")))
	}
	f := runAs("nagent", Options{}, bs...).PromptComposition.First
	if want := (Spread{N: 10, P10: 100, P50: 500, P90: 900, Max: 1000}); f.N != 10 || f.SystemBytes != want || f.Parts.Base != want {
		t.Errorf("first = %+v; want n 10 and %+v", f, want)
	}
	if want := (Spread{N: 10}); f.Parts.Memory != want {
		t.Errorf("a part no record names = %+v; want ten of no bytes", f.Parts.Memory)
	}
}

// A record that does not have the record's shape is an unreadable line,
// counts nowhere, and is not the session's first prefix.
func TestAnUnreadablePromptComposition(t *testing.T) {
	s := newSession("v0.9.0", mainModel)
	s.f.Records = append(s.f.Records,
		recordRaw(0, "prompt_composition", `{"causes":"start","prefix":"first","system_bytes":100}`),
		recordRaw(1, "prompt_composition", `{"causes":["start"],"prefix":"first","parts":["base"]}`),
		recordRaw(2, "prompt_composition", `{"causes":[7],"prefix":"first"}`),
		recordRaw(3, "prompt_composition", `"first"`))
	s.add(4, "prompt_composition", composed("first", 100, "start"))
	rt := runNagent(Options{}, s)
	pc := rt.PromptComposition
	if rt.Anomalies.UnreadableLines != 4 || pc.Records != 1 || pc.First.N != 1 {
		t.Errorf("unreadable lines %d, records %d, first %d; want 4, 1, 1", rt.Anomalies.UnreadableLines, pc.Records, pc.First.N)
	}
	// Outside the period it is not counted as unreadable either, and it
	// is still no first prefix: the readable one after it is.
	rt = runNagent(Options{Since: t0.Add(2500 * time.Millisecond)}, s)
	if pc := rt.PromptComposition; rt.Sessions.Count != 1 || rt.Anomalies.UnreadableLines != 1 || pc.Records != 1 || pc.First.N != 1 {
		t.Errorf("a period that starts inside the session: sessions %d, unreadable lines %d, records %d, first %d; want 1, 1, 1, 1",
			rt.Sessions.Count, rt.Anomalies.UnreadableLines, pc.Records, pc.First.N)
	}
}

// timedCall is a usage record with nagent's times on it, in milliseconds;
// a time of 0 is left out, as nagent leaves out one it did not measure.
func timedCall(source string, call, attempt, firstChunk int) map[string]any {
	u := usage(source, sideModel, 100, 0)
	for k, v := range map[string]int{"call_ms": call, "attempt_ms": attempt, "first_chunk_ms": firstChunk} {
		if v != 0 {
			u[k] = v
		}
	}
	return u
}

// model_call_time: nagent's own measure of each call, by the source the
// tokens are counted under.
func TestModelCallTime(t *testing.T) {
	s := newSession("v0.9.0", mainModel).
		add(0, "message", user("go")).
		add(1, "usage", timedCall("main", 2000, 2000, 500)).
		add(2, "usage", timedCall("main", 10_000, 4000, 1500)). // retried: 6 s before the attempt that answered
		add(3, "usage", usage("main", mainModel, 100, 0)).      // written before v0.9.0
		add(4, "usage", timedCall("risk", 1250, 1250, 0)).      // not streamed
		add(5, "usage", timedCall("risk", 1349, 1349, 0)).
		add(6, "usage", timedCall("agentic_file_search", 0, 0, 0)). // the children's sum: no time
		add(7, "usage", timedCall("/a/later/source", 3000, 3000, 100)).
		add(8, "usage", map[string]any{"model": sideModel, "prompt": 1, "call_ms": 700, "attempt_ms": 700})
	rt := runNagent(Options{}, s)
	want := map[string]CallTime{
		"main": {Calls: 3, Timed: 2, CallSec: Dist{N: 2, P50: 2, P90: 10, Max: 10}, CallSecTotal: 12, AttemptSecTotal: 6,
			FirstChunkSec: Dist{N: 2, P50: 0.5, P90: 1.5, Max: 1.5}},
		// 1.25 and 1.349 s: each is rounded for the distribution, the
		// total is rounded once.
		"risk":                {Calls: 2, Timed: 2, CallSec: Dist{N: 2, P50: 1.3, P90: 1.3, Max: 1.3}, CallSecTotal: 2.6, AttemptSecTotal: 2.6},
		"agentic_file_search": {Calls: 1},
		Other:                 {Calls: 1, Timed: 1, CallSec: Dist{N: 1, P50: 3, P90: 3, Max: 3}, CallSecTotal: 3, AttemptSecTotal: 3, FirstChunkSec: Dist{N: 1, P50: 0.1, P90: 0.1, Max: 0.1}},
		Unrecorded:            {Calls: 1, Timed: 1, CallSec: Dist{N: 1, P50: 0.7, P90: 0.7, Max: 0.7}, CallSecTotal: 0.7, AttemptSecTotal: 0.7},
	}
	if len(rt.ModelCallTime) != len(want) {
		t.Errorf("model_call_time = %+v; want %+v", rt.ModelCallTime, want)
	}
	for src, w := range want {
		if got := rt.ModelCallTime[src]; got != w {
			t.Errorf("model_call_time[%s] =\n%+v\nwant\n%+v", src, got, w)
		}
	}
	// The same records under the same keys as the tokens.
	if len(rt.Tokens) != len(rt.ModelCallTime) {
		t.Errorf("tokens has %d sources, model_call_time %d", len(rt.Tokens), len(rt.ModelCallTime))
	}
	for src, b := range rt.Tokens {
		if got := rt.ModelCallTime[src].Calls; got != b.Calls {
			t.Errorf("%s: model_call_time calls %d, tokens calls %d", src, got, b.Calls)
		}
	}
}

// A time of zero or less, or one that is no number, was not measured: the
// call is counted and not timed. The other times are read only from a
// call that is timed.
func TestModelCallTimeLeavesOutWhatWasNotMeasured(t *testing.T) {
	s := newSession("v0.9.0", mainModel)
	for i, u := range []map[string]any{
		with(usage("risk", sideModel, 1, 0), "call_ms", 0),
		with(usage("risk", sideModel, 1, 0), "call_ms", -4000),
		with(usage("risk", sideModel, 1, 0), "call_ms", "4000"),
		with(usage("risk", sideModel, 1, 0), "call_ms", nil),
		with(usage("risk", sideModel, 1, 0), "call_ms", map[string]int{"ms": 4000}),
		with(with(usage("risk", sideModel, 1, 0), "attempt_ms", 4000), "first_chunk_ms", 4000), // no call time
		with(with(with(usage("risk", sideModel, 1, 0), "call_ms", 1000), "attempt_ms", -9000), "first_chunk_ms", 0),
		with(with(with(usage("risk", sideModel, 1, 0), "call_ms", 1000), "attempt_ms", "900"), "first_chunk_ms", []int{1}),
	} {
		s.add(float64(i), "usage", u)
	}
	rt := runNagent(Options{}, s)
	want := CallTime{Calls: 8, Timed: 2, CallSec: Dist{N: 2, P50: 1, P90: 1, Max: 1}, CallSecTotal: 2}
	if got := rt.ModelCallTime["risk"]; got != want || rt.Anomalies.UnreadableLines != 0 {
		t.Errorf("model_call_time[risk] = %+v, unreadable lines %d; want %+v and 0", got, rt.Anomalies.UnreadableLines, want)
	}
}

// Calls outside the period are not timed; the evaluator calls of an
// intake record, which has no header, are.
func TestModelCallTimeOfThePeriodAndOfIntake(t *testing.T) {
	a := New("nagent", Options{Since: t0.Add(5 * time.Second)})
	a.Add(newSession("v0.9.0", mainModel).
		add(0, "usage", timedCall("risk", 9000, 9000, 0)).
		add(6, "usage", timedCall("risk", 1000, 1000, 0)).f)
	intake := &builder{}
	for _, at := range []float64{0, 10} {
		intake.add(at, "intake", map[string]any{"entry_id": "e", "run_id": "r", "perspective": "p"})
		intake.add(at+1, "usage", timedCall("intake", 2500, 2500, 0))
	}
	a.Add(intake.f)
	rt := a.Result()
	if want := (CallTime{Calls: 1, Timed: 1, CallSec: Dist{N: 1, P50: 1, P90: 1, Max: 1}, CallSecTotal: 1, AttemptSecTotal: 1}); rt.ModelCallTime["risk"] != want {
		t.Errorf("model_call_time[risk] = %+v; want %+v", rt.ModelCallTime["risk"], want)
	}
	if want := (CallTime{Calls: 1, Timed: 1, CallSec: Dist{N: 1, P50: 2.5, P90: 2.5, Max: 2.5}, CallSecTotal: 2.5, AttemptSecTotal: 2.5}); rt.ModelCallTime["intake"] != want {
		t.Errorf("model_call_time[intake] = %+v; want %+v", rt.ModelCallTime["intake"], want)
	}
}

func bg(op, by string) map[string]any {
	// The fields the report does not read are here to be left unread.
	d := map[string]any{"id": "/a/job/id", "lane": "/a/lane", "origin_session": "/a/session", "exit_status": 1, "duration_ms": 5, "late_ms": 7}
	if op != "" {
		d["op"] = op
	}
	if by != "" {
		d["by"] = by
	}
	return d
}

// background: nagent's job and alarm records by event, and for each
// event by who caused it.
func TestBackground(t *testing.T) {
	s := newSession("v0.10.0", mainModel)
	for i, r := range [][2]string{
		{"alarm_set", "model"}, {"alarm_set", "model"}, {"alarm_fired", "model"},
		{"alarm_cancelled", "operator"}, {"alarm_cancelled", "clear"}, {"alarm_cancelled", "session_end"},
		{"job_started", "model"}, {"job_ended", ""}, {"job_failed", ""},
		{"job_stopped", "model"}, {"job_stopped", "operator"}, {"job_stopped", "ceiling"},
		{"job_timed_out", "timeout"}, {"swept", "startup_sweep"},
		{"job_stopped", "/a/later/word"}, {"/a/later/op", "model"}, {"/another/later/op", ""}, {"", "operator"}, {"", ""},
	} {
		s.add(float64(i), "background", bg(r[0], r[1]))
	}
	rt := runNagent(Options{}, s)
	b := rt.Background
	want := map[string]map[string]int{
		"alarm_set": {"model": 2}, "alarm_fired": {"model": 1},
		"alarm_cancelled": {"operator": 1, "clear": 1, "session_end": 1},
		"job_started":     {"model": 1}, "job_ended": {byNone: 1}, "job_failed": {byNone: 1},
		"job_stopped":   {"model": 1, "operator": 1, "ceiling": 1, Other: 1},
		"job_timed_out": {"timeout": 1}, "swept": {"startup_sweep": 1},
		Other: {"model": 1, byNone: 1}, Unrecorded: {"operator": 1, byNone: 1},
	}
	if b.Records != 19 || len(b.ByOp) != len(want) {
		t.Errorf("background = %+v; want 19 records under %d events", b, len(want))
	}
	sum := 0
	for op, by := range want {
		got := b.ByOp[op]
		n := 0
		for _, c := range by {
			n += c
		}
		sum += got.Records
		if got.Records != n || !equal(got.By, by) {
			t.Errorf("by_op[%s] = %+v; want %d records, by %v", op, got, n, by)
		}
	}
	if sum != b.Records {
		t.Errorf("by_op adds up to %d; want records' %d", sum, b.Records)
	}
	if rt.Anomalies.UnknownRecordKinds != 0 || rt.Anomalies.UnreadableLines != 0 {
		t.Errorf("anomalies = %+v; want none", rt.Anomalies)
	}
}

// A background record outside the period is not counted; one that does
// not have the record's shape is an unreadable line.
func TestBackgroundOfThePeriodAndUnreadable(t *testing.T) {
	s := newSession("v0.10.0", mainModel).
		add(0, "background", bg("alarm_set", "model")).
		add(20, "background", bg("alarm_fired", "model"))
	s.f.Records = append(s.f.Records,
		recordRaw(21, "background", `{"op":["alarm_set"]}`),
		recordRaw(22, "background", `{"op":"alarm_set","by":7}`),
		recordRaw(23, "background", `"alarm_set"`))
	rt := runNagent(Options{Since: t0.Add(10 * time.Second)}, s)
	if b := rt.Background; b.Records != 1 || len(b.ByOp) != 1 || b.ByOp["alarm_fired"].Records != 1 || rt.Anomalies.UnreadableLines != 3 {
		t.Errorf("background = %+v, unreadable lines %d; want the one alarm fired, 3 lines", b, rt.Anomalies.UnreadableLines)
	}
}

// A time no nagent could have written — it writes whole milliseconds in
// an int64 — is not measured, like one that is no number. Added up, such
// values would leave the range of a float and the report could not be
// printed at all.
func TestATimeOutOfRangeIsNotMeasured(t *testing.T) {
	s := newSession("v0.9.0", mainModel).add(0, "message", user("go"))
	for i := 0; i < 300; i++ {
		u := with(changed("same", "kept", "", 1000, 1000), "since_prev_ms", 1.7e308)
		u = with(with(with(u, "call_ms", 1.7e308), "attempt_ms", 1.7e308), "first_chunk_ms", 1.7e308)
		s.add(float64(i+1), "usage", u)
	}
	// Under one millisecond is not a time nagent writes either.
	s.add(400, "usage", with(with(changed("same", "kept", "", 1000, 1000), "since_prev_ms", 0.5), "call_ms", 0.5))
	s.add(401, "usage", with(with(with(changed("same", "kept", "", 1000, 1000), "since_prev_ms", 1), "call_ms", 1), "attempt_ms", 9.3e18))
	rt := runNagent(Options{}, s)
	if _, err := json.Marshal(rt); err != nil {
		t.Fatalf("the report cannot be printed: %v", err)
	}
	if got := rt.ModelCallTime["main"]; got.Calls != 302 || got.Timed != 1 || got.CallSecTotal != 0 || got.AttemptSecTotal != 0 || got.FirstChunkSec.N != 0 {
		t.Errorf("model_call_time[main] = %+v; want 302 calls, one timed at a millisecond, nothing else", got)
	}
	gaps := rt.MainCalls.UnchangedByGap
	if row(t, gaps, "unrecorded").Calls != 301 || row(t, gaps, "under_30s").Calls != 1 || row(t, gaps, "900s_and_over").Calls != 0 {
		t.Errorf("unchanged_by_gap = %+v; want 301 unrecorded and one under 30 s", gaps)
	}
	if rt.Anomalies.UnreadableLines != 0 || rt.MainCalls.Calls != 302 {
		t.Errorf("unreadable lines %d, main calls %d; want 0, 302", rt.Anomalies.UnreadableLines, rt.MainCalls.Calls)
	}
}

// Only nagent writes notice_turn. In another runtime's transcript the
// record means nothing this tool knows, so it ends no turn there: the
// turns of gem-agent and lagent read as they did before the record was
// known, and no round goes to an item their reports do not have.
func TestANoticeTurnEndsNoTurnOfAnotherRuntime(t *testing.T) {
	s := func() *builder {
		return newSession("v0.101.0", mainModel).
			add(0, "message", user("first")).
			add(1, "message", answer()).
			add(2, "notice_turn", noticed(1, 1)).
			add(3, "message", answer()).
			add(4, "message", answer())
	}
	for _, name := range []string{"gem-agent", "lagent"} {
		rt := runAs(name, Options{}, s())
		wantTurns(t, rt, 1, 3, 3)
		if rt.NoticeTurns != nil || rt.Anomalies.UnknownRecordKinds != 0 {
			t.Errorf("%s: notice_turns %+v, unknown kinds %d; want none", name, rt.NoticeTurns, rt.Anomalies.UnknownRecordKinds)
		}
	}
	rt := runAs("nagent", Options{}, s())
	wantTurns(t, rt, 1, 1, 1)
}

// records, by_prefix and by_cause count the compositions in the period
// only, as first does.
func TestPromptCompositionCountsOnlyThePeriod(t *testing.T) {
	pc := runNagent(Options{Since: t0.Add(10 * time.Second)}, newSession("v0.9.0", mainModel).
		add(0, "prompt_composition", composed("first", 100, "start")).
		add(1, "prompt_composition", composed("same", 100, "mcp_load")).
		add(20, "prompt_composition", composed("same", 100, "clear", "mcp_reload"))).PromptComposition
	if pc.Records != 1 || !equal(pc.ByPrefix, map[string]int{"same": 1}) || len(pc.ByCause) != 2 ||
		pc.ByCause["clear"] != (CompositionCause{Records: 1, PrefixSame: 1}) || pc.ByCause["mcp_reload"] != (CompositionCause{Records: 1, PrefixSame: 1}) || pc.First.N != 0 {
		t.Errorf("prompt_composition = %+v; want the one record inside the period and no first", pc)
	}
}
