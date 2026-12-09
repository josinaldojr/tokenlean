package audit

import (
	"bufio"
	"encoding/json"
	"io"
	"sort"
	"strings"
)

// Baseline is the real size of the context at the first model turn of a session,
// plus how much context the whole session processed.
type Baseline struct {
	First int // input+cache tokens at turn 1: system prompt, tools, skills, memory + first prompt
	Turns int
	Sum   int // sum over turns of input+cache tokens
}

// CtxStats is what transcripts say about fixed context and what is actually used.
type CtxStats struct {
	Baselines []Baseline
	Skills    map[string]int // skill invoked -> count
	MCP       map[string]int // mcp server -> tool calls
}

func NewCtx() *CtxStats {
	return &CtxStats{Skills: map[string]int{}, MCP: map[string]int{}}
}

func (c *CtxStats) Add(o *CtxStats) {
	c.Baselines = append(c.Baselines, o.Baselines...)
	for k, v := range o.Skills {
		c.Skills[k] += v
	}
	for k, v := range o.MCP {
		c.MCP[k] += v
	}
}

// AnalyzeContext reads one transcript.
func AnalyzeContext(rd io.Reader) *CtxStats {
	st := NewCtx()
	sc := bufio.NewScanner(rd)
	sc.Buffer(make([]byte, 1<<20), 1<<28)
	usage := map[string]int{}
	order := []string{}
	for sc.Scan() {
		var e entry
		if json.Unmarshal(sc.Bytes(), &e) != nil || e.Type != "assistant" {
			continue
		}
		id := e.Message.ID
		if id == "" {
			continue
		}
		if _, ok := usage[id]; !ok {
			order = append(order, id)
			usage[id] = 0
		}
		if u := e.Message.Usage; u != nil {
			usage[id] = u.In + u.CC + u.CR
		}
		var bs []block
		_ = json.Unmarshal(e.Message.Content, &bs)
		for _, b := range bs {
			if b.Type != "tool_use" {
				continue
			}
			if b.Name == "Skill" {
				in := map[string]any{}
				_ = json.Unmarshal(b.Input, &in)
				if s, _ := in["skill"].(string); s != "" {
					st.Skills[s]++
				}
			} else if strings.HasPrefix(b.Name, "mcp__") {
				if parts := strings.SplitN(b.Name, "__", 3); len(parts) >= 2 {
					st.MCP[parts[1]]++
				}
			}
		}
	}
	if len(order) == 0 {
		return st
	}
	bl := Baseline{First: usage[order[0]], Turns: len(order)}
	for _, id := range order {
		bl.Sum += usage[id]
	}
	if bl.First > 0 {
		st.Baselines = append(st.Baselines, bl)
	}
	return st
}

// Summary of baselines: median / min / max of the first-turn context and the fixed share of all processed context.
func (c *CtxStats) Summary() (median, min, max int, fixedShare float64, fixedTokenTurns int) {
	if len(c.Baselines) == 0 {
		return
	}
	var fs []int
	var sum int
	for _, b := range c.Baselines {
		fs = append(fs, b.First)
		fixedTokenTurns += b.First * b.Turns
		sum += b.Sum
	}
	sort.Ints(fs)
	median, min, max = fs[len(fs)/2], fs[0], fs[len(fs)-1]
	if sum > 0 {
		fixedShare = 100 * float64(fixedTokenTurns) / float64(sum)
	}
	return
}
