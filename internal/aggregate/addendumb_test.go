package aggregate

import (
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
