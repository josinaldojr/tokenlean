package filter

import (
	"fmt"
	"strings"
	"testing"
)

// samples covers every filter path with realistic multi-line outputs.
func samples() []struct {
	args []string
	out  string
	exit int
} {
	var big strings.Builder
	for i := 0; i < 500; i++ {
		fmt.Fprintf(&big, "line %d of some verbose build output with details\n", i)
	}
	num := strings.Repeat("1 2 3 4 5 6\n", 50)
	return []struct {
		args []string
		out  string
		exit int
	}{
		{[]string{"go", "test", "./..."}, big.String(), 0},
		{[]string{"go", "test", "./..."}, big.String() + "--- FAIL: TestA (0s)\n    a_test.go:1: boom\nFAIL\n", 1},
		{[]string{"git", "diff"}, "diff --git a/x b/x\nindex 1..2 100644\n--- a/x\n+++ b/x\n@@ -1 +1 @@\n-a\n+b\n", 0},
		{[]string{"docker", "build", "."}, big.String(), 1},
		{[]string{"docker", "pull", "x"}, big.String(), 0},
		{[]string{"npx", "tsc"}, "a.ts(1,1): error TS1005: ';' expected.\n", 2},
		{[]string{"cat", "f"}, big.String(), 0},
		{[]string{"cat", "f"}, num, 0},
		{[]string{"echo"}, "", 0},
		{[]string{"echo"}, "hi\n", 0},
	}
}

func TestApplyIsDeterministic(t *testing.T) {
	for i, s := range samples() {
		first := Apply(s.args, s.out, s.exit)
		for n := 0; n < 20; n++ {
			if got := Apply(s.args, s.out, s.exit); got != first {
				t.Fatalf("sample %d: Apply varies between runs", i)
			}
		}
	}
}

func TestApplyIsIdempotentOnCleanOutput(t *testing.T) {
	for i, s := range samples() {
		c := Clean(s.out)
		if Clean(c) != c {
			t.Fatalf("sample %d: Clean is not idempotent", i)
		}
	}
}

func TestApplyNeverExpands(t *testing.T) {
	for i, s := range samples() {
		r := Apply(s.args, s.out, s.exit)
		if len(r.Text) > len(s.out)+80 {
			t.Fatalf("sample %d: output grew from %d to %d bytes", i, len(s.out), len(r.Text))
		}
	}
}

func TestNumericTablesAreNotCollapsed(t *testing.T) {
	num := strings.Repeat("1 2 3 4 5 6\n", 20)
	if got, changed := collapseSimilar(num); changed {
		t.Fatalf("numeric rows must stay intact, got %q", got)
	}
}

func TestCollapseSimilarKeepsBoundaries(t *testing.T) {
	var b strings.Builder
	for i := 1; i <= 50; i++ {
		fmt.Fprintf(&b, "npm WARN deprecated package-%d@1.0.0: no longer supported\n", i)
	}
	got, changed := collapseSimilar(strings.TrimRight(b.String(), "\n"))
	if !changed || !strings.Contains(got, "package-1@") || !strings.Contains(got, "package-50@") || !strings.Contains(got, "47 similar lines") {
		t.Fatalf("unexpected collapse: %q", got)
	}
}

func TestGoTestPassKeepsEveryNonOKSummary(t *testing.T) {
	var b strings.Builder
	for i := 0; i < 30; i++ {
		fmt.Fprintf(&b, "=== RUN   T%d\n--- PASS: T%d (0.00s)\n", i, i)
	}
	b.WriteString("?   \texample.com/x/nested\t[no test files]\nok  \texample.com/x/a\t0.01s\nok  \texample.com/x/b\t0.01s\n")
	r := Apply([]string{"go", "test", "./..."}, b.String(), 0)
	if !strings.Contains(r.Text, "no test files") || !strings.Contains(r.Text, "example.com/x/a") {
		t.Fatalf("lost summary information: %q", r.Text)
	}
}

func TestGoTestFailKeepsMessageBeforeMarker(t *testing.T) {
	in := strings.Repeat("=== RUN   TestOk\n--- PASS: TestOk (0.00s)\n", 40) +
		"=== RUN   TestBad\n    bad_test.go:12: got 1, want 2\n--- FAIL: TestBad (0.00s)\nFAIL\nFAIL\texample.com/x\t0.01s\n"
	r := Apply([]string{"go", "test", "-v", "./..."}, in, 1)
	if !strings.Contains(r.Text, "bad_test.go:12: got 1, want 2") {
		t.Fatalf("message before --- FAIL was dropped: %q", r.Text)
	}
}
