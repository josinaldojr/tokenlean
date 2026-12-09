package audit

import (
	"fmt"
	"testing"
)

// Many entries with identical weights force the tie-break paths; Go's map iteration is random,
// so any missing tie-break shows up as a differing report across runs.
func tiedReport() *Report {
	r := New()
	for i := 0; i < 40; i++ {
		r.Tools[fmt.Sprintf("Tool%02d", i)] = &ToolStat{Calls: 3, Tokens: 100}
		r.Cmds[fmt.Sprintf("go test ./pkg%02d", i)] = &CmdStat{Runs: 2, Tokens: 50, Saved: 40}
	}
	r.Sessions, r.Totals.Turns, r.ResultTokens = 1, 10, 5000
	return r
}

func TestFormatDeterministicWithTies(t *testing.T) {
	first := Format(tiedReport())
	for i := 0; i < 60; i++ {
		if got := Format(tiedReport()); got != first {
			t.Fatalf("Format differs on run %d:\n%s\n---\n%s", i, first, got)
		}
	}
}
