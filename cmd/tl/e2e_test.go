package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

var tlBin string

// TestMain builds the real binary once; every E2E test runs it in an isolated HOME.
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "tl-e2e-bin")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	name := "tl"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	tlBin = filepath.Join(dir, name)
	if out, err := exec.Command("go", "build", "-o", tlBin, ".").CombinedOutput(); err != nil {
		fmt.Fprintf(os.Stderr, "build failed: %v\n%s", err, out)
		os.Exit(1)
	}
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

type env struct {
	t    *testing.T
	home string
}

func newEnv(t *testing.T) *env {
	return &env{t: t, home: t.TempDir()}
}

func (e *env) run(stdin string, extra []string, args ...string) (string, string, int) {
	cmd := exec.Command(tlBin, args...)
	cmd.Env = append(os.Environ(), "HOME="+e.home, "USERPROFILE="+e.home, "TL_HOME="+filepath.Join(e.home, ".tokenlean"),
		"TL_FRESH=", "TL_NO_READ_GUARD=", "TL_READ_MAX_LINES=")
	cmd.Env = append(cmd.Env, extra...)
	cmd.Dir = e.home
	if stdin != "" {
		cmd.Stdin = strings.NewReader(stdin)
	}
	var o, er bytes.Buffer
	cmd.Stdout, cmd.Stderr = &o, &er
	err := cmd.Run()
	code := 0
	if ee, ok := err.(*exec.ExitError); ok {
		code = ee.ExitCode()
	} else if err != nil {
		e.t.Fatalf("running tl: %v", err)
	}
	return o.String(), er.String(), code
}

func (e *env) write(name, content string) string {
	p := filepath.Join(e.home, name)
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		e.t.Fatal(err)
	}
	return p
}

func bigGo(n int) string {
	var b strings.Builder
	b.WriteString("package big\n\n")
	for i := 1; i <= n; i++ {
		fmt.Fprintf(&b, "// F%d does thing %d.\nfunc F%d(x int) int {\n\ty := x * %d\n\treturn y + 1\n}\n\n", i, i, i, i)
	}
	return b.String()
}

func TestE2EExitCodeAndOutputPropagation(t *testing.T) {
	e := newEnv(t)
	out, _, code := e.run("", nil, "run", "--", "go", "version")
	if code != 0 || !strings.Contains(out, "go version") {
		t.Fatalf("code=%d out=%q", code, out)
	}
	_, _, code = e.run("", nil, "run", "--", "go", "vet", "./does-not-exist")
	if code == 0 {
		t.Fatal("failing command must propagate a non-zero exit code")
	}
}

func TestE2ERawBypassesFilter(t *testing.T) {
	e := newEnv(t)
	filtered, _, _ := e.run("", nil, "run", "--", "go", "env")
	raw, _, _ := e.run("", nil, "run", "--raw", "--", "go", "env")
	if len(raw) == 0 || !strings.Contains(raw, "GOOS=") {
		t.Fatalf("raw output missing: %q", raw)
	}
	if len(filtered) > len(raw)+200 {
		t.Fatalf("filtered (%d) bigger than raw (%d)", len(filtered), len(raw))
	}
}

func TestE2EDedupOfRepeatedOutput(t *testing.T) {
	e := newEnv(t)
	first, _, _ := e.run("", nil, "run", "--", "go", "help", "build")
	second, _, _ := e.run("", nil, "run", "--", "go", "help", "build")
	if len(first) < 300 {
		t.Skip("output too small to dedup on this machine")
	}
	if len(second) >= len(first) {
		t.Fatalf("second identical run was not shortened: %d vs %d bytes\n%s", len(second), len(first), second)
	}
	fresh, _, _ := e.run("", nil, "run", "--fresh", "--", "go", "help", "build")
	if len(fresh) < len(first)/2 {
		t.Fatalf("--fresh must bypass dedup, got %d bytes", len(fresh))
	}
}

func TestE2EOutlineAndSymbolRead(t *testing.T) {
	e := newEnv(t)
	p := e.write("big.go", bigGo(60))
	out, _, code := e.run("", nil, "outline", p)
	if code != 0 || !strings.Contains(out, "F1") || !strings.Contains(out, "F60") {
		t.Fatalf("outline incomplete (code %d): %q", code, out)
	}
	// determinism: the same call twice is byte-identical
	again, _, _ := e.run("", nil, "outline", p)
	if out != again {
		t.Fatal("outline output differs between runs")
	}
	sym, _, code := e.run("", nil, "read", p, "--symbol", "F42")
	if code != 0 || !strings.Contains(sym, "func F42(x int) int") || !strings.Contains(sym, "y := x * 42") {
		t.Fatalf("symbol body missing: %q", sym)
	}
	if strings.Contains(sym, "func F43(") || len(sym) > len(bigGo(60))/10 {
		t.Fatalf("symbol read leaked neighbours or is too large (%d bytes)", len(sym))
	}
	lines, _, _ := e.run("", nil, "read", p, "--lines", "3-5")
	if !strings.Contains(lines, "F1 does thing 1") {
		t.Fatalf("line range read wrong: %q", lines)
	}
}

func TestE2EOutlineMultiLanguage(t *testing.T) {
	e := newEnv(t)
	cases := map[string]struct{ file, src, want string }{
		"py":   {"a.py", "class A:\n    def go(self):\n        return 1\n", "def go(self)"},
		"rs":   {"a.rs", "pub fn alpha() -> i32 {\n    1\n}\n", "alpha"},
		"lua":  {"a.lua", "function hello()\n  return 1\nend\n", "hello"},
		"dart": {"a.dart", "class W {\n  void run() {\n  }\n}\n", "void run()"},
		"tf":   {"a.tf", "resource \"x\" \"y\" {\n  a = 1\n}\n", "resource"},
		"dock": {"Dockerfile", "FROM golang:1.25 AS build\nRUN go build\n", "FROM golang:1.25 AS build"},
	}
	for name, c := range cases {
		p := e.write(c.file, c.src)
		out, _, code := e.run("", nil, "outline", p)
		if code != 0 || !strings.Contains(out, c.want) {
			t.Errorf("%s: code=%d, outline lacks %q:\n%s", name, code, c.want, out)
		}
	}
}

func hookJSON(tool, key, val string, sid string) string {
	b, _ := json.Marshal(map[string]any{"tool_name": tool, "session_id": sid, "tool_input": map[string]any{key: val}})
	return string(b)
}

func TestE2EHookBashRewrite(t *testing.T) {
	e := newEnv(t)
	out, _, _ := e.run(hookJSON("Bash", "command", "git status", "s1"), nil, "hook")
	if !strings.Contains(out, `"command":"tl run -- git status"`) {
		t.Fatalf("simple allow-listed command not wrapped: %q", out)
	}
	for _, cmd := range []string{"git status | head", "ls -la", "echo $HOME", "git log && git diff", `git commit -m "x"`} {
		out, _, _ := e.run(hookJSON("Bash", "command", cmd, "s1"), nil, "hook")
		if strings.TrimSpace(out) != "" {
			t.Errorf("%q must be left alone, got %q", cmd, out)
		}
	}
}

func TestE2EHookReadGuard(t *testing.T) {
	e := newEnv(t)
	small := e.write("small.go", bigGo(3))
	big := e.write("big.go", bigGo(80))

	if out, _, _ := e.run(hookJSON("Read", "file_path", small, "s1"), nil, "hook"); strings.TrimSpace(out) != "" {
		t.Fatalf("small file must not be blocked: %q", out)
	}
	out, _, _ := e.run(hookJSON("Read", "file_path", big, "s1"), nil, "hook")
	if !strings.Contains(out, `"permissionDecision":"deny"`) || !strings.Contains(out, "leitura inteira bloqueada") || !strings.Contains(out, "F80") {
		t.Fatalf("large file not denied with outline: %q", out)
	}
	// insisting (same session, same file) is allowed
	if out, _, _ := e.run(hookJSON("Read", "file_path", big, "s1"), nil, "hook"); strings.TrimSpace(out) != "" {
		t.Fatalf("second identical Read must pass: %q", out)
	}
	// a different session is guarded again
	if out, _, _ := e.run(hookJSON("Read", "file_path", big, "s2"), nil, "hook"); !strings.Contains(out, "deny") {
		t.Fatalf("new session should be guarded: %q", out)
	}
	// the kill switch
	if out, _, _ := e.run(hookJSON("Read", "file_path", big, "s3"), []string{"TL_NO_READ_GUARD=1"}, "hook"); strings.TrimSpace(out) != "" {
		t.Fatalf("TL_NO_READ_GUARD must disable the guard: %q", out)
	}
	// threshold override
	if out, _, _ := e.run(hookJSON("Read", "file_path", small, "s4"), []string{"TL_READ_MAX_LINES=5"}, "hook"); !strings.Contains(out, "deny") {
		t.Fatalf("TL_READ_MAX_LINES not honoured: %q", out)
	}
}

func TestE2EHookRejectsGarbageSilently(t *testing.T) {
	e := newEnv(t)
	for _, in := range []string{"", "not json", "{}", `{"tool_name":"Unknown"}`} {
		out, _, code := e.run(in, nil, "hook")
		if code != 0 || strings.TrimSpace(out) != "" {
			t.Errorf("input %q: code=%d out=%q (hooks must never break the agent)", in, code, out)
		}
	}
}

func TestE2EStatsDeterministicAndIsolated(t *testing.T) {
	e := newEnv(t)
	e.run("", nil, "run", "--", "go", "version")
	e.run("", nil, "run", "--", "go", "env")
	a, _, code := e.run("", nil, "stats")
	if code != 0 {
		t.Fatalf("stats failed: %s", a)
	}
	for i := 0; i < 5; i++ {
		if b, _, _ := e.run("", nil, "stats"); b != a {
			t.Fatalf("stats output varies between runs:\n%s\n---\n%s", a, b)
		}
	}
	if _, err := os.Stat(filepath.Join(e.home, ".tokenlean", "metrics.jsonl")); err != nil {
		t.Fatalf("metrics must land in the isolated TL_HOME: %v", err)
	}
}

func TestE2EBenchPassesAndIsStable(t *testing.T) {
	e := newEnv(t)
	a, _, code := e.run("", nil, "bench")
	if code != 0 {
		t.Fatalf("bench failed:\n%s", a)
	}
	b, _, _ := e.run("", nil, "bench")
	if a != b {
		t.Fatal("bench output is not reproducible")
	}
	j, _, code := e.run("", nil, "bench", "--json")
	if code != 0 {
		t.Fatal("bench --json failed")
	}
	var v struct {
		Totals struct {
			Raw, Lean, Kept, Critical int
			Saving                    float64
		}
	}
	if err := json.Unmarshal([]byte(j), &v); err != nil {
		t.Fatalf("invalid json: %v\n%s", err, j)
	}
	if v.Totals.Kept != v.Totals.Critical || v.Totals.Saving < 0.6 {
		t.Fatalf("unexpected totals: %+v", v.Totals)
	}
}

func TestE2EUnknownCommand(t *testing.T) {
	e := newEnv(t)
	if _, _, code := e.run("", nil, "nope"); code != 2 {
		t.Fatalf("unknown subcommand should exit 2, got %d", code)
	}
}
