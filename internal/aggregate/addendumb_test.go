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
