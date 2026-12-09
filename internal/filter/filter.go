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

// testOutput: success → short summary; failure → only error-looking lines + tail.
func testOutput(s string, exit int) Result {
	lines := strings.Split(s, "\n")
	if exit == 0 {
		if len(lines) <= 12 {
			return Result{Text: s}
		}
		return Result{Text: strings.Join(lines[len(lines)-8:], "\n") + fmt.Sprintf("\n… [passed; %d earlier lines omitted]", len(lines)-8), Truncated: true}
	}
	var keep []string
	for i, l := range lines {
		if errLine.MatchString(l) {
			keep = append(keep, l)
			if i+1 < len(lines) && strings.HasPrefix(lines[i+1], " ") {
				keep = append(keep, lines[i+1])
			}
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
