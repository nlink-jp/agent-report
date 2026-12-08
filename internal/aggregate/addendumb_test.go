package aggregate

import "testing"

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
