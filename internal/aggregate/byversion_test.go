package aggregate

import (
	"encoding/json"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/nlink-jp/agent-report/internal/transcript"
)

// Tests for RFP addendum A (design-addendum-a §2.7): the first call's
// input, the call right after a load, and the main calls by version.

// turn appends one operator turn answered by one main call at at+1.
func turn(b *builder, at float64, prompt, cached int) *builder {
	return b.add(at, "message", user("go")).
		add(at+1, "usage", usage("main", mainModel, prompt, cached)).
		add(at+1, "message", answer())
}

// recordRaw is a record whose data is given as raw JSON, at seconds after t0.
func recordRaw(at float64, kind, data string) transcript.Record {
	return transcript.Record{TS: t0.Add(time.Duration(at * float64(time.Second))), Kind: kind, Data: json.RawMessage(data)}
}

func runAs(runtime string, opts Options, bs ...*builder) Runtime {
	a := New(runtime, opts)
	for _, b := range bs {
		a.Add(b.f)
	}
	return a.Result()
}

func TestFirstCallIsTheSessionsFirstMainCall(t *testing.T) {
	s := newSession("v0.8.0", mainModel).
		add(0, "message", user("go")).
		add(1, "usage", usage("risk", sideModel, 99_000, 0)). // another use first
		add(2, "usage", usage("main", mainModel, 100_000, 0)).
		add(2, "message", answer())
	s = turn(s, 10, 120_000, 100_000)
	mc := runAs("nagent", Options{}, s).MainCalls
	if f := mc.FirstCallPromptTokens; f.N != 1 || f.P50 != 100_000 {
		t.Errorf("first call = %+v; want the one main call of 100000", f)
	}
}

// The first call counts when it is in the period, wherever the header is;
// a first call before the period lets no later call stand in for it.
func TestFirstCallAtThePeriodsEdge(t *testing.T) {
	since := t0.Add(50 * time.Second)
	inside := turn(newSession("v0.8.0", mainModel), 60, 100_000, 0) // header at t0, before since
	before := turn(turn(newSession("v0.8.0", mainModel), 0, 90_000, 0), 100, 110_000, 0)
	mc := runAs("nagent", Options{Since: since}, inside, before).MainCalls
	if f := mc.FirstCallPromptTokens; f.N != 1 || f.P50 != 100_000 {
		t.Errorf("first call = %+v; want only the session whose first main call is in the period", f)
	}
}

// Ranks follow dist: the ⌈p·n⌉-th smallest.
func TestSpreadRanks(t *testing.T) {
	v := []float64{10, 1, 9, 2, 8, 3, 7, 4, 6, 5}
	got := spread(v)
	if got != (Spread{N: 10, P10: 1, P50: 5, P90: 9, Max: 10}) {
		t.Errorf("spread = %+v", got)
	}
	d := dist(v)
	if got.P50 != d.P50 || got.P90 != d.P90 || got.Max != d.Max || got.N != d.N {
		t.Errorf("spread %+v disagrees with dist %+v", got, d)
	}
	if spread(nil) != (Spread{}) {
		t.Error("an empty spread is not zero")
	}
}

// loadThen builds a session: one call, then what comes between it and the
// next main call, then that call (prompt 50000, cached 45000).
func loadThen(version string, between func(*builder) *builder) *builder {
	s := turn(newSession(version, mainModel), 0, 50_000, 0)
	s = between(s)
	return s.add(20, "message", user("again")).
		add(21, "usage", usage("main", mainModel, 50_000, 45_000)).
		add(21, "message", answer())
}

func load(b *builder, at float64) *builder {
	return b.add(at, "mcp_advertise", map[string]any{"servers": []string{"whois"}})
}

func TestAfterMCPLoad(t *testing.T) {
	for _, c := range []struct {
		name    string
		between func(*builder) *builder
		want    int
	}{
		{"a load", func(b *builder) *builder { return load(b, 5) }, 1},
		{"nothing", func(b *builder) *builder { return b }, 0},
		{"a load and a resume", func(b *builder) *builder {
			return load(b.add(4, "resumed", map[string]any{"version": "v0.8.0"}), 5)
		}, 0},
		{"a load and a compaction", func(b *builder) *builder { return load(b, 5).add(6, "compaction", map[string]any{}) }, 0},
		{"a load and a clear", func(b *builder) *builder { return load(b, 5).add(6, "clear", map[string]any{}) }, 0},
		{"a load and an MCP reload", func(b *builder) *builder { return load(b, 5).add(6, "mcp_reload", map[string]any{}) }, 0},
		{"a load and a skills reload", func(b *builder) *builder { return load(b, 5).add(6, "skills_reload", map[string]any{}) }, 0},
		{"a load and a directory grant", func(b *builder) *builder {
			return load(b, 5).add(6, "added_directories", map[string]any{"granted": []string{"x"}})
		}, 0},
		{"a load and added_directories without granted", func(b *builder) *builder {
			return load(b, 5).add(6, "added_directories", map[string]any{"directories": []string{"x"}})
		}, 1},
		{"a load, then a risk call", func(b *builder) *builder {
			return load(b, 5).add(6, "usage", usage("risk", sideModel, 1000, 0))
		}, 1},
	} {
		mc := runAs("nagent", Options{}, loadThen("v0.8.0", c.between)).MainCalls
		if got := mc.AfterMCPLoad; got.Calls != c.want || got.Bucket != afterMCPLoad {
			t.Errorf("%s: after_mcp_load = %+v; want %d calls", c.name, got, c.want)
		}
		if c.want == 1 && (mc.AfterMCPLoad.Prompt != 50_000 || mc.AfterMCPLoad.Cached != 45_000 || mc.AfterMCPLoad.HitCalls != 1) {
			t.Errorf("%s: after_mcp_load = %+v", c.name, mc.AfterMCPLoad)
		}
	}
}

// Only the call right after the load; and a load right after the start
// does not make the first call one.
func TestAfterMCPLoadIsOnlyTheNextCall(t *testing.T) {
	s := load(newSession("v0.8.0", mainModel), 0)
	s = turn(turn(load(turn(s, 1, 10_000, 0), 5), 10, 20_000, 0), 20, 30_000, 0)
	mc := runAs("nagent", Options{}, s).MainCalls
	if mc.AfterMCPLoad.Calls != 1 || mc.AfterMCPLoad.Prompt != 20_000 {
		t.Errorf("after_mcp_load = %+v; want the 20000 call alone", mc.AfterMCPLoad)
	}
}

// A load before the period, followed by a main call before the period,
// is spent there: the marks are lowered outside the period too.
func TestAfterMCPLoadMarksClearOutsideThePeriod(t *testing.T) {
	s := turn(load(turn(newSession("v0.8.0", mainModel), 0, 10_000, 0), 5), 10, 20_000, 0)
	s = turn(s, 100, 30_000, 0)
	mc := runAs("nagent", Options{Since: t0.Add(50 * time.Second)}, s).MainCalls
	if mc.Calls != 1 || mc.AfterMCPLoad.Calls != 0 {
		t.Errorf("calls %d, after_mcp_load %+v; want 1 and none", mc.Calls, mc.AfterMCPLoad)
	}
}

// The same call is after_mcp_load in every version; whether it is also a
// reset follows the version, as before.
func TestAfterMCPLoadAcrossVersions(t *testing.T) {
	for _, c := range []struct{ runtime, version string }{
		{"nagent", "v0.7.3"}, {"nagent", "v0.8.0"}, {"gem-agent", "v0.101.0"},
	} {
		mc := runAs(c.runtime, Options{}, loadThen(c.version, func(b *builder) *builder { return load(b, 5) })).MainCalls
		declares := loadDeclares(c.runtime, c.version)
		reset := row(t, mc.AfterReset, resetDeclared).Calls == 1
		if mc.AfterMCPLoad.Calls != 1 || reset != declares || total(mc.ByIdle) != boolInt(!declares) {
			t.Errorf("%s %s: after_mcp_load %d, declared reset %v, by_idle %d", c.runtime, c.version,
				mc.AfterMCPLoad.Calls, reset, total(mc.ByIdle))
		}
	}
}

func TestByVersionOnlyWhenAsked(t *testing.T) {
	s := turn(newSession("v0.8.0", mainModel), 0, 10_000, 0)
	if rt := runAs("nagent", Options{}, s); rt.ByVersion != nil {
		t.Errorf("by_version without the option = %+v", rt.ByVersion)
	}
	if rt := runAs("nagent", Options{ByVersion: true}); rt.ByVersion == nil || len(rt.ByVersion) != 0 {
		t.Errorf("by_version with no sessions = %#v; want an empty list", rt.ByVersion)
	}
}

func byName(t *testing.T, rows []VersionRow, v string) VersionRow {
	t.Helper()
	for _, r := range rows {
		if r.Version == v {
			return r
		}
	}
	t.Fatalf("no row %q in %+v", v, rows)
	return VersionRow{}
}

// Calls go under the version writing the session; a resumed session counts
// under each version; the first call under its writer.
func TestByVersionFollowsTheWriter(t *testing.T) {
	a := turn(newSession("v0.7.3", mainModel), 0, 100_000, 0)
	a = turn(a.add(5, "resumed", map[string]any{"version": "v0.8.0"}), 10, 60_000, 50_000)
	a = turn(a, 20, 70_000, 60_000)
	// Resumed by v0.8.0 before its first main call.
	b := newSession("v0.7.3", mainModel).add(1, "resumed", map[string]any{"version": "v0.8.0"})
	b = turn(b, 2, 90_000, 0)

	rows := runAs("nagent", Options{ByVersion: true}, a, b).ByVersion
	old, now := byName(t, rows, "v0.7.3"), byName(t, rows, "v0.8.0")
	if old.Sessions != 1 || old.MainCalls != 1 || old.FirstCallPromptTokens.N != 1 || old.FirstCallPromptTokens.P50 != 100_000 {
		t.Errorf("v0.7.3 = %+v", old)
	}
	if now.Sessions != 2 || now.MainCalls != 3 || now.FirstCallPromptTokens.N != 1 || now.FirstCallPromptTokens.P50 != 90_000 ||
		now.Prompt != 220_000 || now.Cached != 110_000 || now.HitCalls != 2 || now.CachedShare != 0.5 || now.WaitSec.N != 3 {
		t.Errorf("v0.8.0 = %+v", now)
	}
	total := 0
	for _, r := range rows {
		total += r.MainCalls
	}
	if mc := runAs("nagent", Options{ByVersion: true}, a, b).MainCalls; total != mc.Calls {
		t.Errorf("rows add up to %d calls, main_calls has %d", total, mc.Calls)
	}
}

// A version that wrote main calls only before the period has no row: a
// row's sessions are those whose calls by that version are in the period.
func TestByVersionCountsOnlyCallsInThePeriod(t *testing.T) {
	s := turn(newSession("v0.7.3", mainModel), 0, 10_000, 0)
	s = turn(s.add(60, "resumed", map[string]any{"version": "v0.8.0"}), 70, 20_000, 0)
	rows := runAs("nagent", Options{ByVersion: true, Since: t0.Add(50 * time.Second)}, s).ByVersion
	if len(rows) != 1 || rows[0].Version != "v0.8.0" || rows[0].Sessions != 1 || rows[0].MainCalls != 1 {
		t.Errorf("rows = %+v; want v0.8.0 alone", rows)
	}
}

// A call with no known start has no wait, in its row as overall.
func TestByVersionWaitLeavesOutUntimedCalls(t *testing.T) {
	s := newSession("v0.8.0", mainModel).add(1, "usage", usage("main", mainModel, 10_000, 0))
	s = turn(s, 10, 20_000, 0)
	rt := runAs("nagent", Options{ByVersion: true}, s)
	if r := rt.ByVersion[0]; r.MainCalls != 2 || r.WaitSec.N != 1 || r.WaitSec.N != rt.MainCalls.WaitSec.N {
		t.Errorf("row %+v, overall wait %+v; want one timed call in both", r, rt.MainCalls.WaitSec)
	}
}

// A resume with no version is unrecorded; one whose JSON is broken keeps
// the version before it, as loadDeclares does.
func TestByVersionOnAnUnreadableResume(t *testing.T) {
	a := turn(newSession("v0.8.0", mainModel).add(1, "resumed", map[string]any{}), 2, 10_000, 0)
	b := newSession("v0.8.0", mainModel)
	b.f.Records = append(b.f.Records, recordRaw(1, "resumed", `"not an object"`))
	b = turn(b, 2, 20_000, 0)
	rows := runAs("nagent", Options{ByVersion: true}, a, b).ByVersion
	if r := byName(t, rows, Unrecorded); r.MainCalls != 1 || r.Prompt != 10_000 {
		t.Errorf("unrecorded = %+v", r)
	}
	if r := byName(t, rows, "v0.8.0"); r.MainCalls != 1 || r.Prompt != 20_000 {
		t.Errorf("v0.8.0 = %+v", r)
	}
}

// Version strings are shown only in a version's shape.
func TestByVersionStrings(t *testing.T) {
	var bs []*builder
	for _, v := range []string{"v0.8.0-3-gabcdef1", "dev", "2e89134-dirty", "v0.8.0\nZQX", "/Users/ZQX/v0.8.0", ""} {
		bs = append(bs, turn(newSession(v, mainModel), 0, 10_000, 0))
	}
	rows := runAs("nagent", Options{ByVersion: true}, bs...).ByVersion
	var got []string
	for _, r := range rows {
		got = append(got, r.Version)
		if strings.Contains(r.Version, "ZQX") {
			t.Errorf("free text reached a row: %q", r.Version)
		}
	}
	want := []string{"v0.8.0-3-gabcdef1", "dev", Other, Unrecorded}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Errorf("rows = %v; want %v", got, want)
	}
	if byName(t, rows, "dev").Sessions != 2 || byName(t, rows, Other).Sessions != 2 {
		t.Errorf("rows = %+v", rows)
	}
}

func TestVersionOrder(t *testing.T) {
	want := []string{
		"0.7.9", "v0.8.0", "v0.8.0-dirty", "v0.8.0-9-gaaaaaaa", "v0.8.0-10-gaaaaaaa",
		"v0.10.0", "v0.99999999999999999999.0", "v1.0.0", "dev", Other, Unrecorded,
	}
	got := append([]string(nil), want...)
	for i := range got { // reverse, then sort back
		j := len(got) - 1 - i
		if i < j {
			got[i], got[j] = got[j], got[i]
		}
	}
	sort.Slice(got, func(i, j int) bool { return versionLess(got[i], got[j]) })
	if strings.Join(got, " ") != strings.Join(want, " ") {
		t.Errorf("order = %v\nwant    %v", got, want)
	}
}
