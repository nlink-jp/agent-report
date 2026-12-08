package aggregate

// The report's shape. Every field is a number, a boolean, or a map whose
// keys come from a closed set (enumerated values, a known tool list, or a
// name that passed a strict pattern). No string read from a transcript is
// copied out unless it is one of those keys.
//
// Field order is the order the table prints, so it reads top-down from
// "how much was used" to "what went wrong".

// SchemaVersion is the report format version.
const SchemaVersion = 1

// Report is the whole output.
type Report struct {
	Schema      int       `json:"schema"`
	Tool        string    `json:"tool"`
	ToolVersion string    `json:"tool_version"`
	Period      Period    `json:"period"`
	Runtimes    []Runtime `json:"runtimes"`
}

// Period is the window counted. Since is empty for all time.
type Period struct {
	Since string `json:"since"`
	Until string `json:"until"`
}

// Runtime is one runtime's summary.
type Runtime struct {
	Name        string         `json:"name"`
	Transcripts string         `json:"transcripts"` // "found" or "missing"
	Sessions    Sessions       `json:"sessions"`
	Versions    map[string]int `json:"versions"` // sessions per runtime version
	Models      map[string]int `json:"models"`   // sessions per header model
	Turns       Turns          `json:"turns"`
	// nagent only, like the maps below: a pointer the other runtimes
	// leave nil, so nagent's prints even when it counted nothing.
	NoticeTurns   *NoticeTurns           `json:"notice_turns,omitzero"`
	Background    *Background            `json:"background,omitzero"` // nagent only
	Context       Context                `json:"context"`
	Tokens        map[string]TokenBucket `json:"tokens"` // per call source
	TokensByModel map[string]TokenBucket `json:"tokens_by_model"`
	// nagent only: the same calls by the kind of backend that served
	// them, and the assignment each session started with. omitzero leaves
	// out only a nil map (the other runtimes); nagent's are never nil, so
	// they print even when empty, and a reader can tell "none" from an
	// older agent-report that had no such item.
	TokensByBackendKind map[string]TokenBucket `json:"tokens_by_backend_kind,omitzero"`
	Uses                map[string]Use         `json:"uses,omitzero"`
	MainCalls           MainCalls              `json:"main_calls"`
	PromptComposition   *PromptComposition     `json:"prompt_composition,omitzero"` // nagent only
	ModelCallTime       map[string]CallTime    `json:"model_call_time,omitzero"`    // nagent only; per call source
	Retries             Retries                `json:"retries"`
	Tools               Tools                  `json:"tools"`
	Shell               Shell                  `json:"shell"`
	Approvals           Approvals              `json:"approvals"`
	Interventions       map[string]int         `json:"interventions"` // per trigger
	Modes               Modes                  `json:"modes"`
	EmptyModelResponses int                    `json:"empty_model_responses"`
	NotRecorded         map[string]string      `json:"not_recorded"` // item → why it is absent
	Anomalies           Anomalies              `json:"anomalies"`
	// ByVersion is filled only with --by-version: nil otherwise, and left
	// out; with the flag an empty list still prints, so "no rows" reads
	// apart from "not asked for" or an older agent-report.
	ByVersion []VersionRow `json:"by_version,omitzero"`
}

// Sessions counts transcripts with activity in the period.
type Sessions struct {
	Count   int `json:"count"`
	Resumed int `json:"resumed"`
}

// Dist is a distribution summary.
type Dist struct {
	N   int     `json:"n"`
	P50 float64 `json:"p50"`
	P90 float64 `json:"p90"`
	Max float64 `json:"max"`
}

// Spread is a distribution summary with its lower tail: the smallest
// values of the first call's prompt are the fixed part every session
// carries before anything is done. Ranks are taken as in Dist.
type Spread struct {
	N   int     `json:"n"`
	P10 float64 `json:"p10"`
	P50 float64 `json:"p50"`
	P90 float64 `json:"p90"`
	Max float64 `json:"max"`
}

// VersionRow is the main calls one runtime version wrote. Each record of
// a session belongs to the build writing the session at that point: the
// header's version, then each resume's. Sessions counts the sessions in
// which this version wrote a main call in the period, so a session
// resumed by another version counts under each, and a session with no
// main call's usage in the period under none: the rows need not add up to
// sessions.count. Version is a release tag or git describe output, or
// dev, other or unrecorded, as in Versions.
type VersionRow struct {
	Version               string   `json:"version"`
	Sessions              int      `json:"sessions"`
	FirstCallPromptTokens Spread   `json:"first_call_prompt_tokens"`
	MainCalls             int      `json:"main_calls"`
	Prompt                int      `json:"prompt"`
	Cached                int      `json:"cached"`
	HitCalls              int      `json:"hit_calls"`
	CachedShare           float64  `json:"cached_share"`
	AfterMCPLoad          CallCell `json:"after_mcp_load"`
	WaitSec               Dist     `json:"wait_sec"`
}

// Turns describes operator turns: one user message and the model rounds
// that answered it.
type Turns struct {
	Count         int  `json:"count"`
	RoundsPerTurn Dist `json:"rounds_per_turn"`
}

// NoticeTurns describes the turns that notices started (nagent v0.10.0):
// a background job or an alarm reported while the operator was away, and
// the model answered with no text of the operator's. They are no operator
// turns and are not in Turns. ByOutcome counts the runtime's notice_turn
// records by what came of them — started, or held_at_bound where the
// runtime held the notices back rather than chain another turn. Notices
// adds up the notices the started turns carried, MaxChain is the longest
// run of such turns one after another, and RoundsPerTurn's n is the turns
// counted. Notices that arrive with the operator's text are the
// operator's turn and leave no record.
type NoticeTurns struct {
	ByOutcome     map[string]int `json:"by_outcome"`
	Notices       int            `json:"notices"`
	MaxChain      int            `json:"max_chain"`
	RoundsPerTurn Dist           `json:"rounds_per_turn"`
}

// Background counts nagent's records of background jobs and alarms
// (v0.10.0): how often each happened, not how long a job ran or how late
// an alarm fired. ByOp is keyed by the event — an alarm set, fired or
// cancelled, a job started, ended, stopped, timed out or failed, and
// swept for what a start-up found left over.
type Background struct {
	Records int                     `json:"records"`
	ByOp    map[string]BackgroundOp `json:"by_op"`
}

// BackgroundOp is the records of one event. By sorts them by who caused
// it, in nagent's words: the model sets an alarm and starts a job, so an
// alarm set, an alarm fired and a job started carry model; a cancel, a
// stop, a timeout and a sweep carry who ended the thing (the model, the
// operator, the session's end, a clear, the timeout, the ceiling, the
// start-up sweep). A job that ended or failed by itself names no one, and
// counts under none.
type BackgroundOp struct {
	Records int            `json:"records"`
	By      map[string]int `json:"by"`
}

// Context describes how large the conversation grew.
type Context struct {
	MaxPromptTokensPerSession Dist    `json:"max_prompt_tokens_per_session"`
	CachedShareOfPrompt       float64 `json:"cached_share_of_prompt"`
	Compactions               int     `json:"compactions"`
}

// Use is one of nagent's uses (main, risk, summary, librarian): how many
// sessions started with it assigned to each kind of backend, and to which
// model. The profile name the assignment also carries is never read.
type Use struct {
	ByKind map[string]int `json:"by_kind"`
	Models map[string]int `json:"models"`
}

// TokenBucket is the spend of one call source.
type TokenBucket struct {
	Calls    int `json:"calls"`
	Prompt   int `json:"prompt"`
	Output   int `json:"output"`
	Thoughts int `json:"thoughts"`
	Cached   int `json:"cached"`
}

// MainCalls takes the main loop's model calls one at a time: how long each
// kept the operator waiting and how much of what it sent was served from
// the provider's cache. A call starts at the record that ended the work
// before it — the message it answers, a compaction, a round-limit
// decision, or another model call's usage record — and ends at its own
// usage record, so its wait is the model's time and holds any retry
// inside it. RetrySecTotal is the part of WaitSecTotal spent before the
// attempt that answered began: the refused attempts and the backoff
// after each, read from the runtime's retry records. Where no session
// could record a retry (see Retries) its zero, and CallsWithRetry's, mean
// "not recorded".
//
// The tables sort the same calls. A call is a hit when at least half of
// its prompt was cached. ByPromptSize takes every call. AfterReset takes
// the calls whose prompt could not have been sent before — the session's
// first, the first after a compaction, a resume or a clear, and the
// first after the tool declarations or the system prompt changed — where
// a miss is expected. The other calls repeat what the main call before
// them sent, and are sorted twice by how long ago that was when they
// started: ByIdle from the end of that call (the time between the two —
// tools, approvals, the operator), ByPrefixAge from its start (the same
// plus that call's own length). Neither includes the call's own length,
// so a slow call does not move itself down its table. A call whose
// predecessor's start is not known is in ByIdle only. ByBackendKind
// (nagent only) takes every call by the kind of backend that served it:
// an OpenAI-compatible server may report no cached count at all, which
// reads as a miss, so its calls are kept apart from Vertex's.
//
// ByChange (nagent only) takes every call by what nagent says changed in
// its request since the main call before — nagent compares the two and
// writes the answer on the usage record, so this is the runtime's word
// where AfterReset is this tool's reading of the records around the call.
// unchanged: nothing did. history_*: the system prompt and the
// declarations are the same and the conversation was rewritten, by a
// compaction or by a cause nagent could not name. system_changed,
// tools_changed, both_changed: the system prompt, the declarations or
// both changed — these come first in the request, so the row holds the
// call whatever the conversation did. first_*: nothing to compare with,
// at a start, a resume or a clear. unrecorded: written before nagent
// v0.9.0. other: words or a pair of words nagent does not write. The
// rows add up to Calls. A miss in unchanged is one nagent's side gives no
// reason for; the table says what nagent compared, not how the provider
// keeps its cache.
//
// UnchangedByGap takes the unchanged calls by the time nagent measured
// from the return of the main call before to the sending of this one,
// with a last row, unrecorded, for a call that carries no such time. Its
// rows add up to unchanged's calls. ByIdle sorts by the same gap as read
// from the records' timestamps, so the two need not agree row by row.
type MainCalls struct {
	Calls          int     `json:"calls"`
	WaitSec        Dist    `json:"wait_sec"`
	WaitSecTotal   float64 `json:"wait_sec_total"`
	CallsWithRetry int     `json:"calls_with_retry"`
	RetrySecTotal  float64 `json:"retry_sec_total"`
	// FirstCallPromptTokens is the prompt of each session's first main
	// call — the session's own first, not the first in the period.
	FirstCallPromptTokens Spread `json:"first_call_prompt_tokens"`
	// AfterMCPLoad is the main call right after MCP tools were loaded
	// (mcp_advertise) with nothing else rebuilding the prompt since the
	// call before: a cut across the tables below, not a share of them.
	AfterMCPLoad  CallCell   `json:"after_mcp_load"`
	ByPromptSize  []CallCell `json:"by_prompt_size"`
	AfterReset    []CallCell `json:"after_reset"`
	ByIdle        []CallCell `json:"by_idle"`
	ByPrefixAge   []CallCell `json:"by_prefix_age"`
	ByBackendKind []CallCell `json:"by_backend_kind,omitzero"`
	// ByChange and UnchangedByGap (nagent only, from v0.9.0's records).
	ByChange       []CallCell `json:"by_change,omitzero"`
	UnchangedByGap []CallCell `json:"unchanged_by_gap,omitzero"`
}

// PromptComposition reads nagent's record of the prefix it composed — the
// system prompt and the tool declarations, which come before the
// conversation in every request (nagent v0.9.0). nagent writes one before
// a session's first main call and before the first main call after
// anything recomposed the prefix. Records counts them; ByPrefix sorts
// them by how the prefix differed from the one sent before (first, same,
// system, tools, both); ByCause by what recomposed it, with how many of
// those left it the same. A record that names two causes counts under
// both, so ByCause can add up to more than Records.
type PromptComposition struct {
	Records  int                         `json:"records"`
	ByPrefix map[string]int              `json:"by_prefix"`
	ByCause  map[string]CompositionCause `json:"by_cause"`
	First    FirstComposition            `json:"first"`
}

// CompositionCause is the records that name one cause.
type CompositionCause struct {
	Records    int `json:"records"`
	PrefixSame int `json:"prefix_same"`
}

// FirstComposition is the size of the prefix a session started with: its
// first composition record, where no main call came before it — the
// session's own first, as with FirstCallPromptTokens, so a session that
// began under a build with no such record is not in it. Sizes are bytes,
// not tokens, and declarations are counted too. Each distribution is
// taken on its own: the parts' medians do not add up to SystemBytes'.
type FirstComposition struct {
	N                int              `json:"n"`
	SystemBytes      Spread           `json:"system_bytes"`
	Parts            CompositionParts `json:"parts"`
	DeclBuiltin      Spread           `json:"decl_builtin"`
	DeclBuiltinBytes Spread           `json:"decl_builtin_bytes"`
	DeclMCP          Spread           `json:"decl_mcp"`
	DeclMCPBytes     Spread           `json:"decl_mcp_bytes"`
}

// CompositionParts is the system prompt by part, in bytes, under the
// names nagent gives the parts. Other is nagent's own remainder; Unlisted
// adds up the parts this tool has no name for.
type CompositionParts struct {
	Security            Spread `json:"security"`
	Base                Spread `json:"base"`
	ProjectInstructions Spread `json:"project_instructions"`
	Skills              Spread `json:"skills"`
	Memory              Spread `json:"memory"`
	MCPServers          Spread `json:"mcp_servers"`
	MCPForms            Spread `json:"mcp_forms"`
	MCPTrigger          Spread `json:"mcp_trigger"`
	Other               Spread `json:"other"`
	Unlisted            Spread `json:"unlisted"`
}

// CallTime is how long one source's model calls took, as nagent measured
// them inside the call (v0.9.0, nagent design §19.5). Calls is the usage
// records of the source, the same number as its Tokens; Timed is those
// that carry a time, and everything below is taken from them. CallSec
// runs from the start of the call to its return, retries and backoff
// included; AttemptSecTotal adds up the attempt that answered alone, so
// the total's excess over it is time spent before that attempt began.
// FirstChunkSec is the time to the first piece of a streamed answer, and
// its n the calls that streamed.
//
// MainCalls.WaitSec is another measure of the main loop's calls: this
// tool's, from the end of the work before to the usage record, and so
// the longer of the two.
type CallTime struct {
	Calls           int     `json:"calls"`
	Timed           int     `json:"timed"`
	CallSec         Dist    `json:"call_sec"`
	CallSecTotal    float64 `json:"call_sec_total"`
	AttemptSecTotal float64 `json:"attempt_sec_total"`
	FirstChunkSec   Dist    `json:"first_chunk_sec"`
}

// CallCell is one row of a MainCalls table. Bucket is one of a fixed
// list, and every bucket is printed, an empty one with zeros. Prompt and
// Cached are token sums; the waits are split by hit and miss because a
// miss on a large prompt is the slow case.
type CallCell struct {
	Bucket      string `json:"bucket"`
	Calls       int    `json:"calls"`
	Prompt      int    `json:"prompt"`
	Cached      int    `json:"cached"`
	HitCalls    int    `json:"hit_calls"`
	WaitSecHit  Dist   `json:"wait_sec_hit"`
	WaitSecMiss Dist   `json:"wait_sec_miss"`
}

// Retries counts the backoff retries of model calls, whichever call made
// them. Only a runtime build that writes a retry record can show any:
// SessionsRecording is how many of the counted sessions were started or
// resumed by such a build, and a zero Count beside a zero
// SessionsRecording means "not recorded", not "none". BackoffSecTotal
// adds up the waits between attempts; it leaves out the time the refused
// attempts themselves took. A call that gave up after its last attempt
// leaves its retries here and nothing in MainCalls, because the runtimes
// write no usage record for it.
type Retries struct {
	SessionsRecording int            `json:"sessions_recording"`
	Count             int            `json:"count"`
	ByCause           map[string]int `json:"by_cause"`
	BySource          map[string]int `json:"by_source"`
	ByModel           map[string]int `json:"by_model"`
	BackoffSecTotal   float64        `json:"backoff_sec_total"`
}

// ToolStat is one tool's calls. Elapsed runs from the end of the previous
// call in the same model response (from the response itself for the first
// call) to this call's result: the runtimes run a response's calls one
// after another, so it is the call's own time, including any time spent
// waiting for an approval or an answer. Run starts instead at the call's
// last approval decision, when it had one, so it leaves out the risk
// review and the wait at the prompt; a call that did not run (denied at
// the prompt or by a hook, or skipped) is not in it.
type ToolStat struct {
	Calls      int  `json:"calls"`
	ElapsedSec Dist `json:"elapsed_sec"`
	RunSec     Dist `json:"run_sec"`
}

// Tools summarises tool calls.
type Tools struct {
	ResponsesWithCalls int                  `json:"responses_with_calls"`
	MultiCallResponses int                  `json:"multi_call_responses"`
	MultiCallByKind    map[string]CallGroup `json:"multi_call_by_kind"`
	Builtin            map[string]ToolStat  `json:"builtin"`
	UnknownNameCalls   int                  `json:"unknown_name_calls"`
	// ArgsInvalid counts calls the runtime answered without running them
	// because their arguments did not parse (lagent from v0.34.2, nagent).
	ArgsInvalid int `json:"args_invalid"`
	MCP         MCP `json:"mcp"`
}

// CallGroup sums the responses with several calls of one kind: read_only
// (built-in tools the runtimes mark as not changing anything, and
// read-lane shell calls), with_mcp_or_web (those plus MCP, web_fetch or
// web_search calls), or other. Sequential is the run seconds of every
// call added up, as the runtimes ran them; if_parallel adds up only each
// response's longest call — the time had the calls run at once, an
// estimate that assumes they would not slow one another and could all
// start together. The runtimes answer every call, an interrupted one at
// once, so such a call counts with almost no time; only a response whose
// results are missing (the process died) is not counted.
type CallGroup struct {
	Responses     int     `json:"responses"`
	Calls         int     `json:"calls"`
	SequentialSec float64 `json:"sequential_sec"`
	IfParallelSec float64 `json:"if_parallel_sec"`
}

// MCP summarises calls to MCP servers. ByServer is filled only when the
// operator asks for names (--mcp-names).
type MCP struct {
	Calls      int            `json:"calls"`
	Servers    int            `json:"servers"`
	Tools      int            `json:"tools"`
	ElapsedSec Dist           `json:"elapsed_sec"`
	RunSec     Dist           `json:"run_sec"`
	ByServer   map[string]int `json:"by_server,omitempty"`
}

// Shell summarises shell_exec.
type Shell struct {
	ByLane   map[string]int `json:"by_lane"`
	Timeouts int            `json:"timeouts"`
}

// Approvals summarises the approval ladder.
type Approvals struct {
	Auto       AutoApprovals `json:"auto"`
	Gate       GateApprovals `json:"gate"`
	HookDenied int           `json:"hook_denied"`
}

// AutoApprovals are decisions the auto-approve ladder made.
type AutoApprovals struct {
	Approved       int            `json:"approved"`
	Escalated      int            `json:"escalated"`
	ByTier         map[string]int `json:"by_tier"`
	ModelConsulted int            `json:"model_consulted"`
}

// GateApprovals are decisions taken at the approval prompt. The operator
// wait runs from the call's start (or its auto-approve decision) to the
// operator's answer. A one-shot run denies at the prompt without asking
// and is recorded the same way, as a wait of almost nothing; how a run
// was launched is not recorded, so those cannot be told apart.
type GateApprovals struct {
	Approved        int            `json:"approved"`
	Denied          int            `json:"denied"`
	OtherDecision   int            `json:"other_decision"`
	BySource        map[string]int `json:"by_source"`
	MustPrompt      int            `json:"must_prompt"`
	OperatorWaitSec Dist           `json:"operator_wait_sec"`
}

// Modes counts session modes. A session counts once even when it was
// resumed and started again.
type Modes struct {
	SessionsAutoApproveAtStart int `json:"sessions_auto_approve_at_start"`
	SessionsReadOnlyAtStart    int `json:"sessions_read_only_at_start"`
	ModeChanges                int `json:"mode_changes"`
}

// Anomalies are what the reader could not use.
type Anomalies struct {
	UnreadableDirectories int `json:"unreadable_directories"`
	UnreadableFiles       int `json:"unreadable_files"`
	FilesWithoutHeader    int `json:"files_without_header"`
	UnsupportedSchema     int `json:"unsupported_schema"`
	UnreadableLines       int `json:"unreadable_lines"`
	UnknownRecordKinds    int `json:"unknown_record_kinds"`
	UnmatchedToolResults  int `json:"unmatched_tool_results"`
	// A decision record that names a call other than the one awaiting its
	// result: the run and wait times above assume the order the runtimes
	// write today.
	UnmatchedDecisions int `json:"unmatched_decisions"`
}
