package filter

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
)

// tool returns the effective program name, skipping runners like npx / pnpm exec / yarn.
func tool(a []string) string {
	i := 0
	for i < len(a) {
		switch a[i] {
		case "npx", "yarn", "bunx":
			i++
		case "pnpm":
			i++
			if i < len(a) && (a[i] == "exec" || a[i] == "dlx") {
				i++
			}
		default:
			return strings.TrimSuffix(strings.ToLower(a[i]), ".cmd")
		}
	}
	return ""
}

// rewriteTools adds flags so tools emit compact, parseable output.
func rewriteTools(a []string) []string {
	if tool(a) != "tsc" {
		return a
	}
	for _, x := range a {
		if strings.HasPrefix(x, "--pretty") {
			return a
		}
	}
	return append(append([]string{}, a...), "--pretty", "false")
}

const (
	maxPerFile = 6
	maxTotal   = 40
	maxMsg     = 160
)

func short(s string) string {
	if len(s) > maxMsg {
		return s[:maxMsg] + "…"
	}
	return s
}

type diag struct {
	file, pos, code, msg string
	warn                 bool
}

// report renders diagnostics grouped by file with caps, plus top codes.
func report(name string, ds []diag, summary string) Result {
	byFile := map[string][]diag{}
	var files []string
	codes := map[string]int{}
	errs, warns := 0, 0
	for _, d := range ds {
		if _, ok := byFile[d.file]; !ok {
			files = append(files, d.file)
		}
		byFile[d.file] = append(byFile[d.file], d)
		codes[d.code]++
		if d.warn {
			warns++
		} else {
			errs++
		}
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s: %d errors, %d warnings in %d files\n", name, errs, warns, len(files))
	shown, trunc := 0, false
	for _, f := range files {
		fmt.Fprintf(&b, "%s\n", f)
		n := 0
		for _, d := range byFile[f] {
			if d.warn { // warnings are counted, not listed, unless there are no errors
				if errs > 0 {
					continue
				}
			}
			if n >= maxPerFile || shown >= maxTotal {
				trunc = true
				continue
			}
			fmt.Fprintf(&b, "  %s %s %s\n", d.pos, d.code, short(d.msg))
			n++
			shown++
		}
		if hidden := len(byFile[f]) - n; hidden > 0 && n >= maxPerFile {
			fmt.Fprintf(&b, "  … +%d more in this file\n", hidden)
		}
	}
	type kv struct {
		k string
		v int
	}
	var top []kv
	for k, v := range codes {
		top = append(top, kv{k, v})
	}
	sort.Slice(top, func(i, j int) bool { return top[i].v > top[j].v || (top[i].v == top[j].v && top[i].k < top[j].k) })
	if len(top) > 5 {
		top = top[:5]
	}
	var ts []string
	for _, t := range top {
		ts = append(ts, fmt.Sprintf("%s×%d", t.k, t.v))
	}
	fmt.Fprintf(&b, "top: %s", strings.Join(ts, " "))
	if summary != "" {
		fmt.Fprintf(&b, "\n%s", summary)
	}
	return Result{Text: b.String(), Truncated: trunc || shown < len(ds)}
}

var tscLine = regexp.MustCompile(`^(.+?)(?:\((\d+),(\d+)\)|:(\d+):(\d+))\s*[:-]\s*error\s+(TS\d+):\s*(.*)$`)

func looksTSC(s string) bool {
	return strings.Contains(s, "error TS") && tscLine.MatchString(firstMatch(s, "error TS"))
}

func firstMatch(s, sub string) string {
	for _, l := range strings.Split(s, "\n") {
		if strings.Contains(l, sub) {
			return l
		}
	}
	return ""
}

func tscOutput(s string) Result {
	var ds []diag
	var tail []string
	for _, l := range strings.Split(s, "\n") {
		if m := tscLine.FindStringSubmatch(l); m != nil {
			pos := m[2] + ":" + m[3]
			if m[2] == "" {
				pos = m[4] + ":" + m[5]
			}
			ds = append(ds, diag{file: m[1], pos: pos, code: m[6], msg: m[7]})
		} else if strings.HasPrefix(l, "Found ") {
			tail = append(tail, l)
		}
	}
	return report("tsc", ds, strings.Join(tail, "\n"))
}

var (
	eslintItem = regexp.MustCompile(`^\s+(\d+:\d+)\s+(error|warning)\s+(.*?)\s{2,}(\S+)\s*$`)
	eslintSum  = regexp.MustCompile(`^\S*\s*\d+ problems? \(`)
)

func looksESLint(s string) bool {
	for _, l := range strings.Split(s, "\n") {
		if eslintItem.MatchString(l) {
			return true
		}
	}
	return false
}

func eslintOutput(s string) Result {
	var ds []diag
	file, sum := "", ""
	for _, l := range strings.Split(s, "\n") {
		if m := eslintItem.FindStringSubmatch(l); m != nil {
			ds = append(ds, diag{file: file, pos: m[1], code: m[4], msg: m[3], warn: m[2] == "warning"})
		} else if eslintSum.MatchString(l) {
			sum = l
		} else if l != "" && !strings.HasPrefix(l, " ") && !strings.HasPrefix(l, ">") {
			file = l
		}
	}
	return report("eslint", ds, sum)
}

// ---- docker ----

var (
	dockerStep     = regexp.MustCompile(`^#\d+ \[`)
	dockerNoise    = regexp.MustCompile(`(Pulling fs layer|Waiting|Downloading|Download complete|Extracting|Verifying Checksum|Pull complete|Already exists)`)
	dockerLogStart = regexp.MustCompile(`^#\d+ \d+\.\d+ `)
)

func isDockerBuild(a []string) bool {
	j := " " + strings.Join(a, " ") + " "
	return strings.Contains(j, " docker build ") || strings.Contains(j, " docker buildx build ") ||
		(strings.Contains(j, " docker compose ") && strings.Contains(j, " build ")) || strings.Contains(j, " docker-compose build ")
}

func dockerOutput(a []string, s string, exit int) (Result, bool) {
	if tool(a) != "docker" && tool(a) != "docker-compose" {
		return Result{}, false
	}
	j := strings.Join(a, " ")
	lines := strings.Split(s, "\n")
	switch {
	case isDockerBuild(a):
		if exit != 0 {
			// failure: the interesting part is the tail (ERROR block + last log lines)
			return cap(s, 5, 20), true
		}
		var keep []string
		seen := map[string]bool{}
		for _, l := range lines {
			if dockerLogStart.MatchString(l) {
				continue
			}
			if dockerStep.MatchString(l) && !seen[l] {
				seen[l] = true
				keep = append(keep, l)
			} else if strings.Contains(l, "writing image") || strings.Contains(l, "naming to") || strings.HasPrefix(l, "Successfully") {
				keep = append(keep, l)
			}
		}
		if len(keep) == 0 {
			return cap(s, 10, 10), true
		}
		r := cap(strings.Join(keep, "\n"), 25, 8)
		r.Truncated = true
		return r, true
	case strings.Contains(j, " pull") || strings.Contains(j, " push"):
		var keep []string
		for _, l := range lines {
			if !dockerNoise.MatchString(l) {
				keep = append(keep, l)
			}
		}
		r := cap(strings.Join(keep, "\n"), 10, 5)
		r.Truncated = r.Truncated || len(keep) < len(lines)
		return r, true
	case strings.Contains(j, " logs"):
		return cap(s, 5, 60), true
	}
	return Result{}, false
}
