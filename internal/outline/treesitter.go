//go:build treesitter

package outline

import (
	"strings"

	ts "github.com/odvcencio/gotreesitter"
	"github.com/odvcencio/gotreesitter/grammars/c_sharp"
	"github.com/odvcencio/gotreesitter/grammars/java"
	"github.com/odvcencio/gotreesitter/grammars/python"
	"github.com/odvcencio/gotreesitter/grammars/tsx"
	"github.com/odvcencio/gotreesitter/grammars/typescript"
)

// kind of a declaration node.
type nodeKind int

const (
	kScope nodeKind = iota + 1 // class-like: opens a naming scope
	kLeaf                      // function-like: body is not descended into
	kPass                      // emitted, children keep the enclosing scope (namespaces, nested defs)
)

type grammar struct {
	lang     func() *ts.Language
	nodes    map[string]nodeKind
	comments map[string]bool // node types that attach to the declaration below
	wrappers map[string]bool // parent nodes whose range should be used (export, decorators)
	vars     bool            // `const f = () => {}` counts as a function
}

var grammars = map[string]*grammar{}

func init() {
	javaG := &grammar{lang: java.Language, comments: set("line_comment", "block_comment"), nodes: map[string]nodeKind{
		"class_declaration": kScope, "interface_declaration": kScope, "enum_declaration": kScope,
		"record_declaration": kScope, "annotation_type_declaration": kScope,
		"method_declaration": kLeaf, "constructor_declaration": kLeaf,
	}}
	csG := &grammar{lang: c_sharp.Language, comments: set("comment"), nodes: map[string]nodeKind{
		"namespace_declaration": kPass, "file_scoped_namespace_declaration": kPass,
		"class_declaration": kScope, "interface_declaration": kScope, "struct_declaration": kScope,
		"enum_declaration": kScope, "record_declaration": kScope, "record_struct_declaration": kScope,
		"method_declaration": kLeaf, "constructor_declaration": kLeaf, "property_declaration": kLeaf,
		"destructor_declaration": kLeaf, "delegate_declaration": kLeaf,
	}}
	tsNodes := map[string]nodeKind{
		"class_declaration": kScope, "abstract_class_declaration": kScope, "interface_declaration": kScope,
		"enum_declaration": kScope, "internal_module": kScope,
		"function_declaration": kLeaf, "generator_function_declaration": kLeaf, "type_alias_declaration": kLeaf,
		"method_definition": kLeaf, "method_signature": kLeaf, "abstract_method_signature": kLeaf,
	}
	tsG := &grammar{lang: typescript.Language, comments: set("comment"), wrappers: set("export_statement"), vars: true, nodes: tsNodes}
	tsxG := &grammar{lang: tsx.Language, comments: set("comment"), wrappers: set("export_statement"), vars: true, nodes: tsNodes}
	pyG := &grammar{lang: python.Language, wrappers: set("decorated_definition"), nodes: map[string]nodeKind{
		"class_definition": kScope, "function_definition": kPass,
	}}
	for ext, g := range map[string]*grammar{".java": javaG, ".cs": csG, ".csx": csG, ".ts": tsG, ".mts": tsG, ".cts": tsG, ".tsx": tsxG, ".py": pyG} {
		grammars[ext] = g
		astExts = append(astExts, ext)
	}
	astBackend = parseAST
}

func set(keys ...string) map[string]bool {
	m := map[string]bool{}
	for _, k := range keys {
		m[k] = true
	}
	return m
}

// walker carries the per-file state of one AST walk.
type walker struct {
	g     *grammar
	lang  *ts.Language
	src   []byte
	lines []string
	out   []Symbol
}

func parseAST(ext string, src []byte) ([]Symbol, bool) {
	g, ok := grammars[ext]
	if !ok {
		return nil, false
	}
	lang := g.lang()
	tree, err := ts.NewParser(lang).Parse(src)
	if err != nil || tree == nil {
		return nil, false
	}
	defer tree.Release()
	w := &walker{g: g, lang: lang, src: src, lines: strings.Split(strings.ReplaceAll(string(src), "\r\n", "\n"), "\n")}
	w.visit(tree.RootNode(), "")
	TrimEnds(w.out, w.lines)
	return w.out, true
}

func (w *walker) visit(n *ts.Node, scope string) {
	for i := 0; i < n.ChildCount(); i++ {
		c := n.Child(i)
		if c == nil {
			continue
		}
		typ := c.Type(w.lang)
		kind, isDecl := w.g.nodes[typ]
		if w.g.vars && (typ == "lexical_declaration" || typ == "variable_declaration") {
			w.arrowVars(c, n, scope)
			continue
		}
		if !isDecl {
			w.visit(c, scope)
			continue
		}
		name := w.name(c)
		if name == "" {
			w.visit(c, scope)
			continue
		}
		full := name
		if scope != "" {
			full = scope + "." + name
		}
		w.emit(c, n, i, full, name)
		switch kind {
		case kScope:
			w.visit(c, full)
		case kPass:
			w.visit(c, scope)
		}
	}
}

// arrowVars handles `const f = (...) => {...}` / `const f = function () {...}`.
func (w *walker) arrowVars(decl, parent *ts.Node, scope string) {
	for i := 0; i < decl.ChildCount(); i++ {
		d := decl.Child(i)
		if d == nil || d.Type(w.lang) != "variable_declarator" {
			continue
		}
		v := d.ChildByFieldName("value", w.lang)
		if v == nil {
			continue
		}
		if t := v.Type(w.lang); t != "arrow_function" && t != "function_expression" && t != "function" {
			continue
		}
		nm := d.ChildByFieldName("name", w.lang)
		if nm == nil {
			continue
		}
		name := nm.Text(w.src)
		full := name
		if scope != "" {
			full = scope + "." + name
		}
		w.emit(decl, parent, indexOf(parent, decl), full, name)
	}
}

func indexOf(parent, child *ts.Node) int {
	for i := 0; i < parent.ChildCount(); i++ {
		if parent.Child(i) == child {
			return i
		}
	}
	return 0
}

func (w *walker) name(n *ts.Node) string {
	if nm := n.ChildByFieldName("name", w.lang); nm != nil {
		return strings.TrimSpace(nm.Text(w.src))
	}
	return ""
}

// emit records a symbol. The range widens to the wrapper (export/decorators) and to the
// directly attached comment block, matching what the heuristic backend reports.
func (w *walker) emit(n, parent *ts.Node, idx int, full, bare string) {
	top := n
	if parent != nil && w.g.wrappers[parent.Type(w.lang)] {
		top = parent
	}
	start := int(top.StartPoint().Row) + 1
	end := int(n.EndPoint().Row) + 1
	if top != n {
		if e := int(top.EndPoint().Row) + 1; e > end {
			end = e
		}
	}
	// attached comments: contiguous siblings right above `top`
	holder, pos := parent, idx
	if top != n && holder != nil {
		if p := holder.Parent(); p != nil {
			pos = indexOf(p, holder)
			holder = p
		}
	}
	if holder != nil && w.g.comments != nil {
		row := start - 1
		for j := pos - 1; j >= 0; j-- {
			s := holder.Child(j)
			if s == nil || !w.g.comments[s.Type(w.lang)] || int(s.EndPoint().Row)+1 < row-0 && int(s.EndPoint().Row)+1 != row-1 {
				break
			}
			if int(s.EndPoint().Row)+1 < row-1 {
				break
			}
			row = int(s.StartPoint().Row) + 1
			start = row
		}
	}
	decl := start
	if nm := n.ChildByFieldName("name", w.lang); nm != nil {
		decl = int(nm.StartPoint().Row) + 1
	}
	if decl < 1 || decl > len(w.lines) {
		return
	}
	w.out = append(w.out, Symbol{
		Name: full, Text: trunc(w.lines[decl-1], 110), Start: start, End: end,
		Indent: indentOf(w.lines[decl-1]), decl: decl,
	})
	_ = bare
}
