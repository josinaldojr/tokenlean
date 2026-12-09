// Package filter compresses command output before it reaches the LLM context.
package filter

import (
	"fmt"
	"regexp"
	"strings"
)

var ansi = regexp.MustCompile(`\x1b\[[0-9;?]*[ -/]*[@-~]`)

// Result is the compacted output plus whether anything was dropped.
type Result struct {
	Text      string
	Truncated bool
}

// Rewrite adjusts args of well-known commands so they emit less output at the source.
func Rewrite(args []string) []string {
	if len(args) < 2 || args[0] != "git" {
		return rewriteTools(args)
	}
	has := func(f ...string) bool {
		for _, a := range args[2:] {
			for _, x := range f {
				if a == x || strings.HasPrefix(a, x+"=") {
					return true
				}
			}
		}
		return false
	}
	switch args[1] {
	case "status":
		if len(args) == 2 {
			return []string{"git", "status", "-sb"}
		}
	case "log":
		if !has("-n", "--oneline", "--pretty", "--format", "-p", "--stat") {
			return append([]string{"git", "log", "--oneline", "-n", "20"}, args[2:]...)
		}
	}
	return args
}

// Apply picks a filter by command and returns compact output.
func Apply(args []string, raw string, exit int) Result {
	s := Clean(raw)
	switch {
	case len(args) >= 2 && args[0] == "git" && args[1] == "diff":
		s = dropLines(s, func(l string) bool { return strings.HasPrefix(l, "index ") })
		return cap(s, 150, 0)
	case isTest(args):
		return testOutput(s, exit)
	}
	if r, ok := dockerOutput(args, s, exit); ok {
		return r
	}
	// Content sniffing: also catches `npm run build` / `npm run lint` wrappers.
	switch {
	case tool(args) == "tsc" || looksTSC(s):
		return tscOutput(s)
	case tool(args) == "eslint" || looksESLint(s):
		if looksESLint(s) {
			return eslintOutput(s)
		}
	}
	if c, ok := collapseSimilar(s); ok {
		r := cap(c, 40, 40)
		r.Truncated = true
		return r
	}
	return cap(s, 40, 40)
}

// Clean strips ANSI, trailing spaces, repeated blank lines and collapses consecutive duplicate lines.
func Clean(s string) string {
	s = strings.ReplaceAll(ansi.ReplaceAllString(s, ""), "\r\n", "\n")
	var out []string
	prev, n := "", 0
	flush := func() {
		if n > 1 {
			out[len(out)-1] = fmt.Sprintf("%s (x%d)", prev, n)
		}
	}
	for _, l := range strings.Split(s, "\n") {
		l = strings.TrimRight(l, " \t\r")
		if l == "" && len(out) > 0 && out[len(out)-1] == "" {
			continue
		}
		if l != "" && len(out) > 0 && l == prev {
			n++
			continue
		}
		flush()
		out = append(out, l)
		prev, n = l, 1
	}
	flush()
	return strings.TrimSpace(strings.Join(out, "\n"))
}

func dropLines(s string, f func(string) bool) string {
	var out []string
	for _, l := range strings.Split(s, "\n") {
		if !f(l) {
			out = append(out, l)
		}
	}
	return strings.Join(out, "\n")
}

// cap keeps head+tail lines. tail==0 means keep only the first head lines.
func cap(s string, head, tail int) Result {
	lines := strings.Split(s, "\n")
	if len(lines) <= head+tail+1 {
		return Result{Text: s}
	}
	dropped := len(lines) - head - tail
	parts := append([]string{}, lines[:head]...)
	parts = append(parts, fmt.Sprintf("… [%d lines omitted]", dropped))
	if tail > 0 {
		parts = append(parts, lines[len(lines)-tail:]...)
	}
	return Result{Text: strings.Join(parts, "\n"), Truncated: true}
}

func isTest(a []string) bool {
	if len(a) == 0 {
		return false
	}
	j := strings.Join(a, " ")
	for _, p := range []string{"go test", "npm test", "npm run test", "pnpm test", "yarn test", "pytest", "cargo test", "dotnet test", "jest", "vitest", "python -m pytest"} {
		if strings.HasPrefix(j, p) {
			return true
		}
	}
	return false
}

var errLine = regexp.MustCompile(`(?i)(fail|error|panic|exception|assert|expected|✕|✗|traceback|--- fail)`)

// / summaryLine matches per-package / per-run result lines of common test runners.
var summaryLine = regexp.MustCompile(`(?i)^(ok\s|fail\s|fail$|pass$|\?\s|panic:|test result:|tests?:|test files|test suites?:|ran \d+ test|=+ .*(passed|failed|error)|\d+ (passed|failed)|.*\b\d+ (passed|failed)\b|--- fail)`)

// testOutput: success → summary lines only; failure → error lines with their message block, plus the tail.
func testOutput(s string, exit int) Result {
	lines := strings.Split(s, "\n")
	if exit == 0 {
		if len(lines) <= 12 {
			return Result{Text: s}
		}
		var keep, oks []string
		for _, l := range lines {
			if !summaryLine.MatchString(strings.TrimSpace(l)) {
				continue
			}
			if strings.HasPrefix(l, "ok ") || strings.HasPrefix(l, "ok\t") {
				oks = append(oks, l)
				continue
			}
			keep = append(keep, l)
		}
		if len(oks) > 6 { // many passing packages: the count is what matters
			keep = append([]string{fmt.Sprintf("ok  %d packages passed (%s … %s)", len(oks), field1(oks[0]), field1(oks[len(oks)-1]))}, keep...)
		} else {
			keep = append(oks, keep...)
		}
		if len(keep) == 0 {
			keep = lines[len(lines)-8:]
		} else if last := lines[len(lines)-1]; last != "" && last != keep[len(keep)-1] {
			keep = append(keep, last)
		}
		if len(keep) > 40 {
			keep = keep[len(keep)-40:]
		}
		return Result{Text: strings.Join(keep, "\n") + fmt.Sprintf("\n… [passed; %d lines omitted]", len(lines)-len(keep)), Truncated: true}
	}
	indented := func(l string) bool { return strings.HasPrefix(l, " ") || strings.HasPrefix(l, "\t") }
	marked := make([]bool, len(lines))
	for i, l := range lines {
		if !errLine.MatchString(l) {
			continue
		}
		marked[i] = true
		// the message block may precede (go test -v) or follow (go test, pytest) the marker line
		for j, n := i-1, 0; j >= 0 && n < 6 && indented(lines[j]) && strings.TrimSpace(lines[j]) != ""; j, n = j-1, n+1 {
			marked[j] = true
		}
		for j, n := i+1, 0; j < len(lines) && n < 6 && indented(lines[j]) && strings.TrimSpace(lines[j]) != ""; j, n = j+1, n+1 {
			marked[j] = true
		}
	}
	var keep []string
	for i, l := range lines {
		if marked[i] {
			keep = append(keep, l)
		}
	}
	keep = append(keep, "--- tail ---")
	t := 10
	if len(lines) < t {
		t = len(lines)
	}
	keep = append(keep, lines[len(lines)-t:]...)
	r := cap(Clean(strings.Join(keep, "\n")), 60, 0)
	r.Truncated = r.Truncated || len(keep) < len(lines)
	return r
}

// IsSimple reports whether cmd is a single command without shell operators,
// i.e. safe to run through `tl run` as plain argv.
func IsSimple(cmd string) bool {
	return strings.TrimSpace(cmd) != "" && !strings.ContainsAny(cmd, "|&;<>$`()\n\"'")
}

// digitRun normalises numbers so that "pkg-1" and "pkg-2" look alike.
var digitRun = regexp.MustCompile(`[0-9]+`)

// collapseSimilar folds runs (>=5) of lines that differ only by numbers into the first two,
// a "×N similar" marker and the last one, so boundaries stay visible.
// noisyLine limits collapsing to log-style noise; data rows that merely differ by numbers are never folded.
var noisyLine = regexp.MustCompile(`(?i)^\s*(npm (warn|http|notice)|warn(ing)?\b|debug\b|info\b|downloading|fetching|fetched|resolving|progress)`)

func collapseSimilar(s string) (string, bool) {
	lines := strings.Split(s, "\n")
	var out []string
	changed := false
	for i := 0; i < len(lines); {
		key := digitRun.ReplaceAllString(lines[i], "#")
		j := i + 1
		for j < len(lines) && strings.TrimSpace(lines[i]) != "" && digitRun.ReplaceAllString(lines[j], "#") == key {
			j++
		}
		if n := j - i; n >= 5 && noisyLine.MatchString(lines[i]) && len(strings.Join(strings.Fields(strings.ReplaceAll(key, "#", "")), "")) >= 12 {
			out = append(out, lines[i], lines[i+1], fmt.Sprintf("… [%d similar lines]", n-3), lines[j-1])
			changed = true
		} else {
			out = append(out, lines[i:j]...)
		}
		i = j
	}
	return strings.Join(out, "\n"), changed
}

func field1(l string) string {
	if f := strings.Fields(l); len(f) > 1 {
		return f[1]
	}
	return ""
}
