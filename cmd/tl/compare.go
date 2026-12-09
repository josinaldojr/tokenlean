package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/josinaldojr/tokenlean/internal/audit"
	"github.com/josinaldojr/tokenlean/internal/store"
)

var snapName = regexp.MustCompile(`^(?:baseline|snap)-(\d{8})-(\d{6})\.txt$`)

func snapshotsDir() string { return filepath.Join(store.Dir(), "snapshots") }

// parseCutoff accepts a date/time or the path/name of a snapshot file.
func parseCutoff(s string) (time.Time, error) {
	if m := snapName.FindStringSubmatch(filepath.Base(s)); m != nil {
		return time.ParseInLocation("20060102150405", m[1]+m[2], time.Local)
	}
	for _, l := range []string{time.RFC3339, "2006-01-02T15:04", "2006-01-02 15:04", "2006-01-02"} {
		if t, err := time.ParseInLocation(l, s, time.Local); err == nil {
			return t, nil
		}
	}
	return time.Time{}, fmt.Errorf("data inválida %q (use 2026-12-09, 2026-12-09T14:30 ou o arquivo de uma foto)", s)
}

func latestSnapshot() (string, bool) {
	ms, _ := filepath.Glob(filepath.Join(snapshotsDir(), "*.txt"))
	var best string
	for _, m := range ms {
		if snapName.MatchString(filepath.Base(m)) && filepath.Base(m) > filepath.Base(best) {
			best = m
		}
	}
	return best, best != ""
}

// cmdCompare: tl compare [--since <data|foto>] [--project]
func cmdCompare(a []string) int {
	since, project := "", false
	for i := 0; i < len(a); i++ {
		switch a[i] {
		case "--project":
			project = true
		case "--since":
			if i+1 >= len(a) {
				fmt.Fprintln(os.Stderr, "tl: falta valor para --since")
				return 2
			}
			since = a[i+1]
			i++
		default:
			since = a[i] // aceita a foto como argumento posicional
		}
	}
	if since == "" {
		p, ok := latestSnapshot()
		if !ok {
			fmt.Fprintln(os.Stderr, "tl: nenhuma foto encontrada; rode `tl snapshot` ou use --since 2026-12-09")
			return 1
		}
		since = p
		fmt.Fprintf(os.Stderr, "(usando a foto mais recente: %s)\n", filepath.Base(p))
	}
	cutoff, err := parseCutoff(since)
	if err != nil {
		fmt.Fprintln(os.Stderr, "tl:", err)
		return 2
	}
	home, _ := os.UserHomeDir()
	pattern := filepath.Join(home, ".claude", "projects", "*", "*.jsonl")
	if project {
		cwd, _ := os.Getwd()
		pattern = filepath.Join(projectDir(cwd), "*.jsonl")
	}
	files, _ := filepath.Glob(pattern)
	if len(files) == 0 {
		fmt.Fprintln(os.Stderr, "tl: nenhum transcript em", pattern)
		return 1
	}
	sort.Strings(files)
	before, after := audit.Compare(files, cutoff)
	fmt.Print(audit.FormatCompare(before, after, cutoff, store.Events()))
	return 0
}

// cmdSnapshot saves audit + context + stats as a dated reference point for `tl compare`.
func cmdSnapshot() int {
	self, err := os.Executable()
	if err != nil {
		fmt.Fprintln(os.Stderr, "tl:", err)
		return 1
	}
	_ = os.MkdirAll(snapshotsDir(), 0o755)
	now := time.Now()
	path := filepath.Join(snapshotsDir(), "snap-"+now.Format("20060102-150405")+".txt")
	var b strings.Builder
	fmt.Fprintf(&b, "# tokenlean snapshot %s\n", now.Format("2006-01-02 15:04:05"))
	for _, sec := range [][]string{{"audit", "--everything"}, {"context"}, {"stats"}} {
		fmt.Fprintf(&b, "\n## tl %s\n", strings.Join(sec, " "))
		out, _ := exec.Command(self, sec...).CombinedOutput()
		b.Write(out)
	}
	if err := os.WriteFile(path, []byte(b.String()), 0o644); err != nil {
		fmt.Fprintln(os.Stderr, "tl:", err)
		return 1
	}
	fmt.Println("foto salva em", path)
	return 0
}
