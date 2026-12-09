package ctxaudit

import (
	"fmt"
	"sort"
	"strings"

	"github.com/josinaldojr/tokenlean/internal/audit"
)

func bare(s string) string {
	if i := strings.LastIndex(s, ":"); i >= 0 {
		return s[i+1:]
	}
	return s
}

// Format renders the fixed-context report in pt-BR.
func Format(items []Item, st *audit.CtxStats) string {
	if st == nil {
		st = &audit.CtxStats{}
	}
	// canonical order: the report must not depend on how the inventory was collected
	items = append([]Item{}, items...)
	sort.SliceStable(items, func(i, j int) bool {
		a, b := items[i], items[j]
		if a.Kind != b.Kind {
			return a.Kind < b.Kind
		}
		if a.Name != b.Name {
			return a.Name < b.Name
		}
		if a.Path != b.Path {
			return a.Path < b.Path
		}
		if a.Tokens != b.Tokens {
			return a.Tokens < b.Tokens
		}
		return a.Lines < b.Lines
	})
	var b strings.Builder
	median, min, max, share, tokenTurns := st.Summary()
	var processed, turns int
	for _, bl := range st.Baselines {
		processed += bl.Sum
		turns += bl.Turns
	}

	fmt.Fprintf(&b, "CONTEXTO FIXO REAL (1º turno de %d sessões nos transcripts)\n", len(st.Baselines))
	if len(st.Baselines) == 0 {
		b.WriteString("  sem transcripts para medir\n")
	} else {
		fmt.Fprintf(&b, "  mediana %d · mín %d · máx %d tokens\n", median, min, max)
		fmt.Fprintf(&b, "  relido a cada turno: %d turnos × baseline = %d tokens-turno = %.0f%% de todo o contexto processado\n", turns, tokenTurns, share)
	}

	// inventory by kind
	byKind := map[string]int{}
	var known int
	for _, it := range items {
		byKind[it.Kind] += it.Tokens
		known += it.Tokens
	}
	fmt.Fprintf(&b, "\nINVENTÁRIO EDITÁVEL (estimado, bytes/4): %d tokens\n", known)
	var kinds []string
	for k := range byKind {
		kinds = append(kinds, k)
	}
	sort.Slice(kinds, func(i, j int) bool {
		return byKind[kinds[i]] > byKind[kinds[j]] || (byKind[kinds[i]] == byKind[kinds[j]] && kinds[i] < kinds[j])
	})
	for _, k := range kinds {
		n := 0
		for _, it := range items {
			if it.Kind == k {
				n++
			}
		}
		fmt.Fprintf(&b, "  %-24s %3d itens %7d tokens\n", k, n, byKind[k])
	}
	if median > 0 {
		fmt.Fprintf(&b, "  → %.0f%% do baseline é explicado por arquivos; o resto (~%d tokens) é prompt do sistema, ferramentas nativas,\n    schemas de MCP/plugins e skills embutidas, que não vêm de arquivos seus.\n", 100*float64(known)/float64(median), max0(median-known))
	}

	// biggest items
	sorted := append([]Item{}, items...)
	sort.Slice(sorted, func(i, j int) bool {
		a, b := sorted[i], sorted[j]
		if a.Tokens != b.Tokens {
			return a.Tokens > b.Tokens
		}
		if a.Kind != b.Kind {
			return a.Kind < b.Kind
		}
		if a.Name != b.Name {
			return a.Name < b.Name
		}
		return a.Path < b.Path
	})
	fmt.Fprintf(&b, "\nMAIORES ITENS\n")
	for i, it := range sorted {
		if i >= 6 || it.Tokens == 0 {
			break
		}
		fmt.Fprintf(&b, "  %6d  %-22s %s\n", it.Tokens, it.Kind, it.Name)
	}

	// usage cross-check
	used := map[string]bool{}
	for s := range st.Skills {
		used[bare(s)] = true
	}
	var unused []string
	unusedTok := 0
	for _, it := range items {
		if strings.HasPrefix(it.Kind, "skill") && !used[bare(it.Name)] {
			unused = append(unused, it.Name)
			unusedTok += it.Tokens
		}
	}
	sort.Strings(unused)
	fmt.Fprintf(&b, "\nUSO (nos transcripts analisados)\n  skills invocadas: %d distintas", len(st.Skills))
	if len(st.Skills) > 0 {
		var top []string
		for k, v := range st.Skills {
			top = append(top, fmt.Sprintf("%s×%d", k, v))
		}
		sort.Strings(top)
		fmt.Fprintf(&b, " (%s)", strings.Join(top, ", "))
	}
	b.WriteString("\n")
	if len(st.MCP) > 0 {
		var ms []string
		for k, v := range st.MCP {
			ms = append(ms, fmt.Sprintf("%s×%d", k, v))
		}
		sort.Strings(ms)
		fmt.Fprintf(&b, "  servidores MCP com chamadas: %s\n", strings.Join(ms, ", "))
	}
	var cfg []string
	for _, it := range items {
		if it.Kind == "mcp" {
			cfg = append(cfg, it.Name)
		}
	}
	if len(cfg) > 0 {
		fmt.Fprintf(&b, "  MCP configurados em arquivos: %s\n", strings.Join(cfg, ", "))
	}

	// suggestions
	var tips []string
	if len(unused) > 0 && processed > 0 {
		saved := unusedTok * turns
		tips = append(tips, fmt.Sprintf("%d skills instaladas nunca foram invocadas (%s): suas descrições somam ~%d tokens por turno; removê-las poupa ~%d tokens-turno (%.1f%% do contexto processado).",
			len(unused), strings.Join(first(unused, 6), ", "), unusedTok, saved, 100*float64(saved)/float64(processed)))
	}
	for _, it := range items {
		switch {
		case strings.HasPrefix(it.Kind, "instruç") && it.Tokens > 1500, it.Kind == "regras" && it.Tokens > 1500:
			tips = append(tips, fmt.Sprintf("%s (%s) tem ~%d tokens e é relido a cada turno: enxugue ou mova detalhes para skills (carregadas sob demanda).", it.Name, it.Path, it.Tokens))
		case it.Kind == "memória" && it.Lines > 150:
			tips = append(tips, fmt.Sprintf("MEMORY.md tem %d linhas (o índice é carregado a cada sessão): consolide entradas.", it.Lines))
		case strings.HasPrefix(it.Kind, "skill") && it.Tokens > 400:
			tips = append(tips, fmt.Sprintf("skill %q: descrição/frontmatter de ~%d tokens; encurte a descrição.", it.Name, it.Tokens))
		}
	}
	if share >= 20 {
		tips = append(tips, fmt.Sprintf("o contexto fixo é %.0f%% de tudo que o modelo processou: reduzir turnos (sessões focadas, /clear entre tarefas, menos idas e vindas) corta esse custo mais do que qualquer filtro de saída.", share))
	}
	fmt.Fprintf(&b, "\nSUGESTÕES\n")
	if len(tips) == 0 {
		b.WriteString("  nada acionável no inventário editável.\n")
	}
	for _, t := range tips {
		fmt.Fprintf(&b, "  • %s\n", t)
	}
	b.WriteString("\nLimites: tokens de arquivos são estimados (bytes/4); schemas de MCP/plugins e o prompt do sistema não são medidos individualmente.\n")
	return b.String()
}

func max0(n int) int {
	if n < 0 {
		return 0
	}
	return n
}

func first(s []string, n int) []string {
	if len(s) > n {
		return append(append([]string{}, s[:n]...), fmt.Sprintf("+%d", len(s)-n))
	}
	return s
}
