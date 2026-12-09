// Package audit measures real token usage from Claude Code transcripts (~/.claude/projects/*/*.jsonl)
// and estimates what `tl` would have saved on the tool results actually produced.
package audit

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"strings"

	"github.com/josinaldojr/tokenlean/internal/filter"
	"github.com/josinaldojr/tokenlean/internal/outline"
	"github.com/josinaldojr/tokenlean/internal/store"

	"os"
	"regexp"
)

type Totals struct{ Input, CacheCreate, CacheRead, Output, Turns int }

type ToolStat struct{ Calls, Tokens int }

type CmdStat struct{ Runs, Tokens, Saved int }

type Report struct {
	Sessions     int
	Totals       Totals
	Tools        map[string]*ToolStat
	Cmds         map[string]*CmdStat
	ResultTokens int
	TLTokens     int // results of commands already run via `tl`
	SavedFilter  int
	SavedDedup   int
	SavedOutline int
	Carry        int // saved tokens x remaining turns: how much the savings compound in context
	BigReads     int
}

func New() *Report {
	return &Report{Tools: map[string]*ToolStat{}, Cmds: map[string]*CmdStat{}}
}

func (r *Report) Saved() int { return r.SavedFilter + r.SavedDedup + r.SavedOutline }

// Add merges another report into r.
func (r *Report) Add(o *Report) {
	r.Sessions += o.Sessions
	r.Totals.Input += o.Totals.Input
	r.Totals.CacheCreate += o.Totals.CacheCreate
	r.Totals.CacheRead += o.Totals.CacheRead
	r.Totals.Output += o.Totals.Output
	r.Totals.Turns += o.Totals.Turns
	r.ResultTokens += o.ResultTokens
	r.TLTokens += o.TLTokens
	r.SavedFilter += o.SavedFilter
	r.SavedDedup += o.SavedDedup
	r.SavedOutline += o.SavedOutline
	r.Carry += o.Carry
	r.BigReads += o.BigReads
	for k, v := range o.Tools {
		t := r.Tools[k]
		if t == nil {
			t = &ToolStat{}
			r.Tools[k] = t
		}
		t.Calls += v.Calls
		t.Tokens += v.Tokens
	}
	for k, v := range o.Cmds {
		c := r.Cmds[k]
		if c == nil {
			c = &CmdStat{}
			r.Cmds[k] = c
		}
		c.Runs += v.Runs
		c.Tokens += v.Tokens
		c.Saved += v.Saved
	}
}

type block struct {
	Type      string          `json:"type"`
	ID        string          `json:"id"`
	Name      string          `json:"name"`
	Input     json.RawMessage `json:"input"`
	ToolUseID string          `json:"tool_use_id"`
	IsError   bool            `json:"is_error"`
	Content   json.RawMessage `json:"content"`
	Text      string          `json:"text"`
}

type entry struct {
	Type    string `json:"type"`
	Message struct {
		ID    string `json:"id"`
		Usage *struct {
			In  int `json:"input_tokens"`
			CC  int `json:"cache_creation_input_tokens"`
			CR  int `json:"cache_read_input_tokens"`
			Out int `json:"output_tokens"`
		} `json:"usage"`
		Content json.RawMessage `json:"content"`
	} `json:"message"`
}

type call struct {
	name  string
	input map[string]any
	turn  int
}

type result struct {
	call call
	text string
	err  bool
	turn int
}

// flatten turns a tool_result content (string or array of text blocks) into text.
func flatten(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	var bs []block
	if json.Unmarshal(raw, &bs) == nil {
		var parts []string
		for _, b := range bs {
			if b.Type == "text" {
				parts = append(parts, b.Text)
			}
		}
		return strings.Join(parts, "\n")
	}
	return ""
}

// Analyze reads one transcript.
func Analyze(rd io.Reader) *Report {
	rep := New()
	rep.Sessions = 1
	sc := bufio.NewScanner(rd)
	sc.Buffer(make([]byte, 1<<20), 1<<28)

	turns := map[string]int{} // message id -> turn index
	usage := map[string][4]int{}
	calls := map[string]call{}
	seenRes := map[string]bool{}
	var results []result
	turn := 0

	for sc.Scan() {
		var e entry
		if json.Unmarshal(sc.Bytes(), &e) != nil {
			continue
		}
		switch e.Type {
		case "assistant":
			id := e.Message.ID
			if _, ok := turns[id]; !ok && id != "" {
				turn++
				turns[id] = turn
			}
			if u := e.Message.Usage; u != nil && id != "" {
				usage[id] = [4]int{u.In, u.CC, u.CR, u.Out}
			}
			var bs []block
			_ = json.Unmarshal(e.Message.Content, &bs)
			for _, b := range bs {
				if b.Type == "tool_use" {
					in := map[string]any{}
					_ = json.Unmarshal(b.Input, &in)
					calls[b.ID] = call{name: b.Name, input: in, turn: turn}
				}
			}
		case "user":
			var bs []block
			if json.Unmarshal(e.Message.Content, &bs) != nil {
				continue
			}
			for _, b := range bs {
				if b.Type != "tool_result" || seenRes[b.ToolUseID] {
					continue
				}
				c, ok := calls[b.ToolUseID]
				if !ok {
					continue
				}
				seenRes[b.ToolUseID] = true
				results = append(results, result{call: c, text: flatten(b.Content), err: b.IsError, turn: turn})
			}
		}
	}

	for _, u := range usage {
		rep.Totals.Input += u[0]
		rep.Totals.CacheCreate += u[1]
		rep.Totals.CacheRead += u[2]
		rep.Totals.Output += u[3]
	}
	rep.Totals.Turns = turn

	seenOut := map[string]bool{}
	for _, res := range results {
		tok := store.Tokens(res.text)
		rep.ResultTokens += tok
		ts := rep.Tools[res.call.name]
		if ts == nil {
			ts = &ToolStat{}
			rep.Tools[res.call.name] = ts
		}
		ts.Calls++
		ts.Tokens += tok
		remaining := turn - res.turn
		save := func(kind *int, n int) {
			if n <= 0 {
				return
			}
			*kind += n
			rep.Carry += n * remaining
		}
		switch res.call.name {
		case "Bash":
			cmd, _ := res.call.input["command"].(string)
			key := cmdKey(cmd)
			cs := rep.Cmds[key]
			if cs == nil {
				cs = &CmdStat{}
				rep.Cmds[key] = cs
			}
			cs.Runs++
			cs.Tokens += tok
			if strings.HasPrefix(strings.TrimSpace(cmd), "tl ") || strings.Contains(cmd, "tl run") {
				rep.TLTokens += tok
				continue
			}
			h := store.Hash(cmd + "\x00" + res.text)
			if len(res.text) > 200 && seenOut[h] { // identical repeat: tl would answer with ~25 tokens
				n := tok - 25
				save(&rep.SavedDedup, n)
				if n > 0 {
					cs.Saved += n
				}
				continue
			}
			seenOut[h] = true
			if !filter.IsSimple(cmd) {
				continue
			}
			exit := 0
			if res.err {
				exit = 1
			}
			f := filter.Apply(strings.Fields(cmd), res.text, exit)
			out := f.Text
			if f.Truncated {
				out += "\n[tl] saída completa: <path>"
			}
			n := tok - store.Tokens(out)
			save(&rep.SavedFilter, n)
			if n > 0 {
				cs.Saved += n
			}
		case "Read":
			path, _ := res.call.input["file_path"].(string)
			_, hasOff := res.call.input["offset"]
			_, hasLim := res.call.input["limit"]
			if path == "" || hasOff || hasLim || strings.Count(res.text, "\n") < 120 {
				continue
			}
			rep.BigReads++
			src, err := os.ReadFile(path)
			if err != nil {
				continue
			}
			syms, ok := outline.Parse(path, src)
			if !ok {
				continue
			}
			lines := strings.Split(string(src), "\n")
			o := outline.Render(path, syms, len(lines))
			save(&rep.SavedOutline, tok-store.Tokens(o)-60) // 60 ≈ dica do tl + margem; teto, pois o agente ainda lerá trechos
		}
	}
	return rep
}

func cmdKey(cmd string) string {
	f := strings.Fields(realCmd(cmd))
	switch {
	case len(f) == 0:
		return "(vazio)"
	case len(f) == 1:
		return f[0]
	default:
		k := f[0] + " " + f[1]
		if len(k) > 26 {
			k = k[:26]
		}
		return k
	}
}

func pct(a, b int) float64 {
	if b == 0 {
		return 0
	}
	return 100 * float64(a) / float64(b)
}

// Format renders the report in pt-BR.
func Format(r *Report) string {
	var b strings.Builder
	t := r.Totals
	fmt.Fprintf(&b, "Sessões: %d · turnos do modelo: %d\n", r.Sessions, t.Turns)
	fmt.Fprintf(&b, "Uso real da API: entrada %d · cache criado %d · cache lido %d · saída %d\n", t.Input, t.CacheCreate, t.CacheRead, t.Output)
	fmt.Fprintf(&b, "Resultados de ferramentas: ~%d tokens (estimados, bytes/4); já via tl: ~%d (%.0f%%)\n\n", r.ResultTokens, r.TLTokens, pct(r.TLTokens, r.ResultTokens))

	var names []string
	for k := range r.Tools {
		names = append(names, k)
	}
	sort.Slice(names, func(i, j int) bool {
		a, b := r.Tools[names[i]].Tokens, r.Tools[names[j]].Tokens
		return a > b || (a == b && names[i] < names[j])
	})
	fmt.Fprintf(&b, "%-22s %7s %10s %5s\n", "ferramenta", "chamadas", "tokens", "%")
	for i, k := range names {
		if i >= 8 {
			break
		}
		fmt.Fprintf(&b, "%-22s %7d %10d %4.0f%%\n", k, r.Tools[k].Calls, r.Tools[k].Tokens, pct(r.Tools[k].Tokens, r.ResultTokens))
	}

	var keys []string
	for k := range r.Cmds {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		a, b := r.Cmds[keys[i]].Tokens, r.Cmds[keys[j]].Tokens
		return a > b || (a == b && keys[i] < keys[j])
	})
	fmt.Fprintf(&b, "\n%-26s %6s %10s %12s\n", "Bash (top por tokens)", "runs", "tokens", "economizável")
	for i, k := range keys {
		if i >= 8 {
			break
		}
		c := r.Cmds[k]
		fmt.Fprintf(&b, "%-26s %6d %10d %12d\n", k, c.Runs, c.Tokens, c.Saved)
	}

	fmt.Fprintf(&b, "\nEconomia potencial com tl (simulada sobre as saídas reais):\n")
	fmt.Fprintf(&b, "  compressão de saída     %9d\n  saída repetida (dedup)  %9d\n  outline em Read grande  %9d  (%d leituras sem offset/limit; teto, supõe só o outline)\n", r.SavedFilter, r.SavedDedup, r.SavedOutline, r.BigReads)
	fmt.Fprintf(&b, "  TOTAL                   %9d  = %.0f%% dos resultados de ferramentas\n", r.Saved(), pct(r.Saved(), r.ResultTokens))
	fmt.Fprintf(&b, "  efeito composto         %9d  (tokens × turnos em que ficariam no contexto)\n", r.Carry)
	return b.String()
}

var assign = regexp.MustCompile(`^\w+=`)

// realCmd skips `cd x &&` prefixes and VAR=... assignments to find the command that matters.
func realCmd(cmd string) string {
	segs := regexp.MustCompile(`&&|;|\n`).Split(cmd, -1)
	for _, s := range segs {
		s = strings.TrimSpace(s)
		if s == "" || strings.HasPrefix(s, "cd ") || assign.MatchString(s) || strings.HasPrefix(s, "export ") || strings.HasPrefix(s, "#") {
			continue
		}
		return s
	}
	return strings.TrimSpace(cmd)
}
