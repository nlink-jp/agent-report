// Package aggregate turns transcripts into the report's numbers.
//
// Strings read from a transcript reach the report only as map keys that
// belong to a closed set: an enumerated value the runtimes write, a name
// on the known built-in tool list, or a version, model or MCP server name
// that matches a narrow pattern. Everything else is counted under
// "other". Free text (conversation, commands, paths, reasons) is read
// only to recognise a fixed marker and is never copied out.
package aggregate

import (
	"encoding/json"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/nlink-jp/agent-report/internal/transcript"
)

// Other is the key for a value outside a closed set.
const Other = "other"

// Unrecorded is the key for a value the record does not carry.
const Unrecorded = "unrecorded"

// BuiltinTools are the tool names gem-agent, lagent and nagent have
// declared to the model, current and withdrawn, as one list for all three. A call
// to any other non-MCP name (a model can invent one) counts as unknown.
var BuiltinTools = setOf(
	"agent_info", "agentic_file_search", "ask_user", "datetime",
	"delete_memory", "edit_file", "file_info", "find_tools", "list_files",
	"list_tree", "load_skill", "mcp_call", "mcp_load", "propose_runbook",
	"read_document", "read_file", "render_diagram", "report_result",
	"request_directory", "runbook_options", "save_memory", "save_runbook",
	"search_files", "shell_exec", "show_image", "submit_task",
	"summarize_file", "view_image", "web_fetch", "web_search", "write_file",
)

// MCPCallName is nagent's built-in that calls an MCP tool by server and
// tool (nagent v0.8.0, its design §18). The runtime routes the call to
// the registered MCP tool before anything decides on it or runs it: the
// records name that tool, and the result carries it as routed_to. A
// call through it is counted as a call of the tool it reached; one that
// reached none (no such server or tool, unreadable arguments, or a
// process that ended first) as a call of mcp_call itself.
const MCPCallName = "mcp_call"

// readOnlyTools are the built-ins both runtimes declare as changing
// nothing (their Mutating flag is false); the runtimes' flag decides, not
// this tool. ask_user and nagent's save_runbook are left out: they wait
// on the operator, so they could not run alongside anything. MCP tools and web_fetch / web_search are
// flagged mutating in the runtimes and form their own kind of call.
var readOnlyTools = setOf(
	"agent_info", "agentic_file_search", "datetime", "file_info",
	"find_tools", "list_files", "list_tree", "load_skill", "mcp_load",
	"propose_runbook", "read_document", "read_file", "render_diagram",
	"report_result", "runbook_options", "search_files", "show_image",
	"submit_task", "summarize_file", "view_image",
)

// The kinds of a response with several calls (CallGroup).
const (
	groupReadOnly = "read_only"
	groupMCPOrWeb = "with_mcp_or_web"
	groupOther    = Other
)

// knownKinds are the record kinds the runtimes write. A kind outside it
// is counted as an anomaly: it is the first sign of a format this tool
// has not been taught.
var knownKinds = setOf(
	"message", "usage", "compaction", "clear", "resumed",
	"auto_decision", "gate_decision", "hook_denied", "round_intervention",
	"mode_start", "mode_change", "ceiling_auto", "ceiling_refused",
	"ceiling_lifted", "notice", "web_search", "web_fetch", "summary_usage",
	"agentic_search_usage", "librarian", "mcp_advertise", "mcp_reload",
	"mcp_fault", "skills_reload", "persistent_changes", "added_directories",
	"tool_late_return", "tool_excluded", "tool_not_advertised",
	"tool_skipped", "assistant_empty", "riskbook_update",
	"connection_lost", "window_full", "library_log", "model_retry",
	"tool_args_invalid", "mcp_call_unresolved",
	"prompt_composition", "background", "notice_turn",
	// nagent v0.13.0: a risk judgment cut off before it answered.
	"risk_cut",
	// nagent v0.14.0: a session's title, and an automatic titling that
	// gave none. The title is free text and is never decoded.
	"title", "title_failed",
	// nagent v0.19.0: the conversation moved to another model.
	"model_switch",
)

var (
	tokenSources = setOf("main", "risk", "progress_review", "compact",
		"summarize_file", "web_search", "web_fetch", "agentic_file_search",
		"riskbook_learn", "librarian", "intake",
		sourceSessionTitle)
	tiers = setOf("safe", "review", "block")
	// nagent's kinds of backend and its uses (nagent internal/backend).
	backendKinds = setOf("vertex", "openai")
	purposes     = setOf("main", "risk", "summary", "librarian")
	gateSources  = setOf("operator", "allowlist", "unattended") // unattended: nagent's one-shot and worker gate
	triggers     = setOf("round-limit", "loop")
	shellLanes   = setOf("read", "write", "operator")

	// A release tag, or `git describe` output for a build between tags:
	// digits and a commit hash only, so nothing else rides along.
	versionRe = regexp.MustCompile(`^v?\d+\.\d+\.\d+(-\d+-g[0-9a-f]{7,40})?(-dirty)?$`)
	// A build from an untagged commit reports only its hash.
	untaggedRe = regexp.MustCompile(`^[0-9a-f]{7,40}(-dirty)?$`)
	// The release numbers of a version that versionRe accepts.
	releaseRe = regexp.MustCompile(`^v?(\d+)\.(\d+)\.(\d+)(-\d+-g[0-9a-f]{7,40})?(-dirty)?$`)
	// A model id, optionally under one publisher prefix ("google/gemma-…").
	// No "@" (an address), and at most one "/" (a resource path such as
	// projects/<id>/locations/… or a file path has more).
	modelRe  = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:+-]{0,79}(/[A-Za-z0-9][A-Za-z0-9._:+-]{0,79})?$`)
	serverRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`)
)

// sourceSessionTitle is the usage source of nagent's automatic titling
// call (from v0.14.0, its design §26.5). The call runs beside the main
// loop, not on its path: the operator does not wait for it, and the next
// turn may start while it is in flight.
const sourceSessionTitle = "session_title"

// shellTimeoutMarker opens the line both runtimes append as the last line
// of a shell result that ran out of time.
const shellTimeoutMarker = "[command timed out after"

// runtimeNotePrefixes open user-role messages the runtime itself injects;
// they do not start an operator turn.
var runtimeNotePrefixes = []string{
	"I ran this shell command myself:",                               // `!` escape, both runtimes
	"gem-agent: this session was resumed on",                         // gem-agent resume note
	"nagent: this session was resumed on",                            // nagent resume note
	"Runtime facts for this session:",                                // lagent start, resume, /clear
	"note from gem-agent:", "note from lagent:", "note from nagent:", // late-return notes
}

// NotRecorded explains, inside the report itself, what the transcripts do
// not hold, so a reader does not take an absent item for zero.
func NotRecorded(runtime string) map[string]string {
	m := map[string]string{
		"launch_mode": "how each run was started (-p, --auto, --allow) is not written to the transcripts",
		"clear_count": "a /clear usually starts a new transcript without marking the old one, so it cannot be counted",
	}
	switch runtime {
	case "lagent":
		m["args_invalid_in_older_sessions"] = "lagent before v0.34.2 ran a call whose arguments did not parse on empty arguments and wrote no record of it"
		m["calls_without_usage"] = callsWithoutUsage("lagent")
		m["retries"] = "lagent does not write a record when a model call is retried"
		m["cache_misses"] = "lagent writes a cached count of 0 both when nothing was cached and when the server reported no count, so a miss in main_calls may be a call whose cache use is unknown"
	case "nagent":
		m["calls_without_usage"] = callsWithoutUsage("nagent")
		m["cache_misses"] = "with an OpenAI-compatible backend (backend kind openai) nagent writes a cached count of 0 both when nothing was cached and when the server reported no count, so a miss there may be a call whose cache use is unknown; main_calls.by_backend_kind keeps those calls apart"
		m["main_call_changes"] = "nagent before v0.9.0 wrote nothing on a usage record about what changed in the request since the main call before (prefix, history, since_prev_ms); those calls are under unrecorded in main_calls.by_change"
		m["cut_risk_calls"] = "from v0.13.0 nagent runs the two judgments of a risk review at once and cuts the second off when the first does not approve; the cut call writes no usage record (its amount is not known), so it is missing from tokens"
		m["model_call_time"] = "nagent before v0.9.0 wrote no call time on a usage record, and an agentic_file_search record is the sum of its child calls and carries none; model_call_time's timed beside its calls says how many carry one"
	default:
		m["calls_without_usage"] = callsWithoutUsage("gem-agent")
		m["args_invalid"] = "gem-agent receives the model's arguments already parsed and writes no record of refusing a call for them, so args_invalid stays 0"
		m["retries_in_older_sessions"] = "gem-agent before v0.102.0 wrote no record of a retry; retries.sessions_recording counts the sessions that could hold one"
	}
	return m
}

// callsWithoutUsage: every runtime skips the usage record of a model call
// whose response carried no token counts.
func callsWithoutUsage(runtime string) string {
	return runtime + " writes no usage record for a model call whose response carried no token counts (in practice an OpenAI-compatible server that ignores include_usage; Vertex reports them), so such calls are missing from tokens and main_calls"
}

// Options steer what is counted.
type Options struct {
	Since     time.Time // zero = all time
	MCPNames  bool
	ByVersion bool // build Runtime.ByVersion
}

// Aggregator accumulates one runtime.
type Aggregator struct {
	name string
	opts Options

	rt     Runtime
	rounds []float64
	// noticeRounds: the rounds of each turn that notices started.
	noticeRounds []float64
	firstComp    firstComposition
	// callTime: nagent's call times per source; nil for the others.
	callTime   map[string]*callTimeSum
	maxPrompt  []float64
	elapsed    map[string][]float64
	mcpElapsed []float64
	run        map[string][]float64
	mcpRun     []float64
	wait       []float64
	groups     map[string]*groupSum
	mcpServers map[string]bool
	mcpTools   map[string]bool
	promptMain int
	cachedMain int
	calls      callSums
}

// New starts an aggregator for the named runtime.
func New(name string, opts Options) *Aggregator {
	return &Aggregator{
		name: name,
		opts: opts,
		rt: Runtime{
			Name:                name,
			Transcripts:         "found",
			Versions:            map[string]int{},
			Models:              map[string]int{},
			Tokens:              map[string]TokenBucket{},
			TokensByModel:       map[string]TokenBucket{},
			TokensByBackendKind: byNagent(name, map[string]TokenBucket{}),
			Uses:                byNagent(name, map[string]Use{}),
			NoticeTurns:         byNagent(name, &NoticeTurns{ByOutcome: map[string]int{}}),
			Background:          byNagent(name, &Background{ByOp: map[string]BackgroundOp{}}),
			PromptComposition: byNagent(name, &PromptComposition{
				ByPrefix: map[string]int{}, ByCause: map[string]CompositionCause{},
			}),
			Retries:       Retries{ByCause: map[string]int{}, BySource: map[string]int{}, ByModel: map[string]int{}},
			Tools:         Tools{Builtin: map[string]ToolStat{}},
			Shell:         Shell{ByLane: map[string]int{}},
			Approvals:     Approvals{Auto: AutoApprovals{ByTier: map[string]int{}}, Gate: GateApprovals{BySource: map[string]int{}}},
			Interventions: map[string]int{},
			NotRecorded:   NotRecorded(name),
		},
		elapsed:    map[string][]float64{},
		run:        map[string][]float64{},
		groups:     map[string]*groupSum{},
		mcpServers: map[string]bool{},
		mcpTools:   map[string]bool{},
		calls:      newCallSums(),
		callTime:   byNagent(name, map[string]*callTimeSum{}),
	}
}

// Missing marks the runtime's transcript directory as absent.
func (a *Aggregator) Missing() { a.rt.Transcripts = "missing" }

// Unreadable counts a transcript file that could not be opened or read.
func (a *Aggregator) Unreadable() { a.rt.Anomalies.UnreadableFiles++ }

// UnreadableDirs counts directories under the root that could not be read.
func (a *Aggregator) UnreadableDirs(n int) { a.rt.Anomalies.UnreadableDirectories += n }

func (a *Aggregator) inPeriod(t time.Time) bool {
	return a.opts.Since.IsZero() || !t.Before(a.opts.Since)
}

// usageRecord is the part of a usage record the report reads.
type usageRecord struct {
	Source      *string `json:"source"`
	BackendKind string  `json:"backend_kind"`
	Model       string  `json:"model"`
	Prompt      int     `json:"prompt"`
	Output      int     `json:"output"`
	Thoughts    int     `json:"thoughts"`
	Cached      int     `json:"cached"`
	// The fields nagent added from v0.9.0 on are taken untyped and read
	// afterwards (word, millis): a record that counted before they existed
	// must not become an unreadable line because one of them is odd.
	Prefix       json.RawMessage `json:"prefix"`
	History      json.RawMessage `json:"history"`
	HistoryCause json.RawMessage `json:"history_cause"`
	SincePrevMS  json.RawMessage `json:"since_prev_ms"`
	CallMS       json.RawMessage `json:"call_ms"`
	AttemptMS    json.RawMessage `json:"attempt_ms"`
	FirstChunkMS json.RawMessage `json:"first_chunk_ms"`
}

// millis reads a raw JSON number of milliseconds as seconds. ok is false
// for a missing field, for anything that is no number, and for a value
// nagent does not write: it writes a measured time as a whole number of
// milliseconds, one or more, in an int64, and leaves out a time it did
// not measure. The upper bound also keeps any sum of these inside a
// float's range, so one odd file cannot make the report unprintable.
func millis(raw json.RawMessage) (sec float64, ok bool) {
	var ms float64
	if len(raw) == 0 || json.Unmarshal(raw, &ms) != nil || ms < 1 || ms > math.MaxInt64 {
		return 0, false
	}
	return ms / 1000, true
}

// addTokens counts one usage record's tokens by source, by model and
// (nagent) by kind of backend, and returns it; ok is false when the
// record does not decode.
func (a *Aggregator) addTokens(r transcript.Record) (u usageRecord, ok bool) {
	if json.Unmarshal(r.Data, &u) != nil {
		return u, false
	}
	rt := &a.rt
	src := Unrecorded
	if u.Source != nil {
		src = closedSet(*u.Source, tokenSources)
	}
	add := func(m map[string]TokenBucket, key string) {
		b := m[key]
		b.Calls++
		b.Prompt += u.Prompt
		b.Output += u.Output
		b.Thoughts += u.Thoughts
		b.Cached += u.Cached
		m[key] = b
	}
	add(rt.Tokens, src)
	add(rt.TokensByModel, closed(u.Model, modelRe))
	if rt.TokensByBackendKind != nil {
		add(rt.TokensByBackendKind, closedSet(u.BackendKind, backendKinds))
	}
	if a.callTime != nil {
		a.addCallTime(src, u)
	}
	return u, true
}

// isMain reports whether a usage record's call was the main loop's.
// Records written before the source field existed came from the main loop
// only; a source that is present but empty names no use and is not main.
// Both the token context and the per-call tables decide with this.
func isMain(source *string) bool {
	return source == nil || *source == "main"
}

// isIntake reports whether a file with no header is the record nagent's
// worker writes when it evaluates a task at intake (from v0.6.0, its
// design §15.7): only intake and usage records, at least one intake. It
// is no session and has no header by design.
func isIntake(runtime string, f transcript.File) bool {
	if runtime != "nagent" {
		return false
	}
	intake := false
	for _, r := range f.Records {
		switch r.Kind {
		case "intake":
			intake = true
		case "usage":
		default:
			return false
		}
	}
	return intake
}

// Add counts one transcript.
func (a *Aggregator) Add(f transcript.File) {
	an := &a.rt.Anomalies
	an.UnreadableLines += f.BadLines
	if !f.HasHeader && isIntake(a.name, f) {
		// Its evaluator calls count toward the tokens; it is not a
		// session. The intake record names the task, never read here.
		for _, r := range f.Records {
			if r.Kind == "usage" && a.inPeriod(r.TS) {
				if _, ok := a.addTokens(r); !ok {
					an.UnreadableLines++
				}
			}
		}
		return
	}
	if !f.HasHeader {
		an.FilesWithoutHeader++
		return
	}
	if f.Header.Schema != transcript.SupportedSchema {
		an.UnsupportedSchema++
		return
	}

	active := a.inPeriod(f.HeaderTS)
	for _, r := range f.Records {
		if a.inPeriod(r.TS) {
			active = true
			break
		}
	}
	if !active {
		return
	}
	a.rt.Sessions.Count++
	a.rt.Versions[version(f.Header.Version)]++
	a.rt.Models[closed(f.Header.Model, modelRe)]++
	if a.rt.Uses != nil {
		a.countUses(f.Header.Uses)
	}

	// Records before the period are still walked, uncounted, so a call
	// made before the cutoff pairs with its result after it.
	s := sessionState{a: a, laneDefaultRead: laneDefaultRead(a.name, f.Header.Version)}
	s.reset = resetStart
	s.main = mainOf(f.Header.Uses)
	s.recording = recordsRetries(a.name, f.Header.Version)
	s.loadDeclares = loadDeclares(a.name, f.Header.Version)
	s.writer = version(f.Header.Version)
	s.rebuilt = true // the first call is never one right after a load
	for _, r := range f.Records {
		s.record(r, a.inPeriod(r.TS))
	}
	s.finish()
}

// pendingCall is a tool call awaiting its result.
type pendingCall struct {
	name      string
	counted   bool
	kind      string    // groupReadOnly, groupMCPOrWeb or groupOther
	decidedAt time.Time // its last approval decision; zero when none
	notRun    bool      // denied, or skipped before it ran
	// refused: the runtime answered it without running because its
	// arguments did not parse (tool_args_invalid), or because a call
	// through mcp_call named no tool (mcp_call_unresolved).
	refused bool
	// uncounted: a call through mcp_call in the period, counted when its
	// result says which tool it reached.
	uncounted bool
}

// groupSum accumulates a CallGroup before rounding.
type groupSum struct {
	responses, calls       int
	sequential, ifParallel float64
}

// openGroup is a response with several calls whose results are arriving.
type openGroup struct {
	counted             bool
	kind                string
	calls               int
	sequential, longest float64
}

// sessionState carries what spans records within one transcript.
type sessionState struct {
	a          *Aggregator
	inTurn     bool
	turnRounds int
	// inNotice: inside a turn that notices started (nagent v0.10.0), which
	// is no turn of the operator's. Never set together with inTurn.
	inNotice     bool
	noticeRounds int
	pending      []pendingCall // in call order
	group        *openGroup    // nil unless the response had several calls
	// laneDefaultRead: a shell call that declares no lane runs in the
	// read lane (lagent always; gem-agent since lanes arrived).
	laneDefaultRead bool
	prevTS          time.Time
	maxPrompt       int
	sawUsage        bool
	autoAtStart     bool
	roAtStart       bool
	mainCallState
}

// The message fields are decoded leniently: model-written arguments are
// not schema-guaranteed, and one odd value must not lose the message.
type toolCall struct {
	Name string          `json:"name"`
	Args json.RawMessage `json:"args"`
}

type message struct {
	Role      string          `json:"role"`
	Content   json.RawMessage `json:"content"`
	ToolCalls []toolCall      `json:"tool_calls"`
	// RoutedTo is the MCP tool a call through mcp_call reached (nagent
	// v0.8.0), on its result. It is read only as an MCP tool name.
	RoutedTo string `json:"routed_to"`
}

// text returns a raw JSON string value, or "" for anything else.
func text(raw json.RawMessage) string {
	var s string
	if json.Unmarshal(raw, &s) != nil {
		return ""
	}
	return s
}

func (s *sessionState) record(r transcript.Record, counted bool) {
	a := s.a
	rt := &a.rt
	// Walked for every record, counted or not: a main call just inside
	// the period is timed from, and compared with, what came before it.
	s.track(r, counted)
	if !counted {
		// A record outside the period still ends the turn that was open.
		switch r.Kind {
		case "message":
			var m message
			if json.Unmarshal(r.Data, &m) == nil {
				s.message(r, m, false)
			}
		case "notice_turn":
			var n noticeTurn
			if json.Unmarshal(r.Data, &n) == nil {
				s.noticeTurn(n, false)
			}
		}
		return
	}
	if !knownKinds[r.Kind] {
		rt.Anomalies.UnknownRecordKinds++
		return
	}
	unreadable := func() { rt.Anomalies.UnreadableLines++ }
	switch r.Kind {
	case "message":
		var m message
		if json.Unmarshal(r.Data, &m) != nil {
			unreadable()
			return
		}
		s.message(r, m, true)
	case "usage":
		u, ok := a.addTokens(r)
		if !ok {
			unreadable()
			return
		}
		if isMain(u.Source) {
			s.sawUsage = true
			s.maxPrompt = max(s.maxPrompt, u.Prompt)
			a.promptMain += u.Prompt
			a.cachedMain += u.Cached
		}
	case "notice_turn":
		var n noticeTurn
		if json.Unmarshal(r.Data, &n) != nil {
			unreadable()
			return
		}
		s.noticeTurn(n, true)
	case "background":
		var b backgroundRecord
		if json.Unmarshal(r.Data, &b) != nil {
			unreadable()
			return
		}
		a.background(b)
	case "compaction":
		rt.Context.Compactions++
	case "resumed":
		rt.Sessions.Resumed++
	case "auto_decision":
		var d struct {
			Name     string `json:"name"`
			Approved bool   `json:"approved"`
			Tier     string `json:"tier"`
			Model    bool   `json:"model"`
		}
		if json.Unmarshal(r.Data, &d) != nil {
			unreadable()
			return
		}
		if p := s.decided(d.Name); p != nil {
			p.decidedAt = r.TS
		}
		if d.Approved {
			rt.Approvals.Auto.Approved++
		} else {
			rt.Approvals.Auto.Escalated++
		}
		rt.Approvals.Auto.ByTier[closedSet(d.Tier, tiers)]++
		if d.Model {
			rt.Approvals.Auto.ModelConsulted++
		}
	case "gate_decision":
		var d struct {
			Name       string `json:"name"`
			Decision   string `json:"decision"`
			Source     string `json:"source"`
			MustPrompt bool   `json:"must_prompt"`
		}
		if json.Unmarshal(r.Data, &d) != nil {
			unreadable()
			return
		}
		if p := s.decided(d.Name); p != nil {
			if d.Source == "operator" {
				a.wait = append(a.wait, s.since(p, r.TS))
			}
			p.decidedAt = r.TS
			p.notRun = d.Decision == "denied"
		}
		switch d.Decision {
		case "approved":
			rt.Approvals.Gate.Approved++
		case "denied":
			rt.Approvals.Gate.Denied++
		default:
			rt.Approvals.Gate.OtherDecision++
		}
		rt.Approvals.Gate.BySource[closedSet(d.Source, gateSources)]++
		if d.MustPrompt {
			rt.Approvals.Gate.MustPrompt++
		}
	case "hook_denied", "tool_skipped", "tool_excluded", "tool_not_advertised", "ceiling_refused", "tool_args_invalid":
		switch r.Kind {
		case "hook_denied":
			rt.Approvals.HookDenied++
		case "tool_args_invalid":
			// lagent from v0.34.2 and nagent answer a call whose
			// arguments did not parse without running it.
			rt.Tools.ArgsInvalid++
		}
		var d struct {
			Name string `json:"name"`
		}
		if json.Unmarshal(r.Data, &d) != nil {
			unreadable()
			return
		}
		if p := s.decided(d.Name); p != nil {
			p.notRun = true
			p.refused = r.Kind == "tool_args_invalid"
		}
	case "mcp_call_unresolved":
		// nagent answered a call through mcp_call that named no tool,
		// without running anything. The record carries only what the
		// model wrote, never read here, and no name: it speaks for the
		// first call awaiting its result when that is mcp_call.
		if len(s.pending) == 0 || s.pending[0].name != MCPCallName {
			rt.Anomalies.UnmatchedDecisions++
			return
		}
		s.pending[0].notRun, s.pending[0].refused = true, true
	case "round_intervention":
		var d struct {
			Trigger string `json:"trigger"`
		}
		if json.Unmarshal(r.Data, &d) != nil {
			unreadable()
			return
		}
		rt.Interventions[closedSet(d.Trigger, triggers)]++
	case "mode_start":
		// Written once per process, so a resumed session has several;
		// the session counts once.
		var d struct {
			AutoApprove bool `json:"auto_approve"`
			ReadOnly    bool `json:"read_only"`
		}
		if json.Unmarshal(r.Data, &d) != nil {
			unreadable()
			return
		}
		s.autoAtStart = s.autoAtStart || d.AutoApprove
		s.roAtStart = s.roAtStart || d.ReadOnly
	case "mode_change":
		rt.Modes.ModeChanges++
	case "assistant_empty":
		rt.EmptyModelResponses++
	}
}

// decided returns the call a decision record speaks for: the runtimes
// decide on a call just before running it, so it is the first call still
// awaiting its result. Any other name is counted as an anomaly.
func (s *sessionState) decided(name string) *pendingCall {
	if len(s.pending) == 0 || !speaksFor(s.pending[0].name, name) {
		s.a.rt.Anomalies.UnmatchedDecisions++
		return nil
	}
	return &s.pending[0]
}

// speaksFor reports whether a record naming name speaks for a call made
// under call. A call through mcp_call is routed to an MCP tool before
// anything decides on it, so its records name that tool; it never
// reaches a built-in.
func speaksFor(call, name string) bool {
	if call == name {
		return true
	}
	_, isMCP := mcpServer(name)
	return call == MCPCallName && isMCP
}

// dropPending forgets the calls still awaiting a result — only a dead
// process leaves any — and counts a call through mcp_call among them as
// one of mcp_call: it reached no tool anyone can name.
func (s *sessionState) dropPending() {
	for _, p := range s.pending {
		if p.uncounted {
			s.a.countCall(toolCall{Name: MCPCallName})
		}
	}
	s.pending = s.pending[:0]
}

// since is the seconds from where the call's current stretch began — its
// last decision, or the previous result — to t.
func (s *sessionState) since(p *pendingCall, t time.Time) float64 {
	start := s.prevTS
	if !p.decidedAt.IsZero() {
		start = p.decidedAt
	}
	return max(t.Sub(start).Seconds(), 0)
}

func (s *sessionState) message(r transcript.Record, m message, counted bool) {
	a := s.a
	rt := &a.rt
	switch m.Role {
	case "user":
		if hasAnyPrefix(text(m.Content), runtimeNotePrefixes) {
			return
		}
		s.endTurn()
		s.endNotice()
		// A turn opened before the period is not counted, nor are the
		// rounds that answer it.
		s.inTurn = counted
	case "assistant":
		if counted {
			switch {
			case s.inTurn:
				s.turnRounds++
			case s.inNotice:
				s.noticeRounds++
			}
		}
		if len(m.ToolCalls) == 0 {
			return
		}
		if counted {
			rt.Tools.ResponsesWithCalls++
			if len(m.ToolCalls) > 1 {
				rt.Tools.MultiCallResponses++
			}
		}
		// The runtimes answer every call, even an interrupted one; only
		// a dead process leaves results missing, and that group is dropped.
		s.dropPending()
		s.group = nil
		s.prevTS = r.TS
		for _, c := range m.ToolCalls {
			p := pendingCall{name: c.Name, counted: counted, kind: callKind(c, s.laneDefaultRead)}
			switch {
			case !counted:
			case c.Name == MCPCallName:
				p.uncounted = true
			default:
				a.countCall(c)
			}
			s.pending = append(s.pending, p)
		}
		if len(m.ToolCalls) > 1 {
			// The kind is settled as the results arrive: a call the
			// runtime refused for its arguments ran nothing and does
			// not widen it. Before lagent v0.34.2 such a call ran on
			// empty arguments and left no refusal, so it still widens.
			s.group = &openGroup{counted: counted, kind: groupReadOnly}
		}
	case "tool":
		if len(s.pending) == 0 {
			if counted {
				rt.Anomalies.UnmatchedToolResults++
			}
			return
		}
		call := s.pending[0]
		s.pending = s.pending[1:]
		// The runtimes run a response's calls one after another, so each
		// call's time runs from the previous result (from the response
		// itself for the first call).
		sec := max(r.TS.Sub(s.prevTS).Seconds(), 0)
		run := s.since(&call, r.TS)
		if call.notRun {
			run = 0
		}
		s.prevTS = r.TS
		name := call.name
		if _, isMCP := mcpServer(m.RoutedTo); isMCP && call.name == MCPCallName {
			name = m.RoutedTo
		}
		if call.uncounted {
			a.countCall(toolCall{Name: name})
		}
		if g := s.group; g != nil {
			if !call.refused {
				g.kind = widerKind(g.kind, call.kind)
			}
			g.calls++
			g.sequential += run
			g.longest = max(g.longest, run)
			if len(s.pending) == 0 {
				s.group = nil
				if g.counted {
					a.addGroup(g)
				}
			}
		}
		if !call.counted || !counted {
			return
		}
		a.recordElapsed(name, sec)
		if !call.notRun {
			a.recordRun(name, run)
		}
		if call.name == "shell_exec" && timedOut(text(m.Content)) {
			rt.Shell.Timeouts++
		}
	}
}

// timedOut reports whether a shell result ends with the runtime's
// timeout line (and not merely mentions it, as a grep of the runtime's
// own source would).
func timedOut(content string) bool {
	content = strings.TrimRight(content, "\n")
	last := content[strings.LastIndexByte(content, '\n')+1:]
	return strings.HasPrefix(last, shellTimeoutMarker) && strings.HasSuffix(last, "]")
}

func (s *sessionState) endTurn() {
	if s.inTurn {
		s.a.rt.Turns.Count++
		s.a.rounds = append(s.a.rounds, float64(s.turnRounds))
	}
	s.inTurn, s.turnRounds = false, 0
}

func (s *sessionState) finish() {
	s.endTurn()
	s.endNotice()
	s.dropPending()
	if s.sawUsage {
		s.a.maxPrompt = append(s.a.maxPrompt, float64(s.maxPrompt))
	}
	if s.autoAtStart {
		s.a.rt.Modes.SessionsAutoApproveAtStart++
	}
	if s.roAtStart {
		s.a.rt.Modes.SessionsReadOnlyAtStart++
	}
	if s.recording {
		s.a.rt.Retries.SessionsRecording++
	}
	for v := range s.wroteIn {
		s.a.calls.version(v).sessions++
	}
}

func (a *Aggregator) countCall(c toolCall) {
	rt := &a.rt
	if server, ok := mcpServer(c.Name); ok {
		rt.Tools.MCP.Calls++
		a.mcpServers[server] = true
		a.mcpTools[c.Name] = true
		if a.opts.MCPNames {
			if rt.Tools.MCP.ByServer == nil {
				rt.Tools.MCP.ByServer = map[string]int{}
			}
			rt.Tools.MCP.ByServer[closed(server, serverRe)]++
		}
		return
	}
	if !BuiltinTools[c.Name] {
		rt.Tools.UnknownNameCalls++
		return
	}
	st := rt.Tools.Builtin[c.Name]
	st.Calls++
	rt.Tools.Builtin[c.Name] = st
	if c.Name == "shell_exec" {
		rt.Shell.ByLane[shellLane(c.Args)]++
	}
}

// callKind sorts one call for CallGroup.
func callKind(c toolCall, laneDefaultRead bool) string {
	if _, ok := mcpServer(c.Name); ok {
		return groupMCPOrWeb
	}
	switch {
	case readOnlyTools[c.Name]:
		return groupReadOnly
	case c.Name == "shell_exec":
		// The read lane is the runtimes' own "changes nothing" for a
		// shell call (gem-agent ADR-0073).
		lane := shellLane(c.Args)
		if lane == "read" || (lane == Unrecorded && laneDefaultRead) {
			return groupReadOnly
		}
		return groupOther
	case c.Name == "web_fetch" || c.Name == "web_search" || c.Name == MCPCallName:
		return groupMCPOrWeb
	default:
		return groupOther
	}
}

// laneEra is the first gem-agent release with shell lanes (ADR-0073).
var laneEra = [3]int{0, 69, 0}

// laneDefaultRead reports whether a shell call with no lane ran in the
// read lane. lagent and nagent had lanes from their first release; gem-agent before
// v0.69.0 had none, and a version that is not a release tag cannot be
// placed, so its undeclared calls are not taken to be reads.
func laneDefaultRead(runtime, v string) bool {
	if runtime == "lagent" || runtime == "nagent" {
		return true
	}
	return releaseAtLeast(v, laneEra)
}

// releaseAtLeast reports whether v is a release (or a build after one)
// numbered era or later. A version that is not a release tag cannot be
// placed and is not.
func releaseAtLeast(v string, era [3]int) bool {
	m := releaseRe.FindStringSubmatch(v)
	if m == nil {
		return false
	}
	for i := range 3 {
		n, _ := strconv.Atoi(m[i+1])
		if n != era[i] {
			return n > era[i]
		}
	}
	return true
}

// widerKind is the kind of a response holding calls of kinds a and b.
func widerKind(a, b string) string {
	if a == groupOther || b == groupOther {
		return groupOther
	}
	if a == groupMCPOrWeb || b == groupMCPOrWeb {
		return groupMCPOrWeb
	}
	return groupReadOnly
}

func (a *Aggregator) addGroup(g *openGroup) {
	sum := a.groups[g.kind]
	if sum == nil {
		sum = &groupSum{}
		a.groups[g.kind] = sum
	}
	sum.responses++
	sum.calls += g.calls
	sum.sequential += g.sequential
	sum.ifParallel += g.longest
}

// shellLane reads the lane a shell call declared, the way the runtimes'
// ParseLane does: case and surrounding space do not matter. A missing or
// empty lane is unrecorded — the call named none (where lanes exist it
// ran in the read lane; see laneDefaultRead); a value that is not a known
// lane — or not a string at all — is other.
func shellLane(args json.RawMessage) string {
	// The runtimes leave args out when they are empty (every runtime) and
	// when they did not parse (lagent, nagent): either way the call named
	// no lane, as the runtimes' ParseLane reads it.
	if len(args) == 0 {
		return Unrecorded
	}
	var fields map[string]json.RawMessage
	if json.Unmarshal(args, &fields) != nil {
		return Other
	}
	raw, ok := fields["access"]
	if !ok {
		return Unrecorded
	}
	var v string
	if json.Unmarshal(raw, &v) != nil {
		return Other
	}
	v = strings.ToLower(strings.TrimSpace(v))
	switch {
	case v == "":
		return Unrecorded
	case shellLanes[v]:
		return v
	case strings.HasPrefix(v, "unconfined:"):
		return "unconfined"
	default:
		return Other
	}
}

func (a *Aggregator) recordElapsed(name string, sec float64) {
	if _, ok := mcpServer(name); ok {
		a.mcpElapsed = append(a.mcpElapsed, sec)
		return
	}
	if BuiltinTools[name] {
		a.elapsed[name] = append(a.elapsed[name], sec)
	}
}

func (a *Aggregator) recordRun(name string, sec float64) {
	if _, ok := mcpServer(name); ok {
		a.mcpRun = append(a.mcpRun, sec)
		return
	}
	if BuiltinTools[name] {
		a.run[name] = append(a.run[name], sec)
	}
}

// Result finishes the runtime's summary.
func (a *Aggregator) Result() Runtime {
	rt := a.rt
	rt.Turns.RoundsPerTurn = dist(a.rounds)
	if rt.NoticeTurns != nil {
		// A copy: Result must not write through the aggregator's pointer.
		n := *rt.NoticeTurns
		n.RoundsPerTurn = dist(a.noticeRounds)
		rt.NoticeTurns = &n
	}
	rt.Context.MaxPromptTokensPerSession = dist(a.maxPrompt)
	if a.promptMain > 0 {
		rt.Context.CachedShareOfPrompt = round(float64(a.cachedMain)/float64(a.promptMain), 3)
	}
	builtin := make(map[string]ToolStat, len(rt.Tools.Builtin))
	for name, st := range rt.Tools.Builtin {
		st.ElapsedSec = dist(a.elapsed[name])
		st.RunSec = dist(a.run[name])
		builtin[name] = st
	}
	rt.Tools.Builtin = builtin
	rt.Tools.MCP.Servers = len(a.mcpServers)
	rt.Tools.MCP.Tools = len(a.mcpTools)
	rt.Tools.MCP.ElapsedSec = dist(a.mcpElapsed)
	rt.Tools.MCP.RunSec = dist(a.mcpRun)
	rt.Approvals.Gate.OperatorWaitSec = dist(a.wait)
	rt.MainCalls = a.calls.result(a.name == "nagent")
	if a.callTime != nil {
		rt.ModelCallTime = make(map[string]CallTime, len(a.callTime))
		for src, c := range a.callTime {
			rt.ModelCallTime[src] = CallTime{
				Calls: c.calls, Timed: len(c.call), CallSec: dist(c.call),
				CallSecTotal: round(c.callTotal, 1), AttemptSecTotal: round(c.attemptTotal, 1),
				FirstChunkSec: dist(c.firstChunk),
			}
		}
	}
	if rt.PromptComposition != nil {
		p := *rt.PromptComposition
		p.First = a.firstComp.result()
		rt.PromptComposition = &p
	}
	if a.opts.ByVersion {
		rt.ByVersion = a.calls.versionRows()
	}
	rt.Retries.BackoffSecTotal = round(a.calls.backoffSec, 1)
	rt.Tools.MultiCallByKind = make(map[string]CallGroup, len(a.groups))
	for kind, g := range a.groups {
		rt.Tools.MultiCallByKind[kind] = CallGroup{
			Responses:     g.responses,
			Calls:         g.calls,
			SequentialSec: round(g.sequential, 1),
			IfParallelSec: round(g.ifParallel, 1),
		}
	}
	return rt
}

// byNagent returns m for nagent and nil for the other runtimes, whose
// records carry no backend kind: a nil map is left out of the report.
func byNagent[M any](runtime string, m M) M {
	if runtime == "nagent" {
		return m
	}
	var zero M
	return zero
}

// countUses counts a nagent session's assignment. A header without one
// (a build from before the assignment was recorded) counts under
// unrecorded, so the uses add up to the sessions.
func (a *Aggregator) countUses(uses []transcript.Use) {
	if len(uses) == 0 {
		uses = []transcript.Use{{}}
	}
	for _, u := range uses {
		key := closedSet(u.Purpose, purposes)
		e, ok := a.rt.Uses[key]
		if !ok {
			e = Use{ByKind: map[string]int{}, Models: map[string]int{}}
		}
		e.ByKind[closedSet(u.BackendKind, backendKinds)]++
		e.Models[closed(u.Model, modelRe)]++
		a.rt.Uses[key] = e
	}
}

// mcpServer returns the server part of an MCP tool name
// ("mcp__<server>__<tool>").
func mcpServer(name string) (string, bool) {
	rest, ok := strings.CutPrefix(name, "mcp__")
	if !ok {
		return "", false
	}
	server, _, ok := strings.Cut(rest, "__")
	if !ok || server == "" {
		return "", false
	}
	return server, true
}

func dist(v []float64) Dist {
	if len(v) == 0 {
		return Dist{}
	}
	s := append([]float64(nil), v...)
	sort.Float64s(s)
	rank := func(p float64) float64 {
		return s[max(int(math.Ceil(p*float64(len(s))))-1, 0)]
	}
	return Dist{N: len(s), P50: round(rank(0.5), 1), P90: round(rank(0.9), 1), Max: round(s[len(s)-1], 1)}
}

func spread(v []float64) Spread {
	if len(v) == 0 {
		return Spread{}
	}
	s := append([]float64(nil), v...)
	sort.Float64s(s)
	rank := func(p float64) float64 {
		return s[max(int(math.Ceil(p*float64(len(s))))-1, 0)]
	}
	return Spread{N: len(s), P10: round(rank(0.1), 1), P50: round(rank(0.5), 1), P90: round(rank(0.9), 1), Max: round(s[len(s)-1], 1)}
}

func round(x float64, places int) float64 {
	p := math.Pow(10, float64(places))
	return math.Round(x*p) / p
}

func version(v string) string {
	switch {
	case v == "":
		return Unrecorded
	case v == "dev" || untaggedRe.MatchString(v):
		return "dev"
	case versionRe.MatchString(v):
		return v
	default:
		return Other
	}
}

func closed(v string, re *regexp.Regexp) string {
	if v == "" {
		return Unrecorded
	}
	if re.MatchString(v) && !strings.Contains(v, "..") {
		return v
	}
	return Other
}

func closedSet(v string, set map[string]bool) string {
	if v == "" {
		return Unrecorded
	}
	if set[v] {
		return v
	}
	return Other
}

func hasAnyPrefix(s string, prefixes []string) bool {
	for _, p := range prefixes {
		if strings.HasPrefix(s, p) {
			return true
		}
	}
	return false
}

func setOf(names ...string) map[string]bool {
	m := make(map[string]bool, len(names))
	for _, n := range names {
		m[n] = true
	}
	return m
}
