package main

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/josinaldojr/tokenlean/internal/audit"
	"github.com/josinaldojr/tokenlean/internal/ctxaudit"
)

// cmdContext: tl context [--project]  — audits the fixed context (default: transcripts of all projects).
func cmdContext(a []string) int {
	project := false
	for _, x := range a {
		if x == "--project" {
			project = true
		}
	}
	home, _ := os.UserHomeDir()
	cwd, _ := os.Getwd()
	pattern := filepath.Join(home, ".claude", "projects", "*", "*.jsonl")
	if project {
		pattern = filepath.Join(projectDir(cwd), "*.jsonl")
	}
	files, _ := filepath.Glob(pattern)
	stats := audit.NewCtx()
	perProject := map[string]*audit.CtxStats{}
	for _, f := range files {
		fh, err := os.Open(f)
		if err != nil {
			continue
		}
		s := audit.AnalyzeContext(fh)
		fh.Close()
		stats.Add(s)
		name := strings.TrimPrefix(filepath.Base(filepath.Dir(f)), "C--Users-"+filepath.Base(home)+"-")
		if perProject[name] == nil {
			perProject[name] = audit.NewCtx()
		}
		perProject[name].Add(s)
	}
	if len(files) == 0 {
		fmt.Fprintln(os.Stderr, "tl: nenhum transcript em", pattern)
	}
	fmt.Print(ctxaudit.Format(ctxaudit.Inventory(cwd, home), stats))
	if len(perProject) > 1 {
		type row struct {
			name   string
			n, med int
		}
		var rows []row
		for k, v := range perProject {
			med, _, _, _, _ := v.Summary()
			rows = append(rows, row{k, len(v.Baselines), med})
		}
		sort.Slice(rows, func(i, j int) bool {
			return rows[i].med > rows[j].med || (rows[i].med == rows[j].med && rows[i].name < rows[j].name)
		})
		fmt.Println("\nBASELINE POR PROJETO (mediana do 1º turno)")
		for _, r := range rows {
			fmt.Printf("  %7d  %2d sessões  %s\n", r.med, r.n, r.name)
		}
		fmt.Println("  (diferenças entre projetos indicam o peso de MCPs/plugins/instruções locais; o piso é o custo base do Claude Code)")
	}
	return 0
}
