package filter

import (
	"strings"
	"testing"
)

func TestCleanCollapses(t *testing.T) {
	got := Clean("\x1b[31ma\x1b[0m\na\na\n\n\n\nb  ")
	if got != "a (x3)\n\nb" {
		t.Fatalf("got %q", got)
	}
}

func TestRewriteGit(t *testing.T) {
	if strings.Join(Rewrite([]string{"git", "status"}), " ") != "git status -sb" {
		t.Fatal("status")
	}
	if strings.Join(Rewrite([]string{"git", "log"}), " ") != "git log --oneline -n 20" {
		t.Fatal("log")
	}
	if strings.Join(Rewrite([]string{"git", "log", "-n", "5"}), " ") != "git log -n 5" {
		t.Fatal("log with -n must be untouched")
	}
}

func TestTestPassIsShort(t *testing.T) {
	var b strings.Builder
	for i := 0; i < 100; i++ {
		b.WriteString("ok pkg" + string(rune('a'+i%26)) + string(rune('a'+i/26)) + "\n")
	}
	r := Apply([]string{"go", "test", "./..."}, b.String(), 0)
	if !r.Truncated || strings.Count(r.Text, "\n") > 12 {
		t.Fatalf("not compacted: %q", r.Text)
	}
}

func TestTestFailKeepsErrors(t *testing.T) {
	in := strings.Repeat("noise\n", 80) + "--- FAIL: TestX (0.00s)\n    x_test.go:9: boom\nFAIL\n"
	r := Apply([]string{"go", "test"}, in, 1)
	if !strings.Contains(r.Text, "--- FAIL: TestX") || !strings.Contains(r.Text, "boom") {
		t.Fatalf("lost failure: %q", r.Text)
	}
}
