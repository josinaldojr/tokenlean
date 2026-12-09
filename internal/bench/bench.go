// Package bench measures raw vs lean token cost on deterministic, synthetic workloads
// and verifies that critical information survives compression (retention).
package bench

import (
	"fmt"
	"sort"
	"strings"

	"github.com/josinaldojr/tokenlean/internal/filter"
	"github.com/josinaldojr/tokenlean/internal/outline"
	"github.com/josinaldojr/tokenlean/internal/store"
)

// Scenario is one workload: what an agent would see raw, and what must survive.
type Scenario struct {
	Name      string
	Kind      string   // "command" or "read"
	Cmd       []string // command scenarios
	Raw       string   // raw command output
	Exit      int
	Must      []string // substrings that must be present in the lean output
	MustNot   []string // substrings that must be absent (noise)
	MinSaving float64  // required token saving, 0..1
	// read scenarios
	File   string
	Source string
	Symbol string
	Body   []string // lines of the wanted symbol that must be in the lean read
}

// Result is the measured outcome of one scenario.
type Result struct {
	Name      string
	Kind      string
	RawTokens int
	Tokens    int // lean tokens
	Saving    float64
	Kept      int
	Total     int
	Missing   []string
	Noise     []string
	MinSaving float64
	Lean      string
}

// Retention is the share of critical items that survived (1 when none are required).
func (r Result) Retention() float64 {
	if r.Total == 0 {
		return 1
	}
	return float64(r.Kept) / float64(r.Total)
}

// OK reports whether the scenario met its saving threshold with full retention and no noise.
func (r Result) OK() bool {
	return len(r.Missing) == 0 && len(r.Noise) == 0 && r.Saving >= r.MinSaving && r.Tokens <= r.RawTokens+20
}

// Run executes one scenario.
func Run(sc Scenario) Result {
	res := Result{Name: sc.Name, Kind: sc.Kind, MinSaving: sc.MinSaving}
	var lean string
	switch sc.Kind {
	case "read":
		lean = leanRead(sc)
		res.RawTokens = store.Tokens(sc.Source)
		for _, b := range sc.Body {
			res.Total++
			if strings.Contains(lean, b) {
				res.Kept++
			} else {
				res.Missing = append(res.Missing, b)
			}
		}
	default:
		res.RawTokens = store.Tokens(sc.Raw)
		lean = filter.Apply(sc.Cmd, sc.Raw, sc.Exit).Text
		for _, m := range sc.Must {
			res.Total++
			if strings.Contains(lean, m) {
				res.Kept++
			} else {
				res.Missing = append(res.Missing, m)
			}
		}
		for _, m := range sc.MustNot {
			if strings.Contains(lean, m) {
				res.Noise = append(res.Noise, m)
			}
		}
	}
	res.Lean = lean
	res.Tokens = store.Tokens(lean)
	if res.RawTokens > 0 {
		res.Saving = 1 - float64(res.Tokens)/float64(res.RawTokens)
	}
	return res
}

// leanRead simulates the lean workflow: outline first, then only the wanted symbol.
func leanRead(sc Scenario) string {
	syms, ok := outline.Parse(sc.File, []byte(sc.Source))
	if !ok {
		return sc.Source
	}
	total := len(strings.Split(sc.Source, "\n"))
	var b strings.Builder
	b.WriteString(outline.Render(sc.File, syms, total))
	for _, s := range outline.Find(syms, sc.Symbol) {
		lines := strings.Split(sc.Source, "\n")
		end := s.End
		if end > len(lines) {
			end = len(lines)
		}
		b.WriteString(strings.Join(lines[s.Start-1:end], "\n"))
		b.WriteString("\n")
	}
	return b.String()
}

// RunAll runs every scenario in a stable order.
func RunAll() []Result {
	scs := Scenarios()
	sort.SliceStable(scs, func(i, j int) bool { return scs[i].Name < scs[j].Name })
	out := make([]Result, 0, len(scs))
	for _, sc := range scs {
		out = append(out, Run(sc))
	}
	return out
}

// Totals aggregates results.
type Totals struct {
	Raw, Lean       int
	Saving          float64
	Kept, Critical  int
	Scenarios, Pass int
}

// Sum aggregates a result set.
func Sum(rs []Result) Totals {
	var t Totals
	for _, r := range rs {
		t.Raw += r.RawTokens
		t.Lean += r.Tokens
		t.Kept += r.Kept
		t.Critical += r.Total
		t.Scenarios++
		if r.OK() {
			t.Pass++
		}
	}
	if t.Raw > 0 {
		t.Saving = 1 - float64(t.Lean)/float64(t.Raw)
	}
	return t
}

// Format renders a table plus totals.
func Format(rs []Result) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%-26s %-8s %8s %8s %7s %9s  %s\n", "scenario", "kind", "raw tok", "lean tok", "saved", "retained", "status")
	for _, r := range rs {
		st := "ok"
		if !r.OK() {
			st = "FAIL"
		}
		fmt.Fprintf(&b, "%-26s %-8s %8d %8d %6.1f%% %5d/%-3d  %s\n", r.Name, r.Kind, r.RawTokens, r.Tokens, r.Saving*100, r.Kept, r.Total, st)
		for _, m := range r.Missing {
			fmt.Fprintf(&b, "    missing: %q\n", m)
		}
		for _, m := range r.Noise {
			fmt.Fprintf(&b, "    noise kept: %q\n", m)
		}
	}
	t := Sum(rs)
	fmt.Fprintf(&b, "%s\n", strings.Repeat("-", 78))
	fmt.Fprintf(&b, "%-26s %-8s %8d %8d %6.1f%% %5d/%-3d  %d/%d scenarios ok\n", "TOTAL", "", t.Raw, t.Lean, t.Saving*100, t.Kept, t.Critical, t.Pass, t.Scenarios)
	return b.String()
}
