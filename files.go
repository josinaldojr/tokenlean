package main

import (
	"bytes"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/josinaldojr/tokenlean/internal/outline"
	"github.com/josinaldojr/tokenlean/internal/store"
)

const wholeFileLimit = 120 // files up to this many lines are printed whole by `tl read`

func load(path string) (src []byte, lines []string, err error) {
	src, err = os.ReadFile(path)
	if err != nil {
		return nil, nil, err
	}
	if bytes.IndexByte(src, 0) >= 0 {
		return nil, nil, fmt.Errorf("%s: arquivo binário", path)
	}
	lines = strings.Split(strings.ReplaceAll(string(src), "\r\n", "\n"), "\n")
	if len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return src, lines, nil
}

func numbered(lines []string, from, to int) string {
	if from < 1 {
		from = 1
	}
	if to > len(lines) {
		to = len(lines)
	}
	var b strings.Builder
	for i := from; i <= to; i++ {
		fmt.Fprintf(&b, "%d\t%s\n", i, lines[i-1])
	}
	return strings.TrimRight(b.String(), "\n")
}

func finish(cmd, out string, src []byte) {
	fmt.Println(out)
	store.Record(store.Event{TS: time.Now(), Cmd: cmd, RawTok: store.Tokens(string(src)), OutTok: store.Tokens(out)})
}

func cmdOutline(files []string) int {
	if len(files) == 0 {
		fmt.Fprintln(os.Stderr, "uso: tl outline <arquivo>...")
		return 2
	}
	code := 0
	for _, p := range files {
		src, lines, err := load(p)
		if err != nil {
			fmt.Fprintln(os.Stderr, "tl:", err)
			code = 1
			continue
		}
		syms, ok := outline.Parse(p, src)
		if !ok {
			fmt.Printf("%s (%d linhas): outline não suportado para esta extensão; use `tl read --lines a-b`\n", p, len(lines))
			continue
		}
		outline.TrimEnds(syms, lines)
		finish("outline", outline.Render(p, syms, len(lines)), src)
	}
	return code
}

func parseRange(s string) (int, int, error) {
	a, b, found := strings.Cut(strings.Replace(s, ":", "-", 1), "-")
	from, err := strconv.Atoi(strings.TrimSpace(a))
	if err != nil {
		return 0, 0, fmt.Errorf("intervalo inválido %q (use 10-40)", s)
	}
	to := from
	if found && strings.TrimSpace(b) != "" {
		if to, err = strconv.Atoi(strings.TrimSpace(b)); err != nil {
			return 0, 0, fmt.Errorf("intervalo inválido %q (use 10-40)", s)
		}
	}
	return from, to, nil
}

// cmdRead prints only what was asked for: symbols, a line range, or (small file) everything.
func cmdRead(a []string) int {
	var path, lineRange string
	var symbols []string
	full := false
	for i := 0; i < len(a); i++ {
		switch a[i] {
		case "--full":
			full = true
		case "--lines", "--symbol":
			if i+1 >= len(a) {
				fmt.Fprintln(os.Stderr, "tl: falta valor para", a[i])
				return 2
			}
			if a[i] == "--lines" {
				lineRange = a[i+1]
			} else {
				symbols = append(symbols, a[i+1])
			}
			i++
		default:
			path = a[i]
		}
	}
	if path == "" {
		fmt.Fprintln(os.Stderr, "uso: tl read <arquivo> [--symbol Nome]... [--lines 10-40] [--full]")
		return 2
	}
	src, lines, err := load(path)
	if err != nil {
		fmt.Fprintln(os.Stderr, "tl:", err)
		return 1
	}
	switch {
	case lineRange != "":
		from, to, err := parseRange(lineRange)
		if err != nil {
			fmt.Fprintln(os.Stderr, "tl:", err)
			return 2
		}
		finish("read", numbered(lines, from, to), src)
	case len(symbols) > 0:
		syms, ok := outline.Parse(path, src)
		if !ok {
			fmt.Fprintf(os.Stderr, "tl: --symbol não suportado para %s; use --lines\n", path)
			return 1
		}
		outline.TrimEnds(syms, lines)
		var parts []string
		for _, name := range symbols {
			found := outline.Find(syms, name)
			if len(found) == 0 {
				fmt.Fprintf(os.Stderr, "tl: símbolo %q não encontrado em %s (veja `tl outline %s`)\n", name, path, path)
				return 1
			}
			for _, s := range found {
				parts = append(parts, fmt.Sprintf("// %s:%d-%d  %s\n%s", path, s.Start, s.End, s.Name, numbered(lines, s.Start, s.End)))
			}
		}
		finish("read", strings.Join(parts, "\n\n"), src)
	case full || len(lines) <= wholeFileLimit:
		finish("read", numbered(lines, 1, len(lines)), src)
	default:
		syms, ok := outline.Parse(path, src)
		hint := fmt.Sprintf("[tl] arquivo grande (%d linhas). Peça trechos: tl read %s --symbol <nome> | --lines a-b | --full", len(lines), path)
		if !ok {
			finish("read", numbered(lines, 1, 40)+"\n… [primeiras 40 linhas]\n"+hint, src)
			break
		}
		outline.TrimEnds(syms, lines)
		finish("read", outline.Render(path, syms, len(lines))+"\n"+hint, src)
	}
	return 0
}
