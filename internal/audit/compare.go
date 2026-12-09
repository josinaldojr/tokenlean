package audit

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/josinaldojr/tokenlean/internal/store"
)

// Group is a set of sessions analysed together.
type Group struct {
	Sessions int
	Rep      *Report
	Ctx      *CtxStats
}

func newGroup() *Group { return &Group{Rep: New(), Ctx: NewCtx()} }

// StartTime returns when a session began (first timestamp in the transcript; file mtime as fallback).
func StartTime(path string) time.Time {
	f, err := os.Open(path)
	if err != nil {
		return time.Time{}
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 1<<28)
	for i := 0; i < 400 && sc.Scan(); i++ {
		var e struct {
			Timestamp string `json:"timestamp"`
		}
		if json.Unmarshal(sc.Bytes(), &e) == nil && e.Timestamp != "" {
			if t, err := time.Parse(time.RFC3339Nano, e.Timestamp); err == nil {
				return t
			}
		}
	}
	if st, err := os.Stat(path); err == nil {
		return st.ModTime()
	}
	return time.Time{}
}

// Compare splits sessions by start time: before the cutoff vs at/after it.
func Compare(files []string, cutoff time.Time) (before, after *Group) {
	before, after = newGroup(), newGroup()
	for _, p := range files {
		g := before
		if !StartTime(p).Before(cutoff) {
			g = after
		}
		fh, err := os.Open(p)
		if err != nil {
			continue
		}
		rep := Analyze(fh)
		_, _ = fh.Seek(0, io.SeekStart)
		ctx := AnalyzeContext(fh)
		fh.Close()
		g.Rep.Add(rep)
		g.Ctx.Add(ctx)
		g.Sessions++
	}
	return
}

func div(a, b int) float64 {
	if b == 0 {
		return 0
	}
	return float64(a) / float64(b)
}

type metric struct {
	name         string
	b, a         float64
	unit         string
	higherBetter bool
}

// FormatCompare renders the before/after table. evs are tl's own metric events (used for the after-window summary).
func FormatCompare(b, a *Group, cutoff time.Time, evs []store.Event) string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "Corte: %s  (sessões classificadas pela hora de início)\n", cutoff.Local().Format("2006-01-02 15:04"))
	fmt.Fprintf(&sb, "  antes : %3d sessões, %5d turnos\n  depois: %3d sessões, %5d turnos\n", b.Sessions, b.Rep.Totals.Turns, a.Sessions, a.Rep.Totals.Turns)
	if a.Sessions < 3 || a.Rep.Totals.Turns < 150 || b.Sessions == 0 {
		sb.WriteString("  ⚠ amostra pequena: use mais sessões 'depois' antes de tirar conclusões (as sessões variam muito de tamanho).\n")
	}

	medB, _, _, _, _ := b.Ctx.Summary()
	medA, _, _, _, _ := a.Ctx.Summary()
	ms := []metric{
		{"turnos por sessão", div(b.Rep.Totals.Turns, b.Sessions), div(a.Rep.Totals.Turns, a.Sessions), "", false},
		{"contexto processado por turno", div(b.Rep.Totals.Input+b.Rep.Totals.CacheCreate+b.Rep.Totals.CacheRead, b.Rep.Totals.Turns), div(a.Rep.Totals.Input+a.Rep.Totals.CacheCreate+a.Rep.Totals.CacheRead, a.Rep.Totals.Turns), "tok", false},
		{"saída do modelo por turno", div(b.Rep.Totals.Output, b.Rep.Totals.Turns), div(a.Rep.Totals.Output, a.Rep.Totals.Turns), "tok", false},
		{"resultados de ferramentas por turno", div(b.Rep.ResultTokens, b.Rep.Totals.Turns), div(a.Rep.ResultTokens, a.Rep.Totals.Turns), "tok", false},
		{"  · Read por turno", div(tt(b.Rep, "Read"), b.Rep.Totals.Turns), div(tt(a.Rep, "Read"), a.Rep.Totals.Turns), "tok", false},
		{"  · Bash por turno", div(tt(b.Rep, "Bash"), b.Rep.Totals.Turns), div(tt(a.Rep, "Bash"), a.Rep.Totals.Turns), "tok", false},
		{"leituras grandes sem offset/limit por sessão", div(b.Rep.BigReads, b.Sessions), div(a.Rep.BigReads, a.Sessions), "", false},
		{"% dos resultados já via tl", 100 * div(b.Rep.TLTokens, b.Rep.ResultTokens), 100 * div(a.Rep.TLTokens, a.Rep.ResultTokens), "%", true},
		{"economia ainda possível (% dos resultados)", 100 * div(b.Rep.Saved(), b.Rep.ResultTokens), 100 * div(a.Rep.Saved(), a.Rep.ResultTokens), "%", false},
		{"contexto fixo (mediana do 1º turno)", float64(medB), float64(medA), "tok", false},
	}
	fmt.Fprintf(&sb, "\n%-46s %11s %11s %9s\n", "métrica (por turno/sessão)", "antes", "depois", "variação")
	noAfter := a.Rep.Totals.Turns == 0
	for _, m := range ms {
		if noAfter {
			fmt.Fprintf(&sb, "%-46s %11s %11s %9s\n", m.name, num(m.b, m.unit), "–", "n/d")
			continue
		}
		fmt.Fprintf(&sb, "%-46s %11s %11s %9s\n", m.name, num(m.b, m.unit), num(m.a, m.unit), delta(m))
	}
	sb.WriteString("(✓ = na direção desejada; menor é melhor, exceto '% já via tl')\n")

	// what tl itself measured since the cutoff
	var raw, out, n, guards int
	for _, e := range evs {
		if e.TS.Before(cutoff) {
			continue
		}
		raw += e.RawTok
		out += e.OutTok
		n++
		if e.Cmd == "read-guard" {
			guards++
		}
	}
	fmt.Fprintf(&sb, "\nMEDIDO PELO PRÓPRIO tl desde o corte: %d execuções (%d bloqueios de Read)\n", n, guards)
	if n > 0 && raw > 0 {
		fmt.Fprintf(&sb, "  bruto %d → enviado %d tokens: economia líquida %d (%.0f%%)\n", raw, out, raw-out, 100*float64(raw-out)/float64(raw))
	} else {
		sb.WriteString("  nenhuma execução registrada ainda: o hook/CLI não foi usado (abra uma sessão nova e use normalmente).\n")
	}
	return sb.String()
}

func tt(r *Report, tool string) int {
	if t := r.Tools[tool]; t != nil {
		return t.Tokens
	}
	return 0
}

func num(v float64, unit string) string {
	switch unit {
	case "%":
		return fmt.Sprintf("%.1f%%", v)
	default:
		if v >= 100 {
			return fmt.Sprintf("%.0f", v)
		}
		return fmt.Sprintf("%.1f", v)
	}
}

func delta(m metric) string {
	if m.b == 0 {
		return "n/d"
	}
	p := 100 * (m.a - m.b) / m.b
	good := p < 0
	if m.higherBetter {
		good = p > 0
	}
	mark := ""
	if p != 0 && good {
		mark = " ✓"
	}
	return fmt.Sprintf("%+.0f%%%s", p, mark)
}
