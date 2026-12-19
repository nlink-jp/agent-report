package aggregate

import (
	"bytes"
	"encoding/json"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/nlink-jp/agent-report/internal/transcript"
)

// The main loop's model calls, one at a time (MainCalls), and the retry
// records (Retries). Both are read from what the runtimes write: a usage
// record after each call, the records that end the work before it, and —
// from the builds that have it — a model_retry record for each backoff.
// A retry belongs to the main call in flight when its source is "main";
// nothing else of the record is used to place it.

// sizeBuckets and gapBuckets are the fixed rows of the MainCalls tables,
// in print order; the last row of each takes everything above.
var (
	sizeBuckets = []struct {
		under int
		name  string
	}{
		{100_000, "under_100k"}, {200_000, "100k_to_200k"},
		{400_000, "200k_to_400k"}, {600_000, "400k_to_600k"},
	}
	gapBuckets = []struct {
		under float64
		name  string
	}{
		{30, "under_30s"}, {60, "30s_to_60s"}, {120, "60s_to_120s"},
		{300, "120s_to_300s"}, {900, "300s_to_900s"},
	}
)

const (
	sizeTop = "600k_and_over"
	gapTop  = "900s_and_over"
)

// Why a main call's prompt could not have been sent before.
const (
	resetStart      = "session_start"
	resetCompaction = "compaction"
	resetResume     = "resume"
	resetClear      = "clear"
	// nagent moved the conversation to another model mid-session (/model,
	// from v0.19.0): the new model has none of the old one's cache.
	resetModelSwitch = "model_switch"
	// The tool declarations or the system prompt changed: both come
	// before the conversation in the request, so the whole of it is new.
	resetDeclared = "tools_or_prompt_changed"
)

var resetOrder = []string{resetStart, resetCompaction, resetResume, resetClear, resetModelSwitch, resetDeclared}

// The rows of MainCalls.ByChange, from a call that sent again what the
// call before it sent to one whose whole prompt was new.
const (
	changeNone              = "unchanged"
	changeHistoryCompaction = "history_compaction"
	changeHistoryUnknown    = "history_unknown"
	changeHistoryOther      = "history_other"
	changeSystem            = "system_changed"
	changeTools             = "tools_changed"
	changeBoth              = "both_changed"
	changeFirstStart        = "first_start"
	changeFirstResume       = "first_resume"
	changeFirstClear        = "first_clear"
	// nagent forgets the request it compares with at every /model (from
	// v0.19.0), whatever the switch changed.
	changeFirstModelSwitch = "first_model_switch"
	changeFirstOther       = "first_other"
)

var changeOrder = []string{
	changeNone, changeHistoryCompaction, changeHistoryUnknown, changeHistoryOther,
	changeSystem, changeTools, changeBoth,
	changeFirstStart, changeFirstResume, changeFirstClear, changeFirstModelSwitch, changeFirstOther,
	Unrecorded, Other,
}

// changeRow names the ByChange row of a main call from what nagent wrote
// on its usage record (nagent design §19): prefix compares the system
// prompt and the declarations with the call before, history the
// conversation, and cause says why the conversation is new. Only the
// pairs nagent writes have a row of their own; anything else is other.
//
// The request carries the prefix before the conversation and a cache
// serves what matches from the start, so a changed prefix names the call
// whatever the conversation did.
func changeRow(prefix, history, cause string) string {
	switch {
	case prefix == "":
		return Unrecorded
	case prefix == "first" && history == "first":
		switch cause {
		case "start":
			return changeFirstStart
		case "resume":
			return changeFirstResume
		case "clear":
			return changeFirstClear
		case "model_switch":
			return changeFirstModelSwitch
		}
		return changeFirstOther
	case history != "kept" && history != "rewritten":
		return Other
	case prefix == "both":
		return changeBoth
	case prefix == "system":
		return changeSystem
	case prefix == "tools":
		return changeTools
	case prefix != "same":
		return Other
	case history == "kept":
		return changeNone
	}
	switch cause {
	case "compaction":
		return changeHistoryCompaction
	case "unknown":
		return changeHistoryUnknown
	}
	return changeHistoryOther
}

// backendKindOrder is the rows of MainCalls.ByBackendKind: nagent's two
// kinds, then a record that names none and one that names another.
var backendKindOrder = []string{"vertex", "openai", Unrecorded, Other}

// retryCauses are the values the runtimes write as a retry's cause: the
// transient statuses they retry on, "connection" for a dropped connection
// to an OpenAI-compatible server (nagent), and "error" for a failure that
// carries no status.
var retryCauses = setOf("429", "500", "502", "503", "504", "connection", "error")

// retryEra is the first gem-agent release that records a retry
// (gem-agent ADR-0116).
var retryEra = [3]int{0, 102, 0}

// recordsRetries reports whether a session of this runtime and version
// could hold a retry record. lagent writes none; nagent writes one from
// before its first release, so every nagent build does.
func recordsRetries(runtime, v string) bool {
	switch runtime {
	case "nagent":
		return true
	case "gem-agent":
		return releaseAtLeast(v, retryEra)
	}
	return false
}

// loadsFixedEra is the first nagent release whose load declares nothing
// (nagent design §18): it writes mcp_advertise and makes the tools
// callable through mcp_call, while the declarations and the system prompt
// stay as they were.
var loadsFixedEra = [3]int{0, 8, 0}

// loadDeclares reports whether an mcp_advertise record written by a
// build of this runtime and version means the declarations changed.
// gem-agent's load declares the tools it advertises; nagent's did until
// v0.8.0. A nagent version that is not a release tag cannot be placed
// and is taken to declare, as every nagent build before v0.8.0 did.
func loadDeclares(runtime, v string) bool {
	return runtime != "nagent" || !releaseAtLeast(v, loadsFixedEra)
}

func sizeBucket(prompt int) string {
	for _, b := range sizeBuckets {
		if prompt < b.under {
			return b.name
		}
	}
	return sizeTop
}

func gapBucket(sec float64) string {
	for _, b := range gapBuckets {
		if sec < b.under {
			return b.name
		}
	}
	return gapTop
}

// cellSum accumulates a CallCell before its distributions are drawn.
type cellSum struct {
	calls, prompt, cached, hits int
	hitWait, missWait           []float64
}

func (c *cellSum) add(prompt, cached int, hit, timed bool, wait float64) {
	c.calls++
	c.prompt += prompt
	c.cached += cached
	if hit {
		c.hits++
	}
	if !timed {
		return
	}
	if hit {
		c.hitWait = append(c.hitWait, wait)
	} else {
		c.missWait = append(c.missWait, wait)
	}
}

// callSums accumulates MainCalls and the retry backoff for one runtime.
type callSums struct {
	calls, withRetry             int
	wait                         []float64
	waitTotal, retryTotal        float64
	backoffSec                   float64
	bySize, reset, byIdle, byAge map[string]*cellSum
	byKind                       map[string]*cellSum
	byChange, unchangedByGap     map[string]*cellSum
	first                        []float64
	afterLoad                    cellSum
	byVersion                    map[string]*versionSum
}

// versionSum accumulates one VersionRow.
type versionSum struct {
	sessions  int
	first     []float64
	calls     cellSum
	wait      []float64
	afterLoad cellSum
}

func newCallSums() callSums {
	return callSums{
		bySize: map[string]*cellSum{}, reset: map[string]*cellSum{},
		byIdle: map[string]*cellSum{}, byAge: map[string]*cellSum{},
		byKind: map[string]*cellSum{}, byVersion: map[string]*versionSum{},
		byChange: map[string]*cellSum{}, unchangedByGap: map[string]*cellSum{},
	}
}

func (c *callSums) version(v string) *versionSum {
	e := c.byVersion[v]
	if e == nil {
		e = &versionSum{}
		c.byVersion[v] = e
	}
	return e
}

// drawCell draws a cellSum as one row named bucket.
func drawCell(c *cellSum, bucket string) CallCell {
	return CallCell{
		Bucket: bucket, Calls: c.calls, Prompt: c.prompt, Cached: c.cached, HitCalls: c.hits,
		WaitSecHit: dist(c.hitWait), WaitSecMiss: dist(c.missWait),
	}
}

// afterMCPLoad is the bucket of MainCalls.AfterMCPLoad.
const afterMCPLoad = "after_mcp_load"

// versionRows draws ByVersion in versionLess order; never nil.
func (c *callSums) versionRows() []VersionRow {
	names := make([]string, 0, len(c.byVersion))
	for v := range c.byVersion {
		names = append(names, v)
	}
	sort.Slice(names, func(i, j int) bool { return versionLess(names[i], names[j]) })
	rows := make([]VersionRow, 0, len(names))
	for _, v := range names {
		e := c.byVersion[v]
		share := 0.0
		if e.calls.prompt > 0 {
			share = round(float64(e.calls.cached)/float64(e.calls.prompt), 3)
		}
		rows = append(rows, VersionRow{
			Version: v, Sessions: e.sessions, FirstCallPromptTokens: spread(e.first),
			MainCalls: e.calls.calls, Prompt: e.calls.prompt, Cached: e.calls.cached,
			HitCalls: e.calls.hits, CachedShare: share,
			AfterMCPLoad: drawCell(&e.afterLoad, afterMCPLoad), WaitSec: dist(e.wait),
		})
	}
	return rows
}

// describeRe reads the commits-since-tag count of git describe output.
var describeRe = regexp.MustCompile(`^-(\d+)-g`)

// versionLess orders ByVersion: releases by their numbers, a tag before
// the builds after it and those by how many commits after it, then dev,
// other and unrecorded. Numbers compare as digit strings, so one too
// large for an int still has a place; equal places fall to the string.
func versionLess(a, b string) bool {
	ma, mb := releaseRe.FindStringSubmatch(a), releaseRe.FindStringSubmatch(b)
	ra, rb := versionRank(a, ma), versionRank(b, mb)
	if ra != rb {
		return ra < rb
	}
	if ma != nil {
		for i := 1; i <= 3; i++ {
			if c := numCompare(ma[i], mb[i]); c != 0 {
				return c < 0
			}
		}
		da, db := describeRe.FindStringSubmatch(ma[4]), describeRe.FindStringSubmatch(mb[4])
		switch {
		case da == nil && db != nil:
			return true
		case da != nil && db == nil:
			return false
		case da != nil:
			if c := numCompare(da[1], db[1]); c != 0 {
				return c < 0
			}
		}
	}
	return a < b
}

// versionRank places a version's kind: a release, dev, other, unrecorded.
func versionRank(v string, m []string) int {
	switch {
	case m != nil:
		return 0
	case v == "dev":
		return 1
	case v == Other:
		return 2
	}
	return 3
}

// numCompare compares two digit strings as numbers.
func numCompare(a, b string) int {
	a, b = strings.TrimLeft(a, "0"), strings.TrimLeft(b, "0")
	if len(a) != len(b) {
		if len(a) < len(b) {
			return -1
		}
		return 1
	}
	return strings.Compare(a, b)
}

func cell(m map[string]*cellSum, key string) *cellSum {
	c := m[key]
	if c == nil {
		c = &cellSum{}
		m[key] = c
	}
	return c
}

// table draws every bucket in order, an empty one with zeros.
func table(m map[string]*cellSum, order []string) []CallCell {
	out := make([]CallCell, 0, len(order))
	for _, name := range order {
		c := m[name]
		if c == nil {
			c = &cellSum{}
		}
		out = append(out, CallCell{
			Bucket: name, Calls: c.calls, Prompt: c.prompt, Cached: c.cached, HitCalls: c.hits,
			WaitSecHit: dist(c.hitWait), WaitSecMiss: dist(c.missWait),
		})
	}
	return out
}

// result draws MainCalls; nagent adds the tables only nagent's records
// can fill: by backend kind and by what changed since the call before.
func (c *callSums) result(nagent bool) MainCalls {
	sizes := make([]string, 0, len(sizeBuckets)+1)
	for _, b := range sizeBuckets {
		sizes = append(sizes, b.name)
	}
	sizes = append(sizes, sizeTop)
	gaps := make([]string, 0, len(gapBuckets)+1)
	for _, b := range gapBuckets {
		gaps = append(gaps, b.name)
	}
	gaps = append(gaps, gapTop)
	var byKind, byChange, unchangedByGap []CallCell
	if nagent {
		byKind = table(c.byKind, backendKindOrder)
		byChange = table(c.byChange, changeOrder)
		unchangedByGap = table(c.unchangedByGap, append(gaps[:len(gaps):len(gaps)], Unrecorded))
	}
	return MainCalls{
		ByBackendKind:         byKind,
		ByChange:              byChange,
		UnchangedByGap:        unchangedByGap,
		FirstCallPromptTokens: spread(c.first),
		AfterMCPLoad:          drawCell(&c.afterLoad, afterMCPLoad),
		Calls:                 c.calls,
		WaitSec:               dist(c.wait),
		WaitSecTotal:          round(c.waitTotal, 1),
		CallsWithRetry:        c.withRetry,
		RetrySecTotal:         round(c.retryTotal, 1),
		ByPromptSize:          table(c.bySize, sizes),
		AfterReset:            table(c.reset, resetOrder),
		ByIdle:                table(c.byIdle, gaps),
		ByPrefixAge:           table(c.byAge, gaps),
	}
}

// mainCallState is what one transcript carries from record to record for
// the per-call tables.
type mainCallState struct {
	// callStart is when the work before the next model call ended: the
	// last message, compaction, round-limit decision or usage record.
	callStart time.Time
	// prevMainStart and prevMainEnd bound the main call before; the
	// start is zero when that call's own start was not known.
	prevMainStart, prevMainEnd time.Time
	// reset names why the next main call's prompt is new; "" when it
	// repeats what the call before sent.
	reset string
	// retried holds, for each retry of the main call now in flight, when
	// the attempt after it began.
	retried []time.Time
	// recording: this session was started or resumed by a build that
	// writes a retry record.
	recording bool
	// loadDeclares: in the build now writing this session, a load
	// (mcp_advertise) changes the declarations. Unlike recording, it
	// follows the last writer: a resume by an older build brings the
	// old loads back.
	loadDeclares bool
	// writer is the version of the build now writing this session, as
	// Versions shows it; it follows the last writer like loadDeclares.
	writer string
	// wroteIn holds the versions that wrote a main call in the period.
	wroteIn map[string]bool
	// sawMain: the session has shown a main call, in the period or not.
	sawMain bool
	// sawComposition: likewise a prompt_composition record.
	sawComposition bool
	// loaded: MCP tools were loaded since the last main call; rebuilt:
	// something else rebuilt the prompt since then (or the session
	// started), so the next call is not one right after a load alone.
	loaded, rebuilt bool
	// main is the main use nagent assigned last: the header's, then each
	// model_switch record's (nagent v0.19.0).
	main mainUse
}

// mainUse is what decides whether main's cache survives an assignment
// change: the backend kind, the model and the destination.
type mainUse struct {
	known       bool
	kind, model string
	dest        []byte // compacted JSON; nil when not recorded
}

// mainOf finds the main use of an assignment.
func mainOf(uses []transcript.Use) mainUse {
	for _, u := range uses {
		if u.Purpose != "main" {
			continue
		}
		m := mainUse{known: true, kind: u.BackendKind, model: u.Model}
		// The bucket is where attachments go (main's only, nagent
		// Dest.Units); the cache follows the endpoint and the model. Keys
		// are sorted and values compacted by Marshal, so the same place
		// written another way compares equal.
		var d map[string]json.RawMessage
		if len(u.Dest) > 0 && json.Unmarshal(u.Dest, &d) == nil && d != nil {
			delete(d, "bucket")
			if b, err := json.Marshal(d); err == nil {
				m.dest = b
			}
		}
		return m
	}
	return mainUse{}
}

// mainMoved reports whether main went to another model or place. Either
// side unknown counts as moved. The destination is compared only when
// the assignment before records one: a header written by nagent v0.18.1
// or earlier has none (nagent's own AssignmentDiffers does the same).
func mainMoved(before, now mainUse) bool {
	if !before.known || !now.known || before.kind != now.kind || before.model != now.model {
		return true
	}
	return before.dest != nil && !bytes.Equal(before.dest, now.dest)
}

// moveStart marks t as the end of the work before the next model call.
// Whatever was in flight before it is over, so its retries are too: a
// main call that gave up after its last attempt wrote no usage record,
// and the next call must not inherit its retries.
func (s *sessionState) moveStart(t time.Time) {
	s.callStart, s.retried = t, s.retried[:0]
}

// track follows every record, in or out of the period, and counts the
// main calls and retries that are in it.
func (s *sessionState) track(r transcript.Record, counted bool) {
	switch r.Kind {
	case "message":
		s.moveStart(r.TS)
	case "compaction":
		s.reset = resetCompaction
		s.rebuilt = true
		s.moveStart(r.TS)
	case "round_intervention":
		// Written after the review and after the operator answered the
		// round-limit dialog: the model call starts here, not at the
		// message, or the dialog's wait would count as the model's.
		s.moveStart(r.TS)
	case "resumed":
		s.reset = resetResume
		s.rebuilt = true
		var d struct {
			Version string `json:"version"`
		}
		if json.Unmarshal(r.Data, &d) == nil {
			if recordsRetries(s.a.name, d.Version) {
				s.recording = true
			}
			s.loadDeclares = loadDeclares(s.a.name, d.Version)
			s.writer = version(d.Version)
		}
	case "clear":
		s.reset = resetClear
		s.rebuilt = true
	case "model_switch":
		// Only the cause and the uses are read, and of each use's
		// destination (projects, buckets, origins) only whether it is the
		// same place: the model settings file is never read.
		// A resume on another model writes cause "resume" beside its
		// resumed record, which already counts the call as after a resume.
		var d struct {
			Cause string           `json:"cause"`
			Uses  []transcript.Use `json:"uses"`
		}
		if json.Unmarshal(r.Data, &d) != nil {
			if counted {
				s.a.rt.Anomalies.UnreadableLines++
			}
			return
		}
		before, now := s.main, mainOf(d.Uses)
		s.main = now
		if d.Cause != "switch" {
			return
		}
		// A switch rebuilds the tools and the system prompt whatever it
		// changed. Only a change of main's model or destination leaves the
		// cache behind; a switch that changed another use only is a
		// rebuild like a reload.
		s.rebuilt = true
		if !mainMoved(before, now) {
			s.declared()
			return
		}
		// A reason already waiting — the session's start, a compaction, a
		// resume, a clear — keeps the call: it misses for that reason
		// anyway. It outranks a declaration change, as those do.
		if s.reset == "" || s.reset == resetDeclared {
			s.reset = resetModelSwitch
		}
	case "mcp_advertise":
		s.loaded = true
		if s.loadDeclares {
			s.declared()
		}
	case "mcp_reload", "skills_reload":
		s.rebuilt = true
		s.declared()
	case "added_directories":
		// The record is also written at start and after /clear, where it
		// changes nothing; a directory granted mid-session rebuilds the
		// system prompt, and only that one carries "granted".
		var d map[string]json.RawMessage
		if json.Unmarshal(r.Data, &d) == nil {
			if _, ok := d["granted"]; ok {
				s.rebuilt = true
				s.declared()
			}
		}
	case "prompt_composition":
		var d promptComposition
		if json.Unmarshal(r.Data, &d) != nil {
			if counted {
				s.a.rt.Anomalies.UnreadableLines++
			}
			return
		}
		// The session's first prefix: the first record of its kind, with
		// no main call before it. Both marks move outside the period too.
		first := !s.sawMain && !s.sawComposition
		s.sawComposition = true
		if counted {
			s.a.composition(d, first)
		}
	case "model_retry":
		var d struct {
			Model   string  `json:"model"`
			Source  *string `json:"source"`
			Cause   string  `json:"cause"`
			DelayMS int     `json:"delay_ms"`
		}
		if json.Unmarshal(r.Data, &d) != nil {
			if counted {
				s.a.rt.Anomalies.UnreadableLines++
			}
			return
		}
		// A session that holds a retry record could record one, whatever
		// its version says: a build between two tags cannot be placed.
		s.recording = true
		delay := time.Duration(max(d.DelayMS, 0)) * time.Millisecond
		src := Unrecorded
		if d.Source != nil {
			src = closedSet(*d.Source, tokenSources)
		}
		if src == "main" {
			s.retried = append(s.retried, r.TS.Add(delay))
		}
		if counted {
			rt := &s.a.rt
			rt.Retries.Count++
			rt.Retries.ByCause[closedSet(d.Cause, retryCauses)]++
			rt.Retries.BySource[src]++
			rt.Retries.ByModel[closed(d.Model, modelRe)]++
			s.a.calls.backoffSec += delay.Seconds()
		}
	case "usage":
		// The same decode as record's: a record that does not decode there
		// is an unreadable line and no call, here too.
		var u usageRecord
		if json.Unmarshal(r.Data, &u) != nil {
			return // the usage case of record counts it as unreadable
		}
		if !isMain(u.Source) {
			// Automatic titling runs beside the loop and can end while the
			// next main call is in flight: it ended no work that call
			// waited for.
			if u.Source == nil || *u.Source != sourceSessionTitle {
				s.moveStart(r.TS) // another model call ended here
			}
			return
		}
		if counted {
			s.mainCall(r.TS, closedSet(u.BackendKind, backendKinds), u)
		}
		s.sawMain, s.loaded, s.rebuilt = true, false, false
		s.prevMainStart, s.prevMainEnd, s.reset = s.callStart, r.TS, ""
		s.moveStart(r.TS)
	}
}

// declared notes that the tool declarations or the system prompt
// changed. A stronger reason already waiting says more than this one.
func (s *sessionState) declared() {
	if s.reset == "" {
		s.reset = resetDeclared
	}
}

// mainCall counts one main-loop call whose usage record u was written at ts.
func (s *sessionState) mainCall(ts time.Time, kind string, u usageRecord) {
	prompt, cached := u.Prompt, u.Cached
	c := &s.a.calls
	c.calls++
	timed := !s.callStart.IsZero()
	wait := 0.0
	if timed {
		wait = max(ts.Sub(s.callStart).Seconds(), 0)
		c.wait = append(c.wait, wait)
		c.waitTotal += wait
	}
	// The attempt that answered began when the last retry's backoff ran
	// out; everything before that was refused attempts and waiting.
	var resumed time.Time
	for _, t := range s.retried {
		if t.After(resumed) {
			resumed = t
		}
	}
	if !resumed.IsZero() {
		c.withRetry++
		if timed {
			c.retryTotal += min(max(resumed.Sub(s.callStart).Seconds(), 0), wait)
		}
	}

	hit := prompt > 0 && cached*2 >= prompt
	cell(c.bySize, sizeBucket(prompt)).add(prompt, cached, hit, timed, wait)
	cell(c.byKind, kind).add(prompt, cached, hit, timed, wait)
	change := changeRow(text(u.Prefix), text(u.History), text(u.HistoryCause))
	cell(c.byChange, change).add(prompt, cached, hit, timed, wait)
	if change == changeNone {
		// The gap is nagent's own measure, from the return of the main
		// call before to the sending of this one; ByIdle is this tool's
		// reading of the same from the records' timestamps.
		gap := Unrecorded
		if sec, ok := millis(u.SincePrevMS); ok {
			gap = gapBucket(sec)
		}
		cell(c.unchangedByGap, gap).add(prompt, cached, hit, timed, wait)
	}

	first := !s.sawMain
	afterLoad := s.loaded && !s.rebuilt
	if first {
		c.first = append(c.first, float64(prompt))
	}
	if afterLoad {
		c.afterLoad.add(prompt, cached, hit, timed, wait)
	}
	v := c.version(s.writer)
	if s.wroteIn == nil {
		s.wroteIn = map[string]bool{}
	}
	s.wroteIn[s.writer] = true
	v.calls.add(prompt, cached, hit, timed, wait)
	if timed {
		v.wait = append(v.wait, wait)
	}
	if first {
		v.first = append(v.first, float64(prompt))
	}
	if afterLoad {
		v.afterLoad.add(prompt, cached, hit, timed, wait)
	}
	switch {
	case s.reset != "":
		cell(c.reset, s.reset).add(prompt, cached, hit, timed, wait)
	case timed && !s.prevMainEnd.IsZero():
		idle := max(s.callStart.Sub(s.prevMainEnd).Seconds(), 0)
		cell(c.byIdle, gapBucket(idle)).add(prompt, cached, hit, timed, wait)
		if !s.prevMainStart.IsZero() {
			age := max(s.callStart.Sub(s.prevMainStart).Seconds(), 0)
			cell(c.byAge, gapBucket(age)).add(prompt, cached, hit, timed, wait)
		}
	}
}
