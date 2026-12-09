package audit

import (
	"fmt"
	"os"
	"strings"
	"testing"
	"time"
)

func line(s string, a ...any) string { return fmt.Sprintf(s, a...) + "\n" }

func TestAnalyze(t *testing.T) {
	big := strings.Repeat("PASS some/pkg/test line\n", 200)
	var b strings.Builder
	// turn 1: model runs go test (usage reported twice for same id: must count once)
	b.WriteString(line(`{"type":"assistant","message":{"id":"m1","usage":{"input_tokens":3,"cache_creation_input_tokens":100,"cache_read_input_tokens":0,"output_tokens":5},"content":[{"type":"tool_use","id":"t1","name":"Bash","input":{"command":"go test ./..."}}]}}`))
	b.WriteString(line(`{"type":"assistant","message":{"id":"m1","usage":{"input_tokens":3,"cache_creation_input_tokens":100,"cache_read_input_tokens":0,"output_tokens":9},"content":[{"type":"text","text":"x"}]}}`))
	b.WriteString(line(`{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"t1","content":%q}]}}`, big))
	// turn 2: same command, same output -> dedup; turn 3: wrapped via tl
	b.WriteString(line(`{"type":"assistant","message":{"id":"m2","usage":{"input_tokens":1,"cache_creation_input_tokens":0,"cache_read_input_tokens":200,"output_tokens":4},"content":[{"type":"tool_use","id":"t2","name":"Bash","input":{"command":"go test ./..."}}]}}`))
	b.WriteString(line(`{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"t2","content":[{"type":"text","text":%q}]}]}}`, big))
	b.WriteString(line(`{"type":"assistant","message":{"id":"m3","usage":{"input_tokens":1,"cache_creation_input_tokens":0,"cache_read_input_tokens":300,"output_tokens":4},"content":[{"type":"tool_use","id":"t3","name":"Bash","input":{"command":"tl run -- go vet"}}]}}`))
	b.WriteString(line(`{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"t3","content":"ok"}]}}`))

	r := Analyze(strings.NewReader(b.String()))
	if r.Totals.Turns != 3 || r.Totals.Output != 9+4+4 || r.Totals.CacheCreate != 100 || r.Totals.CacheRead != 500 {
		t.Fatalf("totals %+v", r.Totals)
	}
	if r.SavedFilter <= 0 {
		t.Fatalf("expected filter savings, got %+v", r)
	}
	if r.SavedDedup <= 0 {
		t.Fatalf("expected dedup savings, got %+v", r)
	}
	if r.TLTokens == 0 || r.Tools["Bash"].Calls != 3 {
		t.Fatalf("tl/tools: %+v", r)
	}
	if r.Carry <= 0 {
		t.Fatal("carry should be positive")
	}
	if !strings.Contains(Format(r), "TOTAL") {
		t.Fatal("format")
	}
}

func TestCompareSplitsByStartTime(t *testing.T) {
	dir := t.TempDir()
	mk := func(name, ts string, readTok int) string {
		p := dir + "/" + name
		body := fmt.Sprintf(`{"type":"assistant","timestamp":%q,"message":{"id":"m1","usage":{"input_tokens":1,"cache_creation_input_tokens":0,"cache_read_input_tokens":1000,"output_tokens":10},"content":[{"type":"tool_use","id":"t1","name":"Bash","input":{"command":"echo"}}]}}`+"\n"+
			`{"type":"user","timestamp":%q,"message":{"content":[{"type":"tool_result","tool_use_id":"t1","content":%q}]}}`+"\n", ts, ts, strings.Repeat("x", readTok*4))
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	old := mk("old.jsonl", "2026-12-01T10:00:00Z", 400)
	neu := mk("new.jsonl", "2026-12-09T10:00:00Z", 100)
	cut, _ := time.Parse(time.RFC3339, "2026-12-05T00:00:00Z")
	b, a := Compare([]string{old, neu}, cut)
	if b.Sessions != 1 || a.Sessions != 1 {
		t.Fatalf("split: before=%d after=%d", b.Sessions, a.Sessions)
	}
	if b.Rep.ResultTokens != 400 || a.Rep.ResultTokens != 100 {
		t.Fatalf("tokens: %d %d", b.Rep.ResultTokens, a.Rep.ResultTokens)
	}
	out := FormatCompare(b, a, cut, nil)
	for _, w := range []string{"antes :   1 sessões", "resultados de ferramentas por turno", "-75% ✓", "amostra pequena", "nenhuma execução registrada"} {
		if !strings.Contains(out, w) {
			t.Fatalf("missing %q in:\n%s", w, out)
		}
	}
}

func TestCompareNoAfterShowsNoData(t *testing.T) {
	b := newGroup()
	b.Sessions, b.Rep.Totals.Turns, b.Rep.ResultTokens = 1, 10, 500
	out := FormatCompare(b, newGroup(), time.Now(), nil)
	if strings.Contains(out, "-100%") || !strings.Contains(out, "n/d") {
		t.Fatalf("empty 'after' must not look like an improvement:\n%s", out)
	}
}

func TestCountGuardHitsOnlyReadResults(t *testing.T) {
	var b strings.Builder
	b.WriteString(line(`{"type":"assistant","message":{"id":"m1","content":[{"type":"tool_use","id":"r1","name":"Read","input":{"file_path":"/x"}},{"type":"tool_use","id":"b1","name":"Bash","input":{"command":"echo"}}]}}`))
	b.WriteString(line(`{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"r1","content":"[tl] /x tem 400 linhas; leitura inteira bloqueada para poupar contexto."},{"type":"tool_result","tool_use_id":"b1","content":"leitura inteira bloqueada (texto citado por um Bash)"}]}}`))
	if n := CountGuardHits(strings.NewReader(b.String())); n != 1 {
		t.Fatalf("want 1 hit (Read only), got %d", n)
	}
}
