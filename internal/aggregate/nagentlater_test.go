package aggregate

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/nlink-jp/agent-report/internal/transcript"
)

// The records nagent added from v0.13.0 to v0.19.0: risk_cut (v0.13.0),
// title and title_failed (v0.14.0), model_switch (v0.19.0), and the usage
// source session_title (v0.14.0).

func titleRecord() map[string]any {
	return map[string]any{"title": "Notes on the quarterly review", "source": "auto"}
}

func switchRecord(cause string) map[string]any {
	return map[string]any{"cause": cause, "set": "work.toml", "version": "v0.19.0", "uses": []map[string]any{
		{"purpose": "main", "backend": "work", "backend_kind": "vertex", "model": mainModel,
			"dest": map[string]any{"kind": "vertex", "project": "acme-prod", "location": "us-central1", "bucket": "acme-media"}},
	}}
}

// laterSession is one nagent session of two operator turns, with or
// without the records that change no count: the title records, a cut
// risk judgment and a switch recorded at a resume.
func laterSession(withNew bool) *builder {
	b := newSession("v0.19.0", mainModel).
		add(0, "message", user("first")).
		add(2, "usage", usage("main", mainModel, 10_000, 0)).
		add(2, "message", calls(call("write_file", map[string]any{"path": "a"}))).
		add(3, "usage", usage("risk", sideModel, 1_000, 0))
	if withNew {
		b.add(3.5, "risk_cut", map[string]any{"model": sideModel, "call_ms": 400})
	}
	b.add(4, "auto_decision", map[string]any{"name": "write_file", "approved": true, "tier": "review", "model": true}).
		add(5, "message", result("write_file", "ok")).
		add(8, "usage", usage("main", mainModel, 11_000, 10_000)).
		add(8, "message", answer())
	if withNew {
		b.add(9, "title", titleRecord()).
			add(9.5, "title_failed", map[string]any{"reason": "timeout"}).
			add(10, "resumed", map[string]any{"version": "v0.19.0", "origin": "interactive"}).
			add(10, "model_switch", switchRecord("resume"))
	} else {
		b.add(10, "resumed", map[string]any{"version": "v0.19.0", "origin": "interactive"})
	}
	return b.add(20, "message", user("second")).
		add(25, "usage", usage("main", mainModel, 12_000, 0)).
		add(25, "message", answer())
}

// The new kinds are known, and none of them changes a count: the report
// of a session that holds them is the report of the same session
// without them. None of them is a message, so the turns stay as they
// were; a switch at a resume leaves the call after it a resume's.
func TestTheKindsNagentAddedFromV013AreKnownAndChangeNoCount(t *testing.T) {
	with, without := runNagent(Options{}, laterSession(true)), runNagent(Options{}, laterSession(false))
	if with.Anomalies.UnknownRecordKinds != 0 {
		t.Fatalf("unknown kinds = %d; want 0", with.Anomalies.UnknownRecordKinds)
	}
	a, _ := json.Marshal(with)
	b, _ := json.Marshal(without)
	if string(a) != string(b) {
		t.Errorf("the new records changed the report:\nwith    %s\nwithout %s", a, b)
	}
	if with.Turns.Count != 2 || row(t, with.MainCalls.AfterReset, resetResume).Calls != 1 {
		t.Errorf("turns %d, after_reset %+v; want 2 turns and the last call after the resume", with.Turns.Count, with.MainCalls.AfterReset)
	}
}

// A switch in the middle of a session (/model) gives the next main call
// to a model that has none of the cache: it is a reset of its own. A
// switch recorded at a resume, or a cause nagent does not write, is not.
func TestAModelSwitchMidSessionIsAReset(t *testing.T) {
	for _, c := range []struct {
		cause string
		want  string // "" = no reset: the call is sorted by time
	}{
		{"switch", resetModelSwitch},
		{"resume", ""},
		{"later", ""},
	} {
		s := newSession("v0.19.0", mainModel).
			add(0, "message", user("go")).
			add(1, "usage", usage("main", mainModel, 10_000, 0)).
			add(1, "message", answer()).
			add(2, "model_switch", switchRecord(c.cause)).
			add(3, "message", user("again")).
			add(4, "usage", usage("main", sideModel, 10_000, 0)).
			add(4, "message", answer())
		mc := runNagent(Options{}, s).MainCalls
		if c.want == "" {
			if total(mc.ByIdle) != 1 || row(t, mc.AfterReset, resetModelSwitch).Calls != 0 {
				t.Errorf("cause %q: after_reset %+v, by_idle %d calls; want no model_switch reset", c.cause, mc.AfterReset, total(mc.ByIdle))
			}
			continue
		}
		if row(t, mc.AfterReset, c.want).Calls != 1 || total(mc.ByIdle) != 0 {
			t.Errorf("cause %q: after_reset %+v, by_idle %d; want the call under %s", c.cause, mc.AfterReset, total(mc.ByIdle), c.want)
		}
	}
}

// A compaction nagent runs after a switch, to bring the conversation
// under the new model's window, names the call as any later reset does.
func TestACompactionAfterASwitchNamesTheCall(t *testing.T) {
	s := newSession("v0.19.0", mainModel).
		add(0, "message", user("go")).
		add(1, "usage", usage("main", mainModel, 10_000, 0)).
		add(1, "message", answer()).
		add(2, "model_switch", switchRecord("switch")).
		add(3, "compaction", map[string]any{"replaced": 4}).
		add(4, "message", user("again")).
		add(5, "usage", usage("main", sideModel, 10_000, 0)).
		add(5, "message", answer())
	mc := runNagent(Options{}, s).MainCalls
	if row(t, mc.AfterReset, resetCompaction).Calls != 1 || row(t, mc.AfterReset, resetModelSwitch).Calls != 0 {
		t.Errorf("after_reset = %+v; want the call under compaction", mc.AfterReset)
	}
}

// A switch is a rebuild for after_mcp_load: a call after a load and a
// switch shows the switch, not the load.
func TestASwitchIsNoCallAfterALoad(t *testing.T) {
	s := newSession("v0.19.0", mainModel).
		add(0, "message", user("go")).
		add(1, "usage", usage("main", mainModel, 10_000, 0)).
		add(1, "message", answer()).
		add(2, "mcp_advertise", map[string]any{}).
		add(3, "model_switch", switchRecord("switch")).
		add(4, "message", user("again")).
		add(5, "usage", usage("main", sideModel, 10_000, 0)).
		add(5, "message", answer())
	if got := runNagent(Options{}, s).MainCalls.AfterMCPLoad.Calls; got != 0 {
		t.Errorf("after_mcp_load = %d calls; want 0", got)
	}
}

// The automatic titling call runs beside the loop: the operator does not
// wait for it and the next turn can start while it is in flight. Its
// usage record ends no work a main call waited for, so it does not move
// the start of the main call's wait, nor drop a retry of that call. Its
// tokens and time are its own source's.
func TestTheTitlingCallLeavesTheMainCallAlone(t *testing.T) {
	s := newSession("v0.19.0", mainModel).
		add(0, "message", user("first")).
		add(2, "usage", usage("main", mainModel, 10_000, 0)).
		add(2, "message", answer()).
		add(3, "message", user("second")).
		add(4, "model_retry", retry("main", mainModel, "429", 1000)).
		add(5, "model_retry", retry(sourceSessionTitle, sideModel, "429", 1000)).
		add(6, "usage", with(usage(sourceSessionTitle, sideModel, 800, 0), "call_ms", 2500)).
		add(9, "usage", usage("main", mainModel, 11_000, 10_000)).
		add(9, "message", answer())
	rt := runNagent(Options{}, s)
	mc := rt.MainCalls
	if mc.Calls != 2 || mc.WaitSecTotal != 2+6 || mc.CallsWithRetry != 1 {
		t.Errorf("main calls %d, wait total %v, with retry %d; want 2, 8 (the second from its message), 1", mc.Calls, mc.WaitSecTotal, mc.CallsWithRetry)
	}
	if rt.Tokens[sourceSessionTitle].Calls != 1 || rt.Tokens["other"].Calls != 0 || rt.Retries.BySource[sourceSessionTitle] != 1 {
		t.Errorf("tokens %+v, retries by source %+v; want the titling call under session_title", rt.Tokens, rt.Retries.BySource)
	}
	if ct := rt.ModelCallTime[sourceSessionTitle]; ct.Calls != 1 || ct.CallSecTotal != 2.5 {
		t.Errorf("model_call_time[session_title] = %+v; want 1 call of 2.5 s", ct)
	}
}

// Every other call beside the main loop still moves the start: it ran on
// the loop's path, between the response and the next call.
func TestOtherSideCallsStillMoveTheStart(t *testing.T) {
	s := newSession("v0.19.0", mainModel).
		add(0, "message", user("go")).
		add(5, "usage", usage("risk", sideModel, 1_000, 0)).
		add(9, "usage", usage("main", mainModel, 10_000, 0)).
		add(9, "message", answer())
	if mc := runNagent(Options{}, s).MainCalls; mc.WaitSecTotal != 4 {
		t.Errorf("wait total %v; want 4 (from the risk call's end)", mc.WaitSecTotal)
	}
}

// The words a recomposition names include the switch from v0.19.0.
func TestAMoveToAnotherModelIsACompositionCause(t *testing.T) {
	s := newSession("v0.19.0", mainModel).
		add(1, "prompt_composition", map[string]any{"causes": []string{"model_switch"}, "prefix": "same"})
	pc := runNagent(Options{}, s).PromptComposition
	if pc.ByCause["model_switch"].Records != 1 || pc.ByCause["other"].Records != 0 {
		t.Errorf("by cause = %+v; want model_switch, not other", pc.ByCause)
	}
}

// A switch record that does not decode is an unreadable line, counted
// once, and names no reset.
func TestAnUnreadableSwitchIsCountedOnce(t *testing.T) {
	s := newSession("v0.19.0", mainModel).
		add(0, "message", user("go")).
		add(1, "usage", usage("main", mainModel, 10_000, 0)).
		add(1, "message", answer()).
		add(2, "model_switch", "switch").
		add(3, "message", user("again")).
		add(4, "usage", usage("main", sideModel, 10_000, 0)).
		add(4, "message", answer())
	rt := runNagent(Options{}, s)
	if rt.Anomalies.UnreadableLines != 1 || row(t, rt.MainCalls.AfterReset, resetModelSwitch).Calls != 0 {
		t.Errorf("unreadable %d, after_reset %+v; want 1 and no model_switch reset", rt.Anomalies.UnreadableLines, rt.MainCalls.AfterReset)
	}
}

// A switch before a call that already has a reason keeps that reason:
// the session's first call stays session_start, the first after a resume
// stays resume. A switch after a declaration change names the call.
func TestASwitchKeepsAReasonAlreadyWaiting(t *testing.T) {
	first := newSession("v0.19.0", mainModel).
		add(0, "model_switch", switchRecord("switch")).
		add(1, "message", user("go")).
		add(2, "usage", usage("main", sideModel, 10_000, 0)).
		add(2, "message", answer())
	if mc := runNagent(Options{}, first).MainCalls; row(t, mc.AfterReset, resetStart).Calls != 1 || row(t, mc.AfterReset, resetModelSwitch).Calls != 0 {
		t.Errorf("a switch before the first call: after_reset %+v; want session_start", mc.AfterReset)
	}
	for _, c := range []struct {
		kind string
		data map[string]any
		want string
	}{
		{"resumed", map[string]any{"version": "v0.19.0"}, resetResume},
		{"clear", map[string]any{}, resetClear},
		{"compaction", map[string]any{"replaced": 4}, resetCompaction},
		{"mcp_reload", map[string]any{}, resetModelSwitch},
	} {
		s := newSession("v0.19.0", mainModel).
			add(0, "message", user("go")).
			add(1, "usage", usage("main", mainModel, 10_000, 0)).
			add(1, "message", answer()).
			add(2, c.kind, c.data).
			add(3, "model_switch", switchRecord("switch")).
			add(4, "message", user("again")).
			add(5, "usage", usage("main", sideModel, 10_000, 0)).
			add(5, "message", answer())
		if mc := runNagent(Options{}, s).MainCalls; row(t, mc.AfterReset, c.want).Calls != 1 {
			t.Errorf("%s then a switch: after_reset %+v; want the call under %s", c.kind, mc.AfterReset, c.want)
		}
	}
}

func use(purpose, kind, model, dest string) transcript.Use {
	u := transcript.Use{Purpose: purpose, BackendKind: kind, Model: model}
	if dest != "" {
		u.Dest = json.RawMessage(dest)
	}
	return u
}

func switchTo(cause string, uses ...transcript.Use) map[string]any {
	return map[string]any{"cause": cause, "set": "other.toml", "uses": uses}
}

// Only a switch that moves main — to another model, backend kind or
// destination — leaves its cache behind. A switch of another use alone
// rebuilds the tools and the prompt, like a reload. The destination is
// compared only when the assignment before records one (nagent v0.18.1
// and earlier wrote none in the header); main unknown on either side
// counts as moved. A resume's switch sets what a later switch is
// compared with.
func TestOnlyASwitchThatMovesMainIsAReset(t *testing.T) {
	here := `{"kind":"vertex","project":"p1","location":"us-central1"}`
	there := `{"kind":"vertex","project":"p2","location":"us-central1"}`
	for _, c := range []struct {
		name   string
		header []transcript.Use
		resume []transcript.Use // a resume's switch before the /model, nil for none
		now    []transcript.Use
		want   string
	}{
		{"another model", []transcript.Use{use("main", "vertex", mainModel, here)},
			nil, []transcript.Use{use("main", "vertex", sideModel, here)}, resetModelSwitch},
		{"another destination", []transcript.Use{use("main", "vertex", mainModel, here)},
			nil, []transcript.Use{use("main", "vertex", mainModel, there)}, resetModelSwitch},
		{"another backend kind", []transcript.Use{use("main", "vertex", mainModel, here)},
			nil, []transcript.Use{use("main", "openai", mainModel, `{"kind":"openai","origin":"http://localhost:8080"}`)}, resetModelSwitch},
		{"another backend kind alone", []transcript.Use{use("main", "vertex", mainModel, "")},
			nil, []transcript.Use{use("main", "openai", mainModel, "")}, resetModelSwitch},
		{"another bucket alone", []transcript.Use{use("main", "vertex", mainModel, `{"kind":"vertex","project":"p1","location":"us-central1","bucket":"b1"}`)},
			nil, []transcript.Use{use("main", "vertex", mainModel, `{"kind":"vertex","project":"p1","location":"us-central1","bucket":"b2"}`)}, resetDeclared},
		{"a destination of null before", []transcript.Use{use("main", "vertex", mainModel, "null")},
			nil, []transcript.Use{use("main", "vertex", mainModel, there)}, resetDeclared},
		{"only another use", []transcript.Use{use("main", "vertex", mainModel, here), use("summary", "vertex", mainModel, here)},
			nil, []transcript.Use{use("main", "vertex", mainModel, here), use("summary", "vertex", sideModel, here)}, resetDeclared},
		{"the same destination written another way", []transcript.Use{use("main", "vertex", mainModel, here)},
			nil, []transcript.Use{use("main", "vertex", mainModel, `{ "kind": "vertex", "project": "p1", "location": "us-central1" }`)}, resetDeclared},
		{"a header without destinations", []transcript.Use{use("main", "vertex", mainModel, "")},
			nil, []transcript.Use{use("main", "vertex", mainModel, there)}, resetDeclared},
		{"no main in the header", nil,
			nil, []transcript.Use{use("main", "vertex", mainModel, here)}, resetModelSwitch},
		{"no main in the switch", []transcript.Use{use("main", "vertex", mainModel, here)},
			nil, nil, resetModelSwitch},
		{"no main on either side", nil, nil, nil, resetModelSwitch},
		{"back to the model the resume left", []transcript.Use{use("main", "vertex", sideModel, here)},
			[]transcript.Use{use("main", "vertex", mainModel, here)}, []transcript.Use{use("main", "vertex", mainModel, here)}, resetDeclared},
	} {
		b := newSession("v0.19.0", mainModel)
		b.f.Header.Uses = c.header
		b.add(0, "message", user("go"))
		if c.resume != nil {
			b.add(0.5, "model_switch", switchTo("resume", c.resume...))
		}
		b.add(1, "usage", usage("main", mainModel, 10_000, 0)).
			add(1, "message", answer()).
			add(2, "model_switch", switchTo("switch", c.now...)).
			add(3, "message", user("again")).
			add(4, "usage", usage("main", mainModel, 10_000, 0)).
			add(4, "message", answer())
		mc := runNagent(Options{}, b).MainCalls
		if row(t, mc.AfterReset, c.want).Calls != 1 || total(mc.ByIdle) != 0 {
			t.Errorf("%s: after_reset %+v, by_idle %d; want the call under %s", c.name, mc.AfterReset, total(mc.ByIdle), c.want)
		}
	}
}

// The destination is compared as JSON, not as text: the same place
// written with other spacing is the same place. The records are laid
// down as written, since json.Marshal would compact them.
func TestTheSameDestinationWrittenAnotherWayIsTheSame(t *testing.T) {
	b := newSession("v0.19.0", mainModel)
	b.f.Header.Uses = []transcript.Use{use("main", "vertex", mainModel, `{"kind":"vertex","project":"p1"}`)}
	b.add(0, "message", user("go")).
		add(1, "usage", usage("main", mainModel, 10_000, 0)).
		add(1, "message", answer())
	b.f.Records = append(b.f.Records, transcript.Record{TS: t0.Add(2 * time.Second), Kind: "model_switch",
		Data: json.RawMessage(`{"cause":"switch","uses":[{"purpose":"main","backend_kind":"vertex","model":"` + mainModel + `","dest":{ "kind": "vertex",  "project": "p1" }}]}`)})
	b.add(3, "message", user("again")).
		add(4, "usage", usage("main", mainModel, 10_000, 0)).
		add(4, "message", answer())
	if mc := runNagent(Options{}, b).MainCalls; row(t, mc.AfterReset, resetDeclared).Calls != 1 {
		t.Errorf("after_reset %+v; want the call under tools_or_prompt_changed", mc.AfterReset)
	}
}

// An unreadable switch before the period is walked, not counted.
func TestAnUnreadableSwitchBeforeThePeriodIsNotCounted(t *testing.T) {
	s := newSession("v0.19.0", mainModel).
		add(1, "model_switch", "switch").
		add(10, "message", user("go")).
		add(11, "usage", usage("main", mainModel, 10_000, 0))
	if rt := runNagent(Options{Since: t0.Add(5 * time.Second)}, s); rt.Anomalies.UnreadableLines != 0 {
		t.Errorf("unreadable lines = %d; want 0 (the record is before the period)", rt.Anomalies.UnreadableLines)
	}
}

// nagent forgets the request it compares with at every switch, so the
// call after one reads first / first with the cause model_switch in
// by_change, whatever after_reset makes of it.
func TestByChangeNamesTheCallAfterASwitch(t *testing.T) {
	s := newSession("v0.19.0", mainModel).
		add(0, "message", user("go")).
		add(1, "usage", changed("first", "first", "model_switch", 10_000, 0))
	if got := row(t, runNagent(Options{}, s).MainCalls.ByChange, changeFirstModelSwitch).Calls; got != 1 {
		t.Errorf("first_model_switch = %d calls; want 1", got)
	}
}
