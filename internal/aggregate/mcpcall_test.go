package aggregate

import (
	"testing"
	"time"
)

// Tests for calls through nagent's mcp_call (nagent v0.8.0, its design
// §18): the runtime routes the call to an MCP tool before deciding on it,
// names that tool in its records, and carries it on the result as
// routed_to.

func routed(tool, content string) map[string]any {
	return map[string]any{"role": "tool", "tool_name": MCPCallName, "routed_to": tool, "content": content}
}

func viaMCPCall(server, tool string) map[string]any {
	return call(MCPCallName, map[string]any{"server": server, "tool": tool, "arguments": map[string]any{"q": "x"}})
}

func runNagent(opts Options, b *builder) Runtime {
	a := New("nagent", opts)
	a.Add(b.f)
	return a.Result()
}

// A routed call counts as a call of the tool it reached, with its
// decision matched, its run time and the operator's wait measured.
func TestACallThroughMCPCallCountsAsItsTool(t *testing.T) {
	rt := runNagent(Options{MCPNames: true}, newSession("v0.8.0", mainModel).
		add(0, "message", user("go")).
		add(1, "message", calls(viaMCPCall("whois-lookup", "lookup"))).
		add(4, "gate_decision", map[string]any{"name": "mcp__whois-lookup__lookup", "decision": "approved", "source": "operator", "must_prompt": true}).
		add(6, "message", routed("mcp__whois-lookup__lookup", "x")).
		add(7, "message", answer()))
	m := rt.Tools.MCP
	if m.Calls != 1 || m.Servers != 1 || m.Tools != 1 || m.ByServer["whois-lookup"] != 1 {
		t.Errorf("mcp = %+v; want one call of whois-lookup", m)
	}
	if m.ElapsedSec.N != 1 || m.ElapsedSec.Max != 5 || m.RunSec.N != 1 || m.RunSec.Max != 2 {
		t.Errorf("mcp times = %+v %+v; want elapsed 5 s, run 2 s", m.ElapsedSec, m.RunSec)
	}
	if _, ok := rt.Tools.Builtin[MCPCallName]; ok || rt.Tools.UnknownNameCalls != 0 {
		t.Errorf("builtin = %+v, unknown = %d; want the call under mcp only", rt.Tools.Builtin, rt.Tools.UnknownNameCalls)
	}
	if rt.Anomalies.UnmatchedDecisions != 0 || rt.Approvals.Gate.OperatorWaitSec.Max != 3 {
		t.Errorf("unmatched = %d, operator wait = %+v; want 0 and 3 s", rt.Anomalies.UnmatchedDecisions, rt.Approvals.Gate.OperatorWaitSec)
	}
}

// A call through mcp_call that reached no tool counts as one of mcp_call:
// named no tool (mcp_call_unresolved), had unreadable arguments, or
// never got a result. Neither refusal runs anything or widens its
// response; a record naming a built-in does not speak for it.
func TestACallThroughMCPCallThatReachedNoTool(t *testing.T) {
	rt := runNagent(Options{}, newSession("v0.8.0", mainModel).
		add(0, "message", user("go")).
		add(1, "message", calls(viaMCPCall("nosuch", "x"), call("read_file", map[string]any{"path": "a"}))).
		add(2, "mcp_call_unresolved", map[string]any{"server": "nosuch", "tool": "x", "reason": "no_server"}).
		add(3, "message", map[string]any{"role": "tool", "tool_name": MCPCallName, "content": "error"}).
		add(4, "message", result("read_file", "a")).
		add(5, "message", calls(map[string]any{"name": MCPCallName, "args_error": "unexpected end"})).
		add(6, "tool_args_invalid", map[string]any{"name": MCPCallName}).
		add(7, "message", map[string]any{"role": "tool", "tool_name": MCPCallName, "content": "error"}).
		add(8, "message", calls(viaMCPCall("whois-lookup", "lookup"))).
		add(9, "gate_decision", map[string]any{"name": "read_file", "decision": "approved", "source": "operator"}).
		add(10, "message", calls(viaMCPCall("whois-lookup", "lookup")))) // the process ended before either answered
	if got := rt.Tools.Builtin[MCPCallName].Calls; got != 4 {
		t.Errorf("mcp_call calls = %d; want 4", got)
	}
	if rt.Tools.MCP.Calls != 0 {
		t.Errorf("mcp calls = %d; want 0", rt.Tools.MCP.Calls)
	}
	if st := rt.Tools.Builtin[MCPCallName]; st.RunSec.N != 0 || st.ElapsedSec.N != 2 {
		t.Errorf("mcp_call times = %+v; want 2 elapsed and no run", st)
	}
	if g := rt.Tools.MultiCallByKind; g[groupReadOnly].Responses != 1 || len(g) != 1 {
		t.Errorf("multi_call_by_kind = %+v; want one read_only response", g)
	}
	if rt.Anomalies.UnmatchedDecisions != 1 || rt.Anomalies.UnknownRecordKinds != 0 || rt.Tools.ArgsInvalid != 1 {
		t.Errorf("anomalies = %+v, args_invalid = %d; want 1 unmatched decision, no unknown kind, 1 invalid", rt.Anomalies, rt.Tools.ArgsInvalid)
	}
}

// mcp_call_unresolved speaks only for mcp_call.
func TestAnUnresolvedRecordSpeaksOnlyForMCPCall(t *testing.T) {
	rt := runNagent(Options{}, newSession("v0.8.0", mainModel).
		add(0, "message", user("go")).
		add(1, "message", calls(call("read_file", map[string]any{"path": "a"}))).
		add(2, "mcp_call_unresolved", map[string]any{"reason": "no_tool"}).
		add(5, "message", result("read_file", "a")))
	if rt.Anomalies.UnmatchedDecisions != 1 || rt.Tools.Builtin["read_file"].RunSec.Max != 4 {
		t.Errorf("unmatched = %d, read_file = %+v; want 1 and a run of 4 s", rt.Anomalies.UnmatchedDecisions, rt.Tools.Builtin["read_file"])
	}
}

// A routed call is an MCP call wherever it sits: it widens a response
// of read-only calls.
func TestARoutedCallWidensItsResponse(t *testing.T) {
	rt := runNagent(Options{}, newSession("v0.8.0", mainModel).
		add(0, "message", user("go")).
		add(1, "message", calls(call("read_file", map[string]any{"path": "a"}), viaMCPCall("whois-lookup", "lookup"))).
		add(2, "message", result("read_file", "a")).
		add(3, "message", routed("mcp__whois-lookup__lookup", "x")))
	if g := rt.Tools.MultiCallByKind; g[groupMCPOrWeb].Responses != 1 || len(g) != 1 {
		t.Errorf("multi_call_by_kind = %+v; want one with_mcp_or_web response", g)
	}
}

// routed_to counts only as an MCP tool's name, and only on mcp_call's
// result: another name, or another tool's result, changes nothing.
func TestRoutedToIsReadOnlyAsAnMCPName(t *testing.T) {
	rt := runNagent(Options{}, newSession("v0.8.0", mainModel).
		add(0, "message", user("go")).
		add(1, "message", calls(viaMCPCall("s", "t"), call("read_file", map[string]any{"path": "a"}))).
		add(2, "message", routed("read_file", "x")).
		add(3, "message", map[string]any{"role": "tool", "tool_name": "read_file", "routed_to": "mcp__s__t", "content": "a"}))
	if rt.Tools.MCP.Calls != 0 || rt.Tools.Builtin[MCPCallName].Calls != 1 || rt.Tools.Builtin["read_file"].Calls != 1 {
		t.Errorf("mcp = %d, builtin = %+v; want mcp_call and read_file once each", rt.Tools.MCP.Calls, rt.Tools.Builtin)
	}
	if rt.Tools.MCP.ElapsedSec.N != 0 || rt.Tools.Builtin["read_file"].ElapsedSec.N != 1 || rt.Tools.Builtin[MCPCallName].ElapsedSec.N != 1 {
		t.Errorf("times went elsewhere: mcp %+v, builtin %+v", rt.Tools.MCP.ElapsedSec, rt.Tools.Builtin)
	}
}

// A record naming an MCP tool speaks for mcp_call only, not for a
// built-in awaiting its result.
func TestAnMCPNameSpeaksOnlyForMCPCall(t *testing.T) {
	rt := runNagent(Options{}, newSession("v0.8.0", mainModel).
		add(0, "message", user("go")).
		add(1, "message", calls(call("read_file", map[string]any{"path": "a"}))).
		add(2, "gate_decision", map[string]any{"name": "mcp__s__t", "decision": "denied", "source": "operator"}).
		add(5, "message", result("read_file", "a")))
	if rt.Anomalies.UnmatchedDecisions != 1 || rt.Tools.Builtin["read_file"].RunSec.N != 1 {
		t.Errorf("unmatched = %d, read_file = %+v; want 1 and a run", rt.Anomalies.UnmatchedDecisions, rt.Tools.Builtin["read_file"])
	}
}

// nagent's built-ins are known by name, and each has the kind its
// Mutating flag gives it; save_runbook waits on the operator.
func TestNagentBuiltinsAreKnown(t *testing.T) {
	for name, want := range map[string]string{
		"runbook_options": groupReadOnly, "propose_runbook": groupReadOnly, "report_result": groupReadOnly,
		"submit_task": groupReadOnly, "save_runbook": groupOther, MCPCallName: groupMCPOrWeb,
	} {
		if !BuiltinTools[name] {
			t.Errorf("%s is not a known built-in", name)
		}
		if got := callKind(toolCall{Name: name}, true); got != want {
			t.Errorf("callKind(%s) = %s; want %s", name, got, want)
		}
	}
	if !knownKinds["mcp_call_unresolved"] {
		t.Error("mcp_call_unresolved is not a known record kind")
	}
}

// A call through mcp_call made before the period is not counted, even
// when its result lands inside it.
func TestACallThroughMCPCallBeforeThePeriodIsNotCounted(t *testing.T) {
	rt := runNagent(Options{Since: t0.Add(5 * time.Second)}, newSession("v0.8.0", mainModel).
		add(0, "message", user("go")).
		add(1, "message", calls(viaMCPCall("whois-lookup", "lookup"))).
		add(6, "message", routed("mcp__whois-lookup__lookup", "x")).
		add(7, "message", calls(viaMCPCall("whois-lookup", "lookup"))).
		add(8, "message", routed("mcp__whois-lookup__lookup", "x")))
	if rt.Tools.MCP.Calls != 1 || rt.Tools.Builtin[MCPCallName].Calls != 0 {
		t.Errorf("mcp = %d, mcp_call = %d; want only the call in the period", rt.Tools.MCP.Calls, rt.Tools.Builtin[MCPCallName].Calls)
	}
}

// nagent's one-shot and worker gate is answered by no one, and says so.
func TestAnUnattendedGateIsItsOwnSource(t *testing.T) {
	rt := runNagent(Options{}, newSession("v0.8.0", mainModel).
		add(0, "message", user("go")).
		add(1, "message", calls(viaMCPCall("whois-lookup", "lookup"))).
		add(2, "gate_decision", map[string]any{"name": "mcp__whois-lookup__lookup", "decision": "denied", "source": "unattended"}).
		add(3, "message", routed("mcp__whois-lookup__lookup", "denied")))
	g := rt.Approvals.Gate
	if g.BySource["unattended"] != 1 || g.BySource[Other] != 0 || g.OperatorWaitSec.N != 0 {
		t.Errorf("gate = %+v; want one unattended denial and no operator wait", g)
	}
}
