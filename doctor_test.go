package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestHasTLHook(t *testing.T) {
	var s map[string]any
	_ = json.Unmarshal([]byte(`{"hooks":{"PreToolUse":[
		{"matcher":"Write","hooks":[{"type":"command","command":"tl hook"}]},
		{"matcher":"Bash","hooks":[{"type":"command","command":"echo x"},{"type":"command","command":"tl hook"}]}]}}`), &s)
	if !hasTLHook(s, "Bash") {
		t.Fatal("Bash hook should be found")
	}
	if hasTLHook(s, "Read") {
		t.Fatal("Read hook is not configured")
	}
	if hasTLHook(map[string]any{}, "Bash") {
		t.Fatal("empty settings")
	}
}

func TestNewestSourceIgnoresGitAndBinaries(t *testing.T) {
	d := t.TempDir()
	old := time.Now().Add(-time.Hour)
	mk := func(rel string, mt time.Time) {
		p := filepath.Join(d, rel)
		_ = os.MkdirAll(filepath.Dir(p), 0o755)
		_ = os.WriteFile(p, []byte("x"), 0o644)
		_ = os.Chtimes(p, mt, mt)
	}
	mk("a.go", old)
	mk(".git/hooks/new.go", time.Now())
	mk("tl.exe", time.Now())
	f, ts := newestSource(d)
	if filepath.Base(f) != "a.go" || !ts.Equal(old.Truncate(0)) && ts.Sub(old) > time.Second {
		t.Fatalf("got %s %v", f, ts)
	}
}
