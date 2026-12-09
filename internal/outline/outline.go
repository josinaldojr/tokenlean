// Package outline extracts a symbol map (name + line range) from source files.
// Go uses the real AST; other languages use indentation/brace-aware heuristics.
package outline

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"sort"
	"strings"
)

// Symbol is one declaration. Start/End are 1-based inclusive line numbers.
// Start includes leading doc comments / annotations / decorators.
type Symbol struct {
	Name       string // qualified, e.g. Server.Start
	Text       string // trimmed declaration line, shown in the outline
	Start, End int
	Indent     int
	decl       int // line of the declaration itself
}

// Parse returns the symbols of a file. ok=false means the language is unsupported.
func Parse(path string, src []byte) (syms []Symbol, ok bool) {
	lines := strings.Split(strings.ReplaceAll(string(src), "\r\n", "\n"), "\n")
	ext := strings.ToLower(filepath.Ext(path))
	if ext == ".go" {
		return parseGo(path, src, lines)
	}
	if ext == ".md" || ext == ".markdown" {
		syms = parseMarkdown(lines)
		fillEnds(syms, lines, "indent")
		TrimEnds(syms, lines)
		return syms, true
	}
	lg, found := langs[ext]
	if !found {
		lg, found = langByName(filepath.Base(path))
	}
	if !found {
		return nil, false
	}
	if astEnabled() {
		if s, ok := astBackend(ext, src); ok {
			return s, true
		}
	}
	syms = parseLang(lines, lg)
	fillEnds(syms, lines, lg.ends)
	TrimEnds(syms, lines)
	return syms, true
}

// Supported lists the extensions Parse understands.
func Supported() []string {
	out := []string{".go", ".md", ".markdown"}
	for e := range langs {
		out = append(out, e)
	}
	sort.Strings(out)
	return out
}

// Find returns symbols matching name: exact (qualified or bare), else case-insensitive substring.
func Find(syms []Symbol, name string) []Symbol {
	var out []Symbol
	for _, s := range syms {
		bare := s.Name
		if i := strings.LastIndexAny(bare, ".:"); i >= 0 {
			bare = bare[i+1:]
		}
		if s.Name == name || bare == name {
			out = append(out, s)
		}
	}
	if len(out) > 0 {
		return out
	}
	low := strings.ToLower(name)
	for _, s := range syms {
		if strings.Contains(strings.ToLower(s.Name), low) {
			out = append(out, s)
		}
	}
	return out
}

// Render formats an outline: one line per symbol with its line range, nested by containment.
func Render(path string, syms []Symbol, total int) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s (%d linhas, %d símbolos)\n", path, total, len(syms))
	var stack []int // End lines of open ancestors
	for _, s := range syms {
		for len(stack) > 0 && stack[len(stack)-1] < s.Start {
			stack = stack[:len(stack)-1]
		}
		fmt.Fprintf(&b, "%5d-%-5d %s%s\n", s.Start, s.End, strings.Repeat("  ", len(stack)), s.Text)
		stack = append(stack, s.End)
	}
	return strings.TrimRight(b.String(), "\n")
}

func trunc(s string, n int) string {
	s = strings.TrimSpace(s)
	if len(s) > n {
		return s[:n] + "…"
	}
	return s
}

// TrimEnds drops trailing blank lines from ranges (needs the source lines).
func TrimEnds(syms []Symbol, lines []string) {
	for i := range syms {
		for syms[i].End > syms[i].Start && syms[i].End <= len(lines) && strings.TrimSpace(lines[syms[i].End-1]) == "" {
			syms[i].End--
		}
	}
}

// ---------- Go (AST) ----------

func parseGo(path string, src []byte, lines []string) ([]Symbol, bool) {
	fset := token.NewFileSet()
	f, _ := parser.ParseFile(fset, path, src, parser.ParseComments)
	if f == nil {
		return nil, false
	}
	line := func(p token.Pos) int { return fset.Position(p).Line }
	text := func(n int) string {
		if n >= 1 && n <= len(lines) {
			return trunc(lines[n-1], 110)
		}
		return ""
	}
	var out []Symbol
	for _, d := range f.Decls {
		switch d := d.(type) {
		case *ast.FuncDecl:
			start := d.Pos()
			if d.Doc != nil {
				start = d.Doc.Pos()
			}
			name := d.Name.Name
			if d.Recv != nil && len(d.Recv.List) > 0 {
				name = recvName(d.Recv.List[0].Type) + "." + name
			}
			out = append(out, Symbol{Name: name, Text: text(line(d.Pos())), Start: line(start), End: line(d.End())})
		case *ast.GenDecl:
			switch d.Tok {
			case token.TYPE:
				for _, sp := range d.Specs {
					ts := sp.(*ast.TypeSpec)
					start := ts.Pos()
					if d.Doc != nil && len(d.Specs) == 1 {
						start = d.Doc.Pos()
					} else if ts.Doc != nil {
						start = ts.Doc.Pos()
					}
					t := text(line(ts.Pos()))
					if d.Lparen.IsValid() {
						t = "type " + t
					}
					out = append(out, Symbol{Name: ts.Name.Name, Text: t, Start: line(start), End: line(ts.End())})
				}
			case token.CONST, token.VAR:
				var names []string
				for _, sp := range d.Specs {
					for _, n := range sp.(*ast.ValueSpec).Names {
						names = append(names, n.Name)
					}
				}
				if len(names) == 0 {
					continue
				}
				start := d.Pos()
				if d.Doc != nil {
					start = d.Doc.Pos()
				}
				shown := names
				if len(shown) > 4 {
					shown = append(append([]string{}, names[:4]...), "…")
				}
				t := d.Tok.String() + " " + strings.Join(shown, ", ")
				if d.Lparen.IsValid() {
					t = d.Tok.String() + " (" + strings.Join(shown, ", ") + ")"
				}
				out = append(out, Symbol{Name: names[0], Text: t, Start: line(start), End: line(d.End())})
			}
		}
	}
	return sanitize(out, len(lines)), true
}

// sanitize drops or clamps symbols with impossible positions (the Go parser can produce them on broken code).
func sanitize(in []Symbol, total int) []Symbol {
	out := in[:0]
	for _, s := range in {
		if s.Name == "" || s.Start < 1 || s.Start > total {
			continue
		}
		if s.End < s.Start {
			s.End = s.Start
		}
		if s.End > total {
			s.End = total
		}
		out = append(out, s)
	}
	return out
}

func recvName(e ast.Expr) string {
	switch t := e.(type) {
	case *ast.StarExpr:
		return recvName(t.X)
	case *ast.IndexExpr:
		return recvName(t.X)
	case *ast.IndexListExpr:
		return recvName(t.X)
	case *ast.Ident:
		return t.Name
	}
	return "?"
}
