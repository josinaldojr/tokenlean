package main

import (
	"encoding/json"
	"fmt"
	"os"

	"github.com/josinaldojr/tokenlean/internal/bench"
)

// cmdBench runs the deterministic scenario benchmark. Exit code 1 when any scenario
// loses critical information or misses its saving threshold.
func cmdBench(a []string) int {
	rs := bench.RunAll()
	t := bench.Sum(rs)
	if len(a) > 0 && a[0] == "--json" {
		type row struct {
			Name      string  `json:"name"`
			Kind      string  `json:"kind"`
			RawTokens int     `json:"raw_tokens"`
			Tokens    int     `json:"lean_tokens"`
			Saving    float64 `json:"saving"`
			Kept      int     `json:"kept"`
			Total     int     `json:"critical"`
			OK        bool    `json:"ok"`
		}
		out := struct {
			Scenarios []row        `json:"scenarios"`
			Totals    bench.Totals `json:"totals"`
		}{Totals: t}
		for _, r := range rs {
			out.Scenarios = append(out.Scenarios, row{r.Name, r.Kind, r.RawTokens, r.Tokens, r.Saving, r.Kept, r.Total, r.OK()})
		}
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		_ = enc.Encode(out)
	} else {
		fmt.Print(bench.Format(rs))
		fmt.Println("\nTokens estimados em bytes/4. Cenários sintéticos e reproduzíveis: mede a compressão e")
		fmt.Println("a retenção de informação crítica, não o consumo de uma sessão real (use `tl audit`/`tl compare`).")
	}
	if t.Pass != t.Scenarios || t.Kept != t.Critical {
		return 1
	}
	return 0
}
