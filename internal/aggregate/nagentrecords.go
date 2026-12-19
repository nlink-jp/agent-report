package aggregate

// The records nagent added from v0.9.0 on (RFP addendum B). Each is read
// for numbers and for words matched against the closed sets below; no
// other field of them is read.

var (
	noticeOutcomes = setOf("started", "held_at_bound")
	prefixWords    = setOf("first", "same", "system", "tools", "both")
	causeWords     = setOf("start", "resume", "clear", "mcp_reload", "mcp_settings", "skills_reload", "grant", "mcp_load",
		"model_switch") // model_switch: nagent v0.19.0
	backgroundOps = setOf("alarm_set", "alarm_fired", "alarm_cancelled", "job_started", "job_ended",
		"job_stopped", "job_timed_out", "job_failed", "swept")
	backgroundBy = setOf("model", "operator", "session_end", "clear", "timeout", "ceiling", "startup_sweep")
)

// byNone is the By key of a background record that names no one: nagent
// leaves the field out of an event nobody caused, so its absence is no
// gap in the record.
const byNone = "none"

// backgroundRecord is the part of nagent's background record that is
// read: the event and who caused it. The job or alarm id, the session it
// came from, the lane, the exit status and the times are not.
type backgroundRecord struct {
	Op string `json:"op"`
	By string `json:"by"`
}

// background counts one background record in the period.
func (a *Aggregator) background(b backgroundRecord) {
	bg := a.rt.Background
	if bg == nil {
		return
	}
	bg.Records++
	op := closedSet(b.Op, backgroundOps)
	e := bg.ByOp[op]
	if e.By == nil {
		e.By = map[string]int{}
	}
	e.Records++
	by := byNone
	if b.By != "" {
		by = closedSet(b.By, backgroundBy)
	}
	e.By[by]++
	bg.ByOp[op] = e
}

// promptComposition is nagent's record of the prefix it composed
// (v0.9.0, nagent design §19).
type promptComposition struct {
	Causes      []string       `json:"causes"`
	Prefix      string         `json:"prefix"`
	SystemBytes int            `json:"system_bytes"`
	Parts       map[string]int `json:"parts"`
	Decl        struct {
		Builtin      int `json:"builtin"`
		BuiltinBytes int `json:"builtin_bytes"`
		MCP          int `json:"mcp"`
		MCPBytes     int `json:"mcp_bytes"`
	} `json:"decl"`
}

// firstComposition accumulates FirstComposition. parts follows partNames,
// with the unlisted sum last.
type firstComposition struct {
	system, declBuiltin, declBuiltinBytes, declMCP, declMCPBytes []float64
	parts                                                        [len(partNames) + 1][]float64
}

// partNames are the parts of the system prompt as nagent names them, in
// CompositionParts' order.
var partNames = [...]string{
	"security", "base", "project_instructions", "skills", "memory",
	"mcp_servers", "mcp_forms", "mcp_trigger", "other",
}

// composition counts one prompt_composition record in the period; first
// marks the session's first prefix.
func (a *Aggregator) composition(d promptComposition, first bool) {
	pc := a.rt.PromptComposition
	if pc == nil {
		return
	}
	pc.Records++
	pc.ByPrefix[closedSet(d.Prefix, prefixWords)]++
	// A record counts once under each key, however its words fall on it.
	keys := map[string]bool{}
	for _, c := range d.Causes {
		keys[closedSet(c, causeWords)] = true
	}
	if len(keys) == 0 {
		keys[Unrecorded] = true
	}
	for k := range keys {
		e := pc.ByCause[k]
		e.Records++
		if d.Prefix == "same" {
			e.PrefixSame++
		}
		pc.ByCause[k] = e
	}
	if !first {
		return
	}
	f := &a.firstComp
	add := func(to *[]float64, v int) { *to = append(*to, float64(v)) }
	add(&f.system, d.SystemBytes)
	add(&f.declBuiltin, d.Decl.Builtin)
	add(&f.declBuiltinBytes, d.Decl.BuiltinBytes)
	add(&f.declMCP, d.Decl.MCP)
	add(&f.declMCPBytes, d.Decl.MCPBytes)
	// A part the record does not name is a part of no bytes; a name this
	// tool does not know is added up and never read further.
	unlisted := 0
	for name, bytes := range d.Parts {
		unlisted += bytes
		for _, known := range partNames {
			if name == known {
				unlisted -= bytes
				break
			}
		}
	}
	for i, name := range partNames {
		add(&f.parts[i], d.Parts[name])
	}
	add(&f.parts[len(partNames)], unlisted)
}

func (f *firstComposition) result() FirstComposition {
	return FirstComposition{
		N:           len(f.system),
		SystemBytes: spread(f.system),
		Parts: CompositionParts{
			Security: spread(f.parts[0]), Base: spread(f.parts[1]), ProjectInstructions: spread(f.parts[2]),
			Skills: spread(f.parts[3]), Memory: spread(f.parts[4]), MCPServers: spread(f.parts[5]),
			MCPForms: spread(f.parts[6]), MCPTrigger: spread(f.parts[7]), Other: spread(f.parts[8]),
			Unlisted: spread(f.parts[9]),
		},
		DeclBuiltin: spread(f.declBuiltin), DeclBuiltinBytes: spread(f.declBuiltinBytes),
		DeclMCP: spread(f.declMCP), DeclMCPBytes: spread(f.declMCPBytes),
	}
}

// noticeTurn is nagent's record of notices that arrived with no text of
// the operator's (v0.10.0).
type noticeTurn struct {
	Outcome string `json:"outcome"`
	Notices int    `json:"notices"`
	Chain   int    `json:"chain"`
}

// noticeTurn ends the operator's turn where notices started a turn of
// their own: nagent writes the record, then the notices as a runtime note,
// and the rounds that follow answer the notices, not the operator. Notices
// held back at the bound start nothing. A record outside the period ends
// what was open and starts nothing that is counted, as a message does.
// The other runtimes' turns are left as they are.
func (s *sessionState) noticeTurn(n noticeTurn, counted bool) {
	nt := s.a.rt.NoticeTurns
	if nt == nil {
		// Only nagent writes the record; in another runtime's transcript
		// it means nothing this tool knows, and it ends no turn there.
		return
	}
	started := n.Outcome == "started"
	if counted {
		nt.ByOutcome[closedSet(n.Outcome, noticeOutcomes)]++
		if started {
			nt.Notices += max(n.Notices, 0)
			nt.MaxChain = max(nt.MaxChain, n.Chain)
		}
	}
	if !started {
		return
	}
	s.endTurn()
	s.endNotice()
	s.inNotice = counted
}

func (s *sessionState) endNotice() {
	if s.inNotice {
		s.a.noticeRounds = append(s.a.noticeRounds, float64(s.noticeRounds))
	}
	s.inNotice, s.noticeRounds = false, 0
}

// callTimeSum accumulates one source's CallTime.
type callTimeSum struct {
	calls                   int
	call, firstChunk        []float64
	callTotal, attemptTotal float64
}

// addCallTime counts one usage record under its source, the key its
// tokens are counted under, so Calls agrees with Tokens. A record with no
// call time (written before v0.9.0, or by a call nagent does not time)
// adds to Calls alone.
func (a *Aggregator) addCallTime(src string, u usageRecord) {
	c := a.callTime[src]
	if c == nil {
		c = &callTimeSum{}
		a.callTime[src] = c
	}
	c.calls++
	sec, ok := millis(u.CallMS)
	if !ok {
		return
	}
	c.call = append(c.call, sec)
	c.callTotal += sec
	if sec, ok := millis(u.AttemptMS); ok {
		c.attemptTotal += sec
	}
	if sec, ok := millis(u.FirstChunkMS); ok {
		c.firstChunk = append(c.firstChunk, sec)
	}
}
