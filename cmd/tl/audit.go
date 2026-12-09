package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"time"

	"github.com/josinaldojr/tokenlean/internal/audit"
)

var nonAlnum = regexp.MustCompile(`[^A-Za-z0-9]`)

// projectDir maps a working directory to Claude Code's transcript folder name.
func projectDir(cwd string) string {
	h, _ := os.UserHomeDir()
	return filepath.Join(h, ".claude", "projects", nonAlnum.ReplaceAllString(cwd, "-"))
}

// cmdAudit: tl audit [--last N | --all | --everything] [arquivo.jsonl...]
func cmdAudit(a []string) int {
	last, all, every := 1, false, false
	var files []string
	for i := 0; i < len(a); i++ {
		switch a[i] {
		case "--all":
			all = true
		case "--everything":
			every = true
		case "--last":
			if i+1 >= len(a) {
				fmt.Fprintln(os.Stderr, "tl: falta valor para --last")
				return 2
			}
			n, err := strconv.Atoi(a[i+1])
			if err != nil || n < 1 {
				fmt.Fprintln(os.Stderr, "tl: --last precisa de um inteiro >= 1")
				return 2
			}
			last = n
			i++
		default:
			files = append(files, a[i])
		}
	}
	if len(files) == 0 {
		var pattern string
		if every {
			h, _ := os.UserHomeDir()
			pattern = filepath.Join(h, ".claude", "projects", "*", "*.jsonl")
		} else {
			cwd, _ := os.Getwd()
			pattern = filepath.Join(projectDir(cwd), "*.jsonl")
		}
		matches, _ := filepath.Glob(pattern)
		sort.Slice(matches, func(i, j int) bool {
			mi, mj := mtime(matches[i]), mtime(matches[j])
			return mi.After(mj) || (mi.Equal(mj) && matches[i] < matches[j])
		})
		if len(matches) == 0 {
			fmt.Fprintln(os.Stderr, "tl: nenhum transcript encontrado em", pattern)
			return 1
		}
		if !all && !every && len(matches) > last {
			matches = matches[:last]
		}
		files = matches
	}
	total := audit.New()
	for _, f := range files {
		fh, err := os.Open(f)
		if err != nil {
			fmt.Fprintln(os.Stderr, "tl:", err)
			continue
		}
		total.Add(audit.Analyze(fh))
		fh.Close()
	}
	fmt.Print(audit.Format(total))
	return 0
}

func mtime(p string) (t time.Time) {
	if st, err := os.Stat(p); err == nil {
		return st.ModTime()
	}
	return
}
