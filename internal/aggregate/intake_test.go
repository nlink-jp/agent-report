package aggregate

import (
	"testing"

	"github.com/nlink-jp/agent-report/internal/transcript"
)

// intakeFile is what nagent's worker writes when it evaluates a task at
// intake: no header, an intake record and a usage record per evaluator.
func intakeFile(at ...float64) transcript.File {
	b := &builder{}
	for _, t := range at {
		b.add(t, "intake", map[string]any{"entry_id": "e", "run_id": "r", "perspective": "p"})
		b.add(t+1, "usage", map[string]any{"source": "intake", "purpose": "risk", "backend_kind": "vertex", "model": sideModel, "prompt": 1000, "cached": 0, "output": 10, "thoughts": 5})
	}
	return b.f
}

// An intake record's evaluator calls count toward nagent's tokens; it is
// not a session and not a file missing its header.
func TestAnIntakeRecordCountsItsTokens(t *testing.T) {
	a := New("nagent", Options{Since: t0.Add(5e9)})
	a.Add(intakeFile(0, 10, 20)) // the first evaluator call is before the period
	rt := a.Result()
	if b := rt.Tokens["intake"]; b.Calls != 2 || b.Prompt != 2000 || b.Output != 20 {
		t.Errorf("tokens.intake = %+v; want 2 calls of 1000", b)
	}
	if rt.TokensByModel[sideModel].Calls != 2 || rt.TokensByBackendKind["vertex"].Calls != 2 {
		t.Errorf("by model %+v, by kind %+v; want 2 each", rt.TokensByModel, rt.TokensByBackendKind)
	}
	if rt.Sessions.Count != 0 || rt.Anomalies.FilesWithoutHeader != 0 || rt.Anomalies.UnknownRecordKinds != 0 {
		t.Errorf("sessions %d, anomalies %+v; want none", rt.Sessions.Count, rt.Anomalies)
	}
	if rt.MainCalls.Calls != 0 || rt.Context.MaxPromptTokensPerSession.N != 0 {
		t.Errorf("main calls = %d, max prompt %+v; want none", rt.MainCalls.Calls, rt.Context.MaxPromptTokensPerSession)
	}
}

// Only nagent writes intake records, and only a file of intake and usage
// records with at least one intake is one; anything else with no header
// stays an anomaly and counts nothing.
func TestOnlyAnIntakeRecordIsReadWithoutAHeader(t *testing.T) {
	usageOnly := &builder{}
	usageOnly.add(0, "usage", usage("main", mainModel, 1000, 0))
	withMessage := intakeFile(0)
	withMessage.Records = append(withMessage.Records, (&builder{}).add(3, "message", user("x")).f.Records...)
	broken := intakeFile(0)
	broken.Records[1].Data = []byte(`{"prompt":"x"}`)
	for _, c := range []struct {
		name, runtime string
		f             transcript.File
		tokens, fwh   int
		bad           int
	}{
		{"gem-agent", "gem-agent", intakeFile(0), 0, 1, 0},
		{"usage only", "nagent", usageOnly.f, 0, 1, 0},
		{"another kind", "nagent", withMessage, 0, 1, 0},
		{"an unreadable usage", "nagent", broken, 0, 0, 1},
	} {
		a := New(c.runtime, Options{})
		a.Add(c.f)
		rt := a.Result()
		n := 0
		for _, b := range rt.Tokens {
			n += b.Calls
		}
		if n != c.tokens || rt.Anomalies.FilesWithoutHeader != c.fwh || rt.Anomalies.UnreadableLines != c.bad {
			t.Errorf("%s: token calls %d, files without header %d, unreadable %d; want %d, %d, %d",
				c.name, n, rt.Anomalies.FilesWithoutHeader, rt.Anomalies.UnreadableLines, c.tokens, c.fwh, c.bad)
		}
	}
}
