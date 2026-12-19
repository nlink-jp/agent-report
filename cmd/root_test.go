package cmd

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/nlink-jp/agent-report/internal/aggregate"
)

var fixedNow = time.Date(2026, 10, 30, 12, 0, 0, 0, time.UTC)

func runCLI(args ...string) (code int, stdout, stderr string) {
	var out, errw bytes.Buffer
	code = run(args, "v0.0.0-test", fixedNow, &out, &errw)
	return code, out.String(), errw.String()
}

func TestVersionFlagAndSubcommandMatch(t *testing.T) {
	c1, o1, _ := runCLI("--version")
	c2, o2, _ := runCLI("version")
	if c1 != 0 || c2 != 0 {
		t.Fatalf("exit codes = %d, %d; want 0, 0", c1, c2)
	}
	if o1 != o2 {
		t.Fatalf("--version %q != version %q", o1, o2)
	}
	if want := "agent-report v0.0.0-test\n"; o1 != want {
		t.Fatalf("version line = %q; want %q", o1, want)
	}
}

func TestHelpExitsZero(t *testing.T) {
	code, _, stderr := runCLI("--help")
	if code != 0 {
		t.Fatalf("exit code = %d; want 0", code)
	}
	if !strings.Contains(stderr, "Nothing is sent anywhere") {
		t.Fatalf("usage does not state that nothing is sent:\n%s", stderr)
	}
}

func TestUsageErrorsExitTwo(t *testing.T) {
	cases := [][]string{
		{"--runtime", "claude"},
		{"--since", "0d"},
		{"--since", "yesterday"},
		{"--since", "2026-12-01"},
		{"--sessions-dir", "/tmp/x"},
		{"--no-such-flag"},
		{"extra"},
	}
	for _, args := range cases {
		if code, _, _ := runCLI(args...); code != 2 {
			t.Errorf("%v: exit code = %d; want 2", args, code)
		}
	}
}

func TestBuildOptions(t *testing.T) {
	opts, err := buildOptions("all", "30d", "", fixedNow)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(opts.Runtimes, ","); got != "gem-agent,lagent,nagent" {
		t.Errorf("runtimes = %s", got)
	}

	opts, err = buildOptions("lagent", "all", "/tmp/sessions", fixedNow)
	if err != nil {
		t.Fatal(err)
	}
	if len(opts.Runtimes) != 1 || opts.Runtimes[0] != "lagent" || opts.SessionsDir != "/tmp/sessions" {
		t.Errorf("opts = %+v", opts)
	}
	if !opts.Since.IsZero() {
		t.Errorf("--since all gave %v; want the zero time", opts.Since)
	}
}

func TestParseSince(t *testing.T) {
	got, err := parseSince("30d", fixedNow)
	if err != nil || !got.Equal(fixedNow.AddDate(0, 0, -30)) {
		t.Errorf("30d = %v, %v", got, err)
	}
	got, err = parseSince("2026-09-01", fixedNow)
	if err != nil || !got.Equal(time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC)) {
		t.Errorf("2026-09-01 = %v, %v", got, err)
	}
	if _, err := parseSince("-3d", fixedNow); err == nil {
		t.Error("-3d accepted")
	}
}

// marker is planted in every free-text field a transcript has. It must
// never reach the output, in either format. One kind of string does
// reach it by design — a version, a model id or a server name that has
// exactly that shape (AGENTS.md, "Closed sets, not redaction") — so the
// marker is planted in those fields in a form the patterns reject: a
// resource path, an address.
const marker = "ZQXSECRET"

// plantTranscripts writes a gem-agent transcript under a fake home whose
// every free-text field carries the marker, and returns the home.
func plantTranscripts(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	dir := filepath.Join(home, ".local", "state", "gem-agent", "sessions", "projects", "-Users-"+marker)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	lines := []string{
		// Version and model values that a loose character-set pattern
		// would have let through.
		`{"ts":"2026-10-29T10:00:00Z","kind":"session","data":{"schema":2,"version":"v0.94.0-` + marker + `","model":"projects/` + marker + `-123/locations/us-central1/endpoints/9","project":"/Users/` + marker + `","location":"global"}}`,
		`{"ts":"2026-10-29T10:00:01Z","kind":"message","data":{"role":"user","content":"` + marker + ` please","attachments":[{"ref":"` + marker + `","kind":"hook","content":"` + marker + `"}]}}`,
		`{"ts":"2026-10-29T10:00:02Z","kind":"message","data":{"role":"assistant","content":"` + marker + `","tool_calls":[` +
			`{"id":"c1","name":"shell_exec","args":{"command":"cat /Users/` + marker + `/.env","access":"read","gem_agent_purpose":"` + marker + `"}},` +
			`{"id":"c5","name":"shell_exec","args":{"command":"x","access":"` + marker + `"}},` +
			`{"id":"c2","name":"mcp__` + marker + ` server__q","args":{"q":"` + marker + `"}},` +
			`{"id":"c3","name":"mcp__whois-lookup__lookup","args":{"query":"` + marker + `.example"}},` +
			`{"id":"c4","name":"` + marker + `_tool","args":{}}]}}`,
		`{"ts":"2026-10-29T10:00:05Z","kind":"message","data":{"role":"tool","tool_name":"shell_exec","tool_call_id":"c1","content":"` + marker + `"}}`,
		`{"ts":"2026-10-29T10:00:06Z","kind":"auto_decision","data":{"approved":true,"name":"shell_exec","reason":"` + marker + `","tier":"` + marker + `","key":"` + marker + `"}}`,
		`{"ts":"2026-10-29T10:00:07Z","kind":"gate_decision","data":{"decision":"denied","detail":"` + marker + `","deny_reason":"` + marker + `","source":"` + marker + `","name":"x"}}`,
		`{"ts":"2026-10-29T10:00:08Z","kind":"round_intervention","data":{"trigger":"` + marker + `","detail":"` + marker + `","reason":"` + marker + `"}}`,
		`{"ts":"2026-10-29T10:00:09Z","kind":"notice","data":{"message":"` + marker + `"}}`,
		// A model id is shown as written when it has a model id's shape (the
		// accepted residue, AGENTS.md); these two do not.
		`{"ts":"2026-10-29T10:00:10Z","kind":"usage","data":{"source":"` + marker + `","model":"projects/` + marker + `/locations/global/endpoints/9","prompt":10}}`,
		`{"ts":"2026-10-29T10:00:10.5Z","kind":"model_retry","data":{"model":"` + marker + `@example.com","source":"` + marker + `","attempt":2,"max":5,"cause":"` + marker + `","status":"` + marker + `","error":"` + marker + ` quota for project ` + marker + `","delay_ms":500}}`,
		`{"ts":"2026-10-29T10:00:11Z","kind":"` + marker + `","data":{"x":"` + marker + `"}}`,
		marker + ` not json`,
	}
	if err := os.WriteFile(filepath.Join(dir, marker+".jsonl"), []byte(strings.Join(lines, "\n")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	ldir := filepath.Join(home, ".local", "state", "lagent", "sessions", "projects", "-Users-"+marker)
	if err := os.MkdirAll(ldir, 0o755); err != nil {
		t.Fatal(err)
	}
	llines := []string{
		`{"ts":"2026-10-29T11:00:00Z","kind":"session","data":{"schema":2,"version":"v0.19.2","model":"` + marker + `@example.com","project":"/Users/` + marker + `"}}`,
		`{"ts":"2026-10-29T11:00:01Z","kind":"message","data":{"role":"user","content":"Runtime facts for this session:\n- project: /Users/` + marker + `"}}`,
		`{"ts":"2026-10-29T11:00:02Z","kind":"message","data":{"role":"user","content":"` + marker + `"}}`,
		`{"ts":"2026-10-29T11:00:03Z","kind":"message","data":{"role":"assistant","content":"` + marker + `"}}`,
		`{"ts":"2026-10-29T11:00:04Z","kind":"tool_skipped","data":{"name":"` + marker + `","detail":"` + marker + `"}}`,
	}
	if err := os.WriteFile(filepath.Join(ldir, marker+".jsonl"), []byte(strings.Join(llines, "\n")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	// nagent: the profile name (backend), the GCP project and location
	// are free text the report never reads.
	ndir := filepath.Join(home, ".local", "state", "nagent", "sessions", "projects", "-Users-"+marker)
	if err := os.MkdirAll(ndir, 0o755); err != nil {
		t.Fatal(err)
	}
	nlines := []string{
		`{"ts":"2026-10-29T12:00:00Z","kind":"session","data":{"schema":2,"version":"v0.1.4","model":"gemini-x","project":"` + marker + `-prod","location":"` + marker + `","uses":[` +
			`{"purpose":"main","backend":"` + marker + `-local","backend_kind":"openai","model":"/Users/` + marker + `/models/q.gguf"},` +
			`{"purpose":"` + marker + `","backend":"` + marker + `","backend_kind":"` + marker + `","model":"gemini-x"}]}}`,
		`{"ts":"2026-10-29T12:00:01Z","kind":"message","data":{"role":"user","content":"` + marker + `"}}`,
		`{"ts":"2026-10-29T12:00:02Z","kind":"usage","data":{"source":"main","purpose":"main","backend":"` + marker + `-local","backend_kind":"openai","model":"` + marker + `@example.com","prompt":10,"output":1,"thoughts":0,"cached":0,"tool_prompt":0,"total":11}}`,
		`{"ts":"2026-10-29T12:00:02.1Z","kind":"message","data":{"role":"assistant","tool_calls":[{"id":"n1","name":"write_file","args_error":"arguments are not a JSON object: ` + marker + `"}]}}`,
		`{"ts":"2026-10-29T12:00:02.2Z","kind":"tool_args_invalid","data":{"name":"write_file","reason":"` + marker + `","cut":true}}`,
		`{"ts":"2026-10-29T12:00:02.3Z","kind":"message","data":{"role":"tool","tool_name":"write_file","tool_call_id":"n1","content":"` + marker + `"}}`,
		`{"ts":"2026-10-29T12:00:03Z","kind":"model_retry","data":{"model":"gemini-x","source":"main","attempt":1,"max":5,"cause":"connection","status":0,"delay_ms":1000}}`,
		`{"ts":"2026-10-29T12:00:05Z","kind":"usage","data":{"source":"main","purpose":"main","backend":"` + marker + `-local","backend_kind":"openai","model":"gemini-x","prompt":20,"output":1,"thoughts":0,"cached":0,"tool_prompt":0,"total":21}}`,
		`{"ts":"2026-10-29T12:00:06Z","kind":"message","data":{"role":"assistant","content":"` + marker + `"}}`,
		`{"ts":"2026-10-29T12:00:07Z","kind":"resumed","data":{"version":"v0.1.4"}}`,
		`{"ts":"2026-10-29T12:00:08Z","kind":"message","data":{"role":"user","content":"nagent: this session was resumed on ` + marker + `"}}`,
		`{"ts":"2026-10-29T12:00:09Z","kind":"message","data":{"role":"user","content":"note from nagent: the ` + marker + ` call abandoned"}}`,
		// v0.8.0's mcp_call: the model's server and tool, the record of one
		// that reached nothing, and the name the runtime routed one to.
		`{"ts":"2026-10-29T12:00:10Z","kind":"message","data":{"role":"assistant","tool_calls":[` +
			`{"id":"m1","name":"mcp_call","args":{"server":"` + marker + `","tool":"` + marker + `","arguments":{"q":"` + marker + `"}}},` +
			`{"id":"m2","name":"mcp_call","args":{"server":"` + marker + `","tool":"` + marker + `"}}]}}`,
		`{"ts":"2026-10-29T12:00:11Z","kind":"mcp_call_unresolved","data":{"server":"` + marker + `","tool":"` + marker + `","reason":"` + marker + `"}}`,
		`{"ts":"2026-10-29T12:00:12Z","kind":"message","data":{"role":"tool","tool_name":"mcp_call","tool_call_id":"m1","content":"error: no MCP server ` + marker + `"}}`,
		`{"ts":"2026-10-29T12:00:13Z","kind":"gate_decision","data":{"decision":"approved","source":"operator","name":"mcp__` + marker + ` server__q","detail":"` + marker + `"}}`,
		`{"ts":"2026-10-29T12:00:14Z","kind":"message","data":{"role":"tool","tool_name":"mcp_call","routed_to":"mcp__` + marker + ` server__q","tool_call_id":"m2","content":"` + marker + `"}}`,
		// A resume by a version string that is no version, then a load and
		// the call right after it: the by-version rows and after_mcp_load.
		`{"ts":"2026-10-29T12:00:15Z","kind":"resumed","data":{"version":"v0.8.0-` + marker + `"}}`,
		`{"ts":"2026-10-29T12:00:16Z","kind":"usage","data":{"source":"main","purpose":"main","backend_kind":"vertex","model":"gemini-x","prompt":30,"cached":0}}`,
		`{"ts":"2026-10-29T12:00:17Z","kind":"mcp_advertise","data":{"servers":["` + marker + `"],"tools":["mcp__` + marker + `__q"]}}`,
		`{"ts":"2026-10-29T12:00:18Z","kind":"usage","data":{"source":"main","purpose":"main","backend_kind":"vertex","model":"gemini-x","prompt":40,"cached":30}}`,
	}
	if err := os.WriteFile(filepath.Join(ndir, marker+".jsonl"), []byte(strings.Join(nlines, "\n")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	// The worker's record of an intake evaluation: no header; the intake
	// record names the task, and the usage record the profile.
	wdir := filepath.Join(ndir, "worker")
	if err := os.MkdirAll(wdir, 0o700); err != nil {
		t.Fatal(err)
	}
	wlines := []string{
		`{"ts":"2026-10-29T12:01:00Z","kind":"intake","data":{"entry_id":"` + marker + `","run_id":"` + marker + `","perspective":"` + marker + `"}}`,
		`{"ts":"2026-10-29T12:01:01Z","kind":"usage","data":{"source":"intake","purpose":"risk","backend":"` + marker + `","backend_kind":"vertex","model":"` + marker + `@example.com","prompt":100,"output":1,"thoughts":0,"cached":0}}`,
	}
	if err := os.WriteFile(filepath.Join(wdir, marker+".jsonl"), []byte(strings.Join(wlines, "\n")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return home
}

func TestNoTranscriptTextReachesTheOutput(t *testing.T) {
	setHome(t, plantTranscripts(t))
	for _, args := range [][]string{
		{"--since", "all"},
		{"--since", "all", "--json"},
		{"--since", "all", "--mcp-names"},
		{"--since", "all", "--mcp-names", "--json"},
		{"--since", "all", "--by-version"},
		{"--since", "all", "--by-version", "--json"},
	} {
		code, stdout, stderr := runCLI(args...)
		if code != 0 {
			t.Fatalf("%v: exit %d, stderr %q", args, code, stderr)
		}
		if strings.Contains(stdout, marker) || strings.Contains(stderr, marker) {
			t.Errorf("%v: transcript text leaked into the output:\n%s", args, stdout)
		}
	}
}

func TestReportCounts(t *testing.T) {
	setHome(t, plantTranscripts(t))
	code, stdout, _ := runCLI("--since", "all", "--json")
	if code != 0 {
		t.Fatalf("exit %d", code)
	}
	var rep aggregate.Report
	if err := json.Unmarshal([]byte(stdout), &rep); err != nil {
		t.Fatal(err)
	}
	if len(rep.Runtimes) != 3 || rep.Runtimes[0].Name != "gem-agent" || rep.Runtimes[1].Name != "lagent" || rep.Runtimes[2].Name != "nagent" {
		t.Fatalf("runtimes = %+v", rep.Runtimes)
	}
	g, l, n := rep.Runtimes[0], rep.Runtimes[1], rep.Runtimes[2]
	if g.Transcripts != "found" || l.Transcripts != "found" || n.Transcripts != "found" {
		t.Errorf("transcripts = %s, %s, %s; want found three times", g.Transcripts, l.Transcripts, n.Transcripts)
	}
	if n.Turns.Count != 1 || n.Sessions.Resumed != 2 || n.Tools.ArgsInvalid != 1 || len(n.Shell.ByLane) != 0 ||
		n.Retries.SessionsRecording != 1 || n.Retries.ByCause["connection"] != 1 ||
		n.Anomalies.UnknownRecordKinds != 0 || n.Anomalies.UnmatchedDecisions != 0 {
		t.Errorf("nagent = %+v (the resume and late-return notes are not turns; every nagent build records retries)", n)
	}
	if m := n.Uses["main"]; m.ByKind["openai"] != 1 || m.Models["other"] != 1 || n.Uses["other"].ByKind["other"] != 1 ||
		n.TokensByBackendKind["openai"].Calls != 2 || len(n.MainCalls.ByBackendKind) != 4 {
		t.Errorf("nagent uses %+v, tokens by kind %+v, main calls by kind %+v", n.Uses, n.TokensByBackendKind, n.MainCalls.ByBackendKind)
	}
	if n.Tokens["intake"].Calls != 1 || n.Sessions.Count != 1 || n.Anomalies.FilesWithoutHeader != 0 {
		t.Errorf("nagent tokens %+v, sessions %d, anomalies %+v; want the intake call counted and no session", n.Tokens, n.Sessions.Count, n.Anomalies)
	}
	if n.Tools.MCP.Calls != 1 || n.Tools.Builtin["mcp_call"].Calls != 1 || n.Tools.UnknownNameCalls != 0 {
		t.Errorf("nagent tools = %+v; want the routed call under mcp and the unresolved one under mcp_call", n.Tools)
	}
	if g.Uses != nil || g.TokensByBackendKind != nil || l.Uses != nil {
		t.Error("a gem-agent or lagent report carries nagent's items")
	}
	if g.Sessions.Count != 1 || g.Tools.MCP.Calls != 2 || g.Tools.UnknownNameCalls != 1 ||
		g.Shell.ByLane["read"] != 1 || g.Shell.ByLane["other"] != 1 ||
		g.Anomalies.UnknownRecordKinds != 1 || g.Anomalies.UnreadableLines != 1 {
		t.Errorf("gem-agent = %+v", g)
	}
	if l.Turns.Count != 1 || l.Models["other"] != 1 || l.Anomalies.UnknownRecordKinds != 0 {
		t.Errorf("lagent = %+v (the facts message is not a turn; tool_skipped is a known kind)", l)
	}
	if rep.Period.Since != "" || !strings.HasSuffix(rep.Period.Until, "Z") {
		t.Errorf("period = %+v; want no since and a UTC until", rep.Period)
	}
}

// by_version appears only with --by-version, then even with no rows; its
// rows follow the version writing the session, a broken one as other.
func TestByVersionOnlyOnRequest(t *testing.T) {
	setHome(t, plantTranscripts(t))
	_, without, _ := runCLI("--since", "all", "--json")
	if strings.Contains(without, `"by_version"`) {
		t.Error("by_version appeared without --by-version")
	}
	_, with, _ := runCLI("--since", "all", "--json", "--by-version")
	var rep aggregate.Report
	if err := json.Unmarshal([]byte(with), &rep); err != nil {
		t.Fatal(err)
	}
	g, l, n := rep.Runtimes[0], rep.Runtimes[1], rep.Runtimes[2]
	if l.ByVersion == nil || len(l.ByVersion) != 0 || !strings.Contains(with, `"by_version": []`) {
		t.Errorf("lagent by_version = %#v; want an empty list that prints", l.ByVersion)
	}
	// gem-agent's only usage names an unknown source: no main call, no row.
	if g.ByVersion == nil || len(g.ByVersion) != 0 {
		t.Errorf("gem-agent by_version = %#v; want an empty list", g.ByVersion)
	}
	if len(n.ByVersion) != 2 || n.ByVersion[0].Version != "v0.1.4" || n.ByVersion[1].Version != "other" {
		t.Fatalf("nagent by_version = %+v", n.ByVersion)
	}
	old, other := n.ByVersion[0], n.ByVersion[1]
	if old.Sessions != 1 || old.MainCalls != 2 || old.FirstCallPromptTokens.N != 1 || old.FirstCallPromptTokens.P50 != 10 ||
		other.Sessions != 1 || other.MainCalls != 2 || other.FirstCallPromptTokens.N != 0 ||
		other.AfterMCPLoad.Calls != 1 || other.AfterMCPLoad.Prompt != 40 || other.AfterMCPLoad.HitCalls != 1 ||
		other.CachedShare != 0.429 {
		t.Errorf("rows = %+v", n.ByVersion)
	}
	if n.MainCalls.AfterMCPLoad.Calls != 1 || n.MainCalls.FirstCallPromptTokens.N != 1 {
		t.Errorf("main calls = %+v", n.MainCalls)
	}
	_, table, _ := runCLI("--since", "all", "--by-version", "--runtime", "nagent")
	_, rowsText, ok := strings.Cut(table, "by_version")
	if !ok {
		t.Fatalf("the table has no by_version:\n%s", table)
	}
	// The rows in the table carry the JSON's values, in its order.
	_, otherText, _ := strings.Cut(rowsText, "version: other")
	for _, want := range []string{"version: v0.1.4", "main_calls: 2", "first_call_prompt_tokens\n      n: 1\n      p10: 10\n"} {
		if !strings.Contains(rowsText, want) {
			t.Errorf("the table's rows lack %q:\n%s", want, rowsText)
		}
	}
	for _, want := range []string{"sessions: 1", "main_calls: 2", "cached: 30", "cached_share: 0.429", "after_mcp_load\n      bucket: after_mcp_load\n      calls: 1\n      prompt: 40\n"} {
		if !strings.Contains(otherText, want) {
			t.Errorf("the table's other row lacks %q:\n%s", want, otherText)
		}
	}
}

func TestMissingRuntimeAndMissingSessionsDir(t *testing.T) {
	setHome(t, t.TempDir())
	code, stdout, _ := runCLI("--runtime", "lagent", "--json")
	if code != 0 || !strings.Contains(stdout, `"transcripts": "missing"`) {
		t.Errorf("default location absent: exit %d\n%s", code, stdout)
	}
	code, _, stderr := runCLI("--runtime", "lagent", "--sessions-dir", "/no/such/dir")
	if code != 1 || !strings.Contains(stderr, "--sessions-dir") || strings.Contains(stderr, "/no/such/dir") {
		t.Errorf("named directory absent: exit %d, stderr %q; want 1 without echoing the path", code, stderr)
	}
}

func TestMCPNamesOnlyOnRequest(t *testing.T) {
	setHome(t, plantTranscripts(t))
	_, without, _ := runCLI("--since", "all")
	_, with, _ := runCLI("--since", "all", "--mcp-names")
	if strings.Contains(without, "whois-lookup") {
		t.Error("an MCP server name appeared without --mcp-names")
	}
	if !strings.Contains(with, "whois-lookup: 1") {
		t.Errorf("--mcp-names did not list the server:\n%s", with)
	}
}

func TestSessionsDirOverride(t *testing.T) {
	home := plantTranscripts(t)
	setHome(t, t.TempDir()) // the default location is now empty
	dir := filepath.Join(home, ".local", "state", "gem-agent", "sessions")
	code, stdout, _ := runCLI("--runtime", "gem-agent", "--sessions-dir", dir, "--since", "all", "--json")
	if code != 0 {
		t.Fatalf("exit %d", code)
	}
	var rep aggregate.Report
	if err := json.Unmarshal([]byte(stdout), &rep); err != nil {
		t.Fatal(err)
	}
	if len(rep.Runtimes) != 1 || rep.Runtimes[0].Sessions.Count != 1 {
		t.Errorf("runtimes = %+v", rep.Runtimes)
	}
}

func TestDefaultPeriodExcludesOldSessions(t *testing.T) {
	setHome(t, plantTranscripts(t))
	// fixedNow is 2026-10-30; the planted session is 2026-10-29.
	var out bytes.Buffer
	if code := run([]string{"--json"}, "v", fixedNow.AddDate(0, 2, 0), &out, &bytes.Buffer{}); code != 0 {
		t.Fatalf("exit %d", code)
	}
	var rep aggregate.Report
	if err := json.Unmarshal(out.Bytes(), &rep); err != nil {
		t.Fatal(err)
	}
	if rep.Runtimes[0].Sessions.Count != 0 {
		t.Errorf("a session two months old was counted under the default 30 days")
	}
}

// setHome points HOME at home and clears the runtimes' state-root
// variables, so a test never reads the transcripts of the machine it runs on.
func setHome(t *testing.T, home string) {
	t.Helper()
	t.Setenv("HOME", home)
	for _, v := range stateRootEnv {
		t.Setenv(v, "")
	}
}

func TestSessionsDirFollowsTheRuntimesVariable(t *testing.T) {
	env := map[string]string{"LAGENT_STATE_DIR": "/srv/lagent/../lagent-state/"}
	getenv := func(k string) string { return env[k] }
	if got, want := sessionsDir("/h", "gem-agent", getenv), "/h/.local/state/gem-agent/sessions"; got != want {
		t.Errorf("gem-agent = %q; want %q", got, want)
	}
	if got, want := sessionsDir("/h", "lagent", getenv), "/srv/lagent-state/sessions"; got != want {
		t.Errorf("lagent = %q; want %q", got, want)
	}
	if got := sessionsDir("", "gem-agent", getenv); got != "" {
		t.Errorf("no home and no variable = %q; want \"\"", got)
	}
	if got := sessionsDir("", "lagent", getenv); got != "/srv/lagent-state/sessions" {
		t.Errorf("no home but the variable = %q", got)
	}
	for rt, v := range stateRootEnv {
		if v == "" {
			t.Errorf("%s has no state-root variable", rt)
		}
	}
}

func TestStateRootVariableMovesTheDefaultLocation(t *testing.T) {
	home := plantTranscripts(t)
	setHome(t, t.TempDir()) // nothing at the default locations
	t.Setenv("LAGENT_STATE_DIR", filepath.Join(home, ".local", "state", "lagent"))
	code, stdout, stderr := runCLI("--runtime", "lagent", "--since", "all", "--json")
	if code != 0 {
		t.Fatalf("exit %d, stderr %q", code, stderr)
	}
	if !strings.Contains(stdout, `"transcripts": "found"`) || strings.Contains(stdout, home) {
		t.Errorf("want the transcripts found under the variable's root, path not printed:\n%s", stdout)
	}
}

// nagent's own items print even when there is nothing to count, so a
// reader can tell "none" from a report that has no such item; the other
// runtimes' reports leave them out.
func TestNagentItemsPrintWhenEmpty(t *testing.T) {
	setHome(t, t.TempDir())
	code, stdout, _ := runCLI("--json")
	if code != 0 {
		t.Fatalf("exit %d", code)
	}
	var raw struct {
		Runtimes []map[string]json.RawMessage `json:"runtimes"`
	}
	if err := json.Unmarshal([]byte(stdout), &raw); err != nil {
		t.Fatal(err)
	}
	for _, r := range raw.Runtimes {
		var name string
		_ = json.Unmarshal(r["name"], &name)
		_, tok := r["tokens_by_backend_kind"]
		_, uses := r["uses"]
		var mc map[string]json.RawMessage
		_ = json.Unmarshal(r["main_calls"], &mc)
		_, byKind := mc["by_backend_kind"]
		want := name == "nagent"
		if tok != want || uses != want || byKind != want {
			t.Errorf("%s: tokens_by_backend_kind %v, uses %v, main_calls.by_backend_kind %v; want %v", name, tok, uses, byKind, want)
		}
		// The items RFP addendum B added.
		for _, item := range []string{"notice_turns", "background", "prompt_composition", "model_call_time"} {
			if _, has := r[item]; has != want {
				t.Errorf("%s: %s present %v; want %v", name, item, has, want)
			}
		}
		for _, item := range []string{"by_change", "unchanged_by_gap"} {
			if _, has := mc[item]; has != want {
				t.Errorf("%s: main_calls.%s present %v; want %v", name, item, has, want)
			}
		}
	}
}

// Without a home directory, a default location no variable moved cannot
// be found: that is an error, not a runtime reported missing.
func TestNoHomeAndNoVariableIsAnError(t *testing.T) {
	setHome(t, t.TempDir())
	opts := Options{Runtimes: []string{"gem-agent"}}
	if err := report(opts, "v", fixedNow, "", &bytes.Buffer{}); err == nil || !strings.Contains(err.Error(), "home directory") {
		t.Errorf("err = %v; want the home directory named", err)
	}
	t.Setenv("GEMAGENT_STATE_DIR", t.TempDir())
	if err := report(opts, "v", fixedNow, "", &bytes.Buffer{}); err != nil {
		t.Errorf("with the variable set: err = %v; want none", err)
	}
}

// plantAddendumB writes one nagent session that holds the records nagent
// added from v0.9.0 on, every string field of them carrying the marker in
// the shape of a path — the fields the report reads and those it does not.
func plantAddendumB(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	dir := filepath.Join(home, ".local", "state", "nagent", "sessions", "projects", "-Users-"+marker)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	p := "/Users/" + marker + "/x"
	usage := func(ts, source, rest string) string {
		return `{"ts":"2026-11-20T10:00:` + ts + `Z","kind":"usage","data":{"source":"` + source + `","backend_kind":"vertex","model":"gemini-x","prompt":1000,"output":1,"thoughts":0,` + rest + `}}`
	}
	lines := []string{
		`{"ts":"2026-11-20T10:00:00Z","kind":"session","data":{"schema":2,"version":"v0.11.0","model":"gemini-x"}}`,
		`{"ts":"2026-11-20T10:00:01Z","kind":"prompt_composition","data":{"causes":["start"],"prefix":"first","system_bytes":5000,` +
			`"parts":{"security":1000,"base":3000,"memory":400,"` + p + `":600},"decl":{"builtin":21,"builtin_bytes":9000,"mcp":2,"mcp_bytes":700}}}`,
		`{"ts":"2026-11-20T10:00:02Z","kind":"message","data":{"role":"user","content":"` + marker + `"}}`,
		usage("04", "main", `"cached":0,"prefix":"first","history":"first","history_cause":"start","call_ms":1500,"attempt_ms":1500,"first_chunk_ms":400`),
		usage("05", "risk", `"cached":0,"call_ms":700,"attempt_ms":700`),
		usage("09", "main", `"cached":900,"prefix":"same","history":"kept","since_prev_ms":45000,"call_ms":3000,"attempt_ms":2000,"first_chunk_ms":600`),
		`{"ts":"2026-11-20T10:00:09.5Z","kind":"message","data":{"role":"assistant","content":"` + marker + `"}}`,
		`{"ts":"2026-11-20T10:00:10Z","kind":"background","data":{"op":"alarm_set","by":"model","id":"` + p + `","origin_session":"` + p + `","lane":"` + p + `"}}`,
		`{"ts":"2026-11-20T10:00:11Z","kind":"background","data":{"op":"alarm_fired","by":"model","id":"` + p + `","late_ms":12}}`,
		`{"ts":"2026-11-20T10:00:12Z","kind":"background","data":{"op":"job_ended","id":"` + p + `","lane":"` + p + `","exit_status":0,"duration_ms":40}}`,
		`{"ts":"2026-11-20T10:00:13Z","kind":"background","data":{"op":"` + p + `","by":"` + p + `","id":"` + p + `"}}`,
		`{"ts":"2026-11-20T10:00:14Z","kind":"notice_turn","data":{"outcome":"started","notices":2,"chain":1}}`,
		`{"ts":"2026-11-20T10:00:14.1Z","kind":"message","data":{"role":"user","content":"note from nagent: ` + marker + `"}}`,
		usage("16", "main", `"cached":900,"prefix":"`+p+`","history":"`+p+`","history_cause":"`+p+`","since_prev_ms":"`+p+`","call_ms":"`+p+`"`),
		`{"ts":"2026-11-20T10:00:16.5Z","kind":"message","data":{"role":"assistant","content":"` + marker + `"}}`,
		`{"ts":"2026-11-20T10:00:17Z","kind":"notice_turn","data":{"outcome":"` + p + `","notices":1,"chain":2}}`,
		`{"ts":"2026-11-20T10:00:18Z","kind":"prompt_composition","data":{"causes":["` + p + `","mcp_load"],"prefix":"` + p + `","system_bytes":5000,"parts":{"base":5000},"decl":{"builtin":21,"builtin_bytes":9000,"mcp":0,"mcp_bytes":0}}}`,
		`{"ts":"2026-11-20T10:00:19Z","kind":"prompt_composition","data":{"causes":"` + p + `","prefix":"same"}}`,
	}
	if err := os.WriteFile(filepath.Join(dir, marker+".jsonl"), []byte(strings.Join(lines, "\n")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return home
}

// The items RFP addendum B added carry numbers and nagent's own words
// only: no string of a record reaches the output, read or unread.
func TestNoTextOfTheNewRecordsReachesTheOutput(t *testing.T) {
	setHome(t, plantAddendumB(t))
	for _, args := range [][]string{
		{"--since", "all"},
		{"--since", "all", "--json"},
		{"--since", "all", "--by-version", "--mcp-names"},
		{"--since", "all", "--by-version", "--mcp-names", "--json"},
	} {
		code, stdout, stderr := runCLI(args...)
		if code != 0 {
			t.Fatalf("%v: exit %d, stderr %q", args, code, stderr)
		}
		if strings.Contains(stdout, marker) || strings.Contains(stderr, marker) {
			t.Errorf("%v: transcript text leaked into the output:\n%s", args, stdout)
		}
	}
}

// plantLaterNagent writes one nagent session holding the records nagent
// added from v0.13.0 to v0.19.0 — title, title_failed, risk_cut,
// model_switch, the session_title usage source, and the fields v0.19.0
// added to the header and the usage record — with a path-shaped marker
// in every string field, read or not.
func plantLaterNagent(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	dir := filepath.Join(home, ".local", "state", "nagent", "sessions", "projects", "-Users-"+marker)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	p := "/Users/" + marker + "/x"
	dest := `{"kind":"` + p + `","project":"` + marker + `-prod","location":"` + p + `","bucket":"` + marker + `-media","origin":"https://` + marker + `.example:8080"}`
	uses := `[{"purpose":"main","backend":"` + p + `","backend_kind":"vertex","model":"gemini-x","dest":` + dest + `},` +
		`{"purpose":"` + p + `","backend":"` + p + `","backend_kind":"` + p + `","model":"` + p + `","dest":` + dest + `}]`
	usage := func(ts, source string) string {
		return `{"ts":"2026-12-19T10:00:` + ts + `Z","kind":"usage","data":{"source":"` + source + `","purpose":"main","backend":"` + p + `","backend_kind":"vertex","location":"` + p + `","model":"gemini-x","prompt":1000,"output":1,"thoughts":0,"cached":0}}`
	}
	lines := []string{
		`{"ts":"2026-12-19T10:00:00Z","kind":"session","data":{"schema":2,"version":"v0.19.0","model":"gemini-x","set":"` + p + `","origin":"` + p + `","uses":` + uses + `}}`,
		`{"ts":"2026-12-19T10:00:01Z","kind":"message","data":{"role":"user","content":"` + marker + `"}}`,
		usage("02", "main"),
		`{"ts":"2026-12-19T10:00:03Z","kind":"risk_cut","data":{"model":"` + p + `","call_ms":"` + p + `"}}`,
		`{"ts":"2026-12-19T10:00:04Z","kind":"message","data":{"role":"assistant","content":"` + marker + `"}}`,
		`{"ts":"2026-12-19T10:00:05Z","kind":"title","data":{"title":"` + p + `","source":"` + p + `"}}`,
		`{"ts":"2026-12-19T10:00:06Z","kind":"title_failed","data":{"reason":"` + p + `"}}`,
		usage("07", "session_title"),
		`{"ts":"2026-12-19T10:00:08Z","kind":"model_switch","data":{"cause":"switch","set":"` + p + `","version":"` + p + `","uses":` + strings.Replace(uses, `"model":"gemini-x"`, `"model":"gemini-y"`, 1) + `}}`,
		`{"ts":"2026-12-19T10:00:09Z","kind":"model_switch","data":{"cause":"` + p + `","set":"` + p + `","version":"` + p + `","uses":` + uses + `}}`,
		`{"ts":"2026-12-19T10:00:10Z","kind":"model_switch","data":"` + p + `"}`,
		`{"ts":"2026-12-19T10:00:11Z","kind":"message","data":{"role":"user","content":"` + marker + `"}}`,
		usage("12", "main"),
		`{"ts":"2026-12-19T10:00:13Z","kind":"message","data":{"role":"assistant","content":"` + marker + `"}}`,
	}
	if err := os.WriteFile(filepath.Join(dir, marker+".jsonl"), []byte(strings.Join(lines, "\n")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return home
}

// No string of nagent's v0.13.0–v0.19.0 records reaches the output: the
// title, the reason, the model settings file, the projects, buckets and
// origins a switch names, the location on a usage record.
func TestNoTextOfNagentsLaterRecordsReachesTheOutput(t *testing.T) {
	setHome(t, plantLaterNagent(t))
	for _, args := range [][]string{
		{"--since", "all"},
		{"--since", "all", "--json"},
		{"--since", "all", "--by-version", "--mcp-names"},
		{"--since", "all", "--by-version", "--mcp-names", "--json"},
	} {
		code, stdout, stderr := runCLI(args...)
		if code != 0 {
			t.Fatalf("%v: exit %d, stderr %q", args, code, stderr)
		}
		if strings.Contains(stdout, marker) || strings.Contains(stderr, marker) {
			t.Errorf("%v: transcript text leaked into the output:\n%s", args, stdout)
		}
	}
	_, stdout, _ := runCLI("--since", "all", "--json")
	var rep aggregate.Report
	if err := json.Unmarshal([]byte(stdout), &rep); err != nil {
		t.Fatal(err)
	}
	n := rep.Runtimes[2]
	var reset int
	for _, c := range n.MainCalls.AfterReset {
		if c.Bucket == "model_switch" {
			reset = c.Calls
		}
	}
	if n.Anomalies.UnknownRecordKinds != 0 || n.Anomalies.UnreadableLines != 1 || n.Tokens["session_title"].Calls != 1 || n.Turns.Count != 2 || reset != 1 {
		t.Errorf("nagent anomalies %+v, tokens %+v, turns %d, after_reset model_switch %d; want no unknown kind and one unreadable line (the switch that is no object), one session_title call, 2 turns, 1",
			n.Anomalies, n.Tokens, n.Turns.Count, reset)
	}
}

// The new items as the command prints them: the JSON's numbers, and the
// table carrying the same.
func TestTheNewItemsInTheReport(t *testing.T) {
	setHome(t, plantAddendumB(t))
	code, stdout, _ := runCLI("--since", "all", "--json", "--runtime", "nagent")
	if code != 0 {
		t.Fatalf("exit %d", code)
	}
	var rep aggregate.Report
	if err := json.Unmarshal([]byte(stdout), &rep); err != nil {
		t.Fatal(err)
	}
	n := rep.Runtimes[0]
	if n.Anomalies.UnknownRecordKinds != 0 || n.Anomalies.UnreadableLines != 1 {
		t.Errorf("anomalies = %+v; want no unknown kind and the one composition that is no record", n.Anomalies)
	}
	if n.Turns.Count != 1 || n.Turns.RoundsPerTurn.Max != 1 {
		t.Errorf("turns = %+v; want one turn of one round", n.Turns)
	}
	nt := n.NoticeTurns
	if nt.ByOutcome["started"] != 1 || nt.ByOutcome["other"] != 1 || nt.Notices != 2 || nt.MaxChain != 1 || nt.RoundsPerTurn.N != 1 || nt.RoundsPerTurn.Max != 1 {
		t.Errorf("notice_turns = %+v", nt)
	}
	bg := n.Background
	if bg.Records != 4 || bg.ByOp["alarm_set"].By["model"] != 1 || bg.ByOp["job_ended"].By["none"] != 1 || bg.ByOp["other"].By["other"] != 1 {
		t.Errorf("background = %+v", bg)
	}
	change := map[string]int{}
	for _, c := range n.MainCalls.ByChange {
		change[c.Bucket] = c.Calls
	}
	gap := map[string]int{}
	for _, c := range n.MainCalls.UnchangedByGap {
		gap[c.Bucket] = c.Calls
	}
	if n.MainCalls.Calls != 3 || change["first_start"] != 1 || change["unchanged"] != 1 || change["other"] != 1 || gap["30s_to_60s"] != 1 {
		t.Errorf("main calls %d, by_change %v, unchanged_by_gap %v", n.MainCalls.Calls, change, gap)
	}
	pc := n.PromptComposition
	if pc.Records != 2 || pc.ByPrefix["first"] != 1 || pc.ByPrefix["other"] != 1 || pc.ByCause["mcp_load"].Records != 1 || pc.ByCause["other"].Records != 1 ||
		pc.First.N != 1 || pc.First.SystemBytes.P50 != 5000 || pc.First.Parts.Base.P50 != 3000 || pc.First.Parts.Unlisted.P50 != 600 || pc.First.DeclMCPBytes.P50 != 700 {
		t.Errorf("prompt_composition = %+v", pc)
	}
	m := n.ModelCallTime["main"]
	if m.Calls != 3 || m.Timed != 2 || m.CallSecTotal != 4.5 || m.AttemptSecTotal != 3.5 || m.FirstChunkSec.N != 2 || n.ModelCallTime["risk"].CallSecTotal != 0.7 {
		t.Errorf("model_call_time = %+v", n.ModelCallTime)
	}
	for _, key := range []string{"main_call_changes", "model_call_time"} {
		if n.NotRecorded[key] == "" {
			t.Errorf("not_recorded lacks %q", key)
		}
	}

	// The table carries the same values under the same names.
	_, table, _ := runCLI("--since", "all", "--runtime", "nagent")
	section := func(name, until string) string {
		_, rest, ok := strings.Cut(table, "\n"+name+"\n")
		if !ok {
			t.Fatalf("the table has no %q:\n%s", strings.TrimSpace(name), table)
		}
		body, _, _ := strings.Cut(rest, "\n"+until+"\n")
		return body
	}
	for _, c := range []struct {
		name, until string
		want        []string
	}{
		{"  notice_turns", "  background", []string{
			"by_outcome\n      other: 1\n      started: 1\n", "notices: 2\n", "max_chain: 1\n", "rounds_per_turn\n      n: 1\n      p50: 1\n"}},
		{"  background", "  context", []string{
			"records: 4\n", "alarm_set\n        records: 1\n        by\n          model: 1\n", "job_ended\n        records: 1\n        by\n          none: 1\n"}},
		{"    by_change", "    unchanged_by_gap", []string{
			"bucket: unchanged\n      calls: 1\n      prompt: 1000\n      cached: 900\n      hit_calls: 1\n",
			"bucket: first_start\n      calls: 1\n", "bucket: other\n      calls: 1\n", "bucket: unrecorded\n      calls: 0\n"}},
		{"    unchanged_by_gap", "  prompt_composition", []string{
			"bucket: 30s_to_60s\n      calls: 1\n", "bucket: under_30s\n      calls: 0\n", "bucket: unrecorded\n      calls: 0\n"}},
		{"  prompt_composition", "  model_call_time", []string{
			"records: 2\n", "by_prefix\n      first: 1\n      other: 1\n", "mcp_load\n        records: 1\n        prefix_same: 0\n",
			"first\n      n: 1\n      system_bytes\n        n: 1\n        p10: 5000\n",
			"base\n          n: 1\n          p10: 3000\n", "unlisted\n          n: 1\n          p10: 600\n",
			"decl_mcp_bytes\n        n: 1\n        p10: 700\n"}},
		{"  model_call_time", "  retries", []string{
			"main\n      calls: 3\n      timed: 2\n      call_sec\n        n: 2\n        p50: 1.5\n        p90: 3\n        max: 3\n      call_sec_total: 4.5\n      attempt_sec_total: 3.5\n      first_chunk_sec\n        n: 2\n",
			"risk\n      calls: 1\n      timed: 1\n"}},
	} {
		body := section(c.name, c.until)
		for _, want := range c.want {
			if !strings.Contains(body, want) {
				t.Errorf("the table's %s lacks %q:\n%s", strings.TrimSpace(c.name), want, body)
			}
		}
	}
}
