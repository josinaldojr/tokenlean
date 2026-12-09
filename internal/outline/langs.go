package outline

import (
	"regexp"
	"strings"
)

type rule struct {
	re      *regexp.Regexp
	topOnly bool // only at indent 0
	member  bool // only inside an open class/impl scope
	opens   bool // pushes a scope used to qualify members
	leaf    bool // its body is skipped (no nested symbols)
	noQual  bool // do not prefix with the enclosing scope
	noSemi  bool // ignore forward declarations ending in ';'
	nameGrp int  // capture group with the name (default 2)
	fix     func(string) string
	endFmt  string // block ends at the first later line matching this pattern (%s = symbol name)
}

type lang struct {
	rules []rule
	ends  string   // brace | indent | ruby | semi
	sq    bool     // single quotes delimit full strings (else: char literals only)
	doc   []string // line prefixes that attach to the declaration below (docs, annotations)
	cmt   []string // line-comment prefixes (never declarations)
}

func r(pat string) *regexp.Regexp { return regexp.MustCompile(pat) }

const typ = `[A-Za-z_][\w<>\[\],.?]*`

var (
	slashDoc = []string{"//", "/*", "*", "@"}
	slashCmt = []string{"//", "/*", "*"}
)

// memberRules builds method/constructor rules for Java-like languages given a modifier list.
func memberRules(mods string) []rule {
	return []rule{
		{re: r(`^(\s+)(?:(?:` + mods + `)\s+)+(?:<[^>]+>\s+)?` + typ + `\s+(\w+)\s*(?:<[^>]*>)?\s*\(`), member: true, leaf: true},
		{re: r(`^(\s+)(?:(?:` + mods + `)\s+)+([A-Z]\w*)\s*\(`), member: true, leaf: true},
		{re: r(`^(\s+)(?:<[^>]+>\s+)?(` + typ + `)\s+(\w+)\s*\([^;]*\)\s*(?:throws[^{]*)?\{\s*$`), member: true, leaf: true, nameGrp: 3},
	}
}

const (
	javaMods = `public|protected|private|static|final|abstract|synchronized|native|default|strictfp`
	csMods   = `public|internal|protected|private|static|virtual|override|abstract|async|sealed|extern|unsafe|new|partial|readonly|required`
)

func cleanImpl(s string) string {
	s = strings.TrimSpace(s)
	if strings.HasPrefix(s, "<") {
		if i := strings.Index(s, ">"); i >= 0 {
			s = strings.TrimSpace(s[i+1:])
		}
	}
	if i := strings.Index(s, " for "); i >= 0 {
		s = s[i+5:]
	}
	if i := strings.Index(s, " where"); i >= 0 {
		s = s[:i]
	}
	return strings.TrimSpace(s)
}

var langs = map[string]lang{}

func init() {
	ts := lang{ends: "brace", sq: true, doc: slashDoc, cmt: slashCmt, rules: []rule{
		{re: r(`^(\s*)(?:export\s+)?(?:default\s+)?(?:declare\s+)?(?:abstract\s+)?class\s+(\w+)`), topOnly: true, opens: true},
		{re: r(`^(\s*)(?:export\s+)?(?:declare\s+)?interface\s+(\w+)`), topOnly: true},
		{re: r(`^(\s*)(?:export\s+)?(?:declare\s+)?type\s+(\w+)\s*(?:<[^=]*>)?\s*=`), topOnly: true},
		{re: r(`^(\s*)(?:export\s+)?(?:declare\s+)?(?:const\s+)?enum\s+(\w+)`), topOnly: true},
		{re: r(`^(\s*)(?:export\s+)?(?:default\s+)?(?:async\s+)?function\*?\s*(\w+)`), topOnly: true, leaf: true},
		{re: r(`^(\s*)(?:export\s+)?(?:const|let|var)\s+(\w+)\s*(?::[^=]+)?=\s*(?:async\s*)?(?:\([^)]*\)|\w+)\s*(?::[^=]+)?=>`), topOnly: true, leaf: true},
		{re: r(`^(\s+)(?:(?:public|private|protected|static|readonly|override|async|get|set)\s+)*(\w+)\s*(?:<[^>]*>)?\([^)]*\)\s*(?::\s*[^{]+)?\{\s*$`), member: true, leaf: true},
	}}
	for _, e := range []string{".ts", ".tsx", ".js", ".jsx", ".mjs", ".cjs"} {
		langs[e] = ts
	}

	langs[".py"] = lang{ends: "indent", doc: []string{"#", "@"}, cmt: []string{"#"}, rules: []rule{
		{re: r(`^(\s*)class\s+(\w+)`), opens: true},
		{re: r(`^(\s*)(?:async\s+)?def\s+(\w+)`)},
	}}

	langs[".rs"] = lang{ends: "brace", doc: slashDoc, cmt: slashCmt, rules: []rule{
		{re: r(`^(\s*)(?:pub(?:\([^)]*\))?\s+)?(?:async\s+)?(?:unsafe\s+)?(?:const\s+)?fn\s+(\w+)`), leaf: true},
		{re: r(`^(\s*)(?:pub(?:\([^)]*\))?\s+)?(?:struct|enum|type)\s+(\w+)`), noSemi: true},
		{re: r(`^(\s*)(?:pub(?:\([^)]*\))?\s+)?mod\s+(\w+)`), opens: true, noSemi: true},
		{re: r(`^(\s*)(?:pub(?:\([^)]*\))?\s+)?(?:unsafe\s+)?trait\s+(\w+)`), opens: true},
		{re: r(`^(\s*)impl\b([^{;]*)`), opens: true, fix: cleanImpl},
	}}

	langs[".java"] = lang{ends: "brace", doc: slashDoc, cmt: slashCmt, rules: append([]rule{
		{re: r(`^(\s*)(?:(?:` + javaMods + `|sealed|non-sealed)\s+)*(?:class|interface|enum|record|@interface)\s+(\w+)`), opens: true},
	}, memberRules(javaMods)...)}

	csDoc := append(append([]string{}, slashDoc...), "[")
	langs[".cs"] = lang{ends: "brace", doc: csDoc, cmt: slashCmt, rules: append([]rule{
		{re: r(`^(\s*)namespace\s+([\w.]+)`), noQual: true},
		{re: r(`^(\s*)(?:(?:` + csMods + `|file)\s+)*(?:class|interface|struct|enum|record(?:\s+struct|\s+class)?)\s+(\w+)`), opens: true},
		{re: r(`^(\s+)(?:(?:` + csMods + `)\s+)+` + typ + `\s+(\w+)\s*(?:\{\s*(?:get|set|init)\b|=>)`), member: true, leaf: true},
	}, memberRules(csMods)...)}

	kt := lang{ends: "brace", doc: slashDoc, cmt: slashCmt, rules: []rule{
		{re: r(`^(\s*)(?:(?:public|private|protected|internal|abstract|open|sealed|data|enum|annotation|inner|value|fun)\s+)*(?:class|interface|object)\s+(\w+)`), opens: true},
		{re: r(`^(\s*)(?:(?:public|private|protected|internal|abstract|open|override|suspend|inline|operator|infix|tailrec|external|final)\s+)*fun\s+(?:<[^>]+>\s+)?(?:[\w.<>?]+\.)?(\w+)\s*\(`), leaf: true},
	}}
	langs[".kt"], langs[".kts"] = kt, kt

	langs[".php"] = lang{ends: "brace", sq: true, doc: slashDoc, cmt: append([]string{"#"}, slashCmt...), rules: []rule{
		{re: r(`^(\s*)(?:(?:abstract|final|readonly)\s+)*(?:class|interface|trait|enum)\s+(\w+)`), opens: true},
		{re: r(`^(\s*)(?:(?:public|protected|private|static|abstract|final)\s+)*function\s+&?(\w+)\s*\(`), leaf: true},
	}}

	langs[".rb"] = lang{ends: "ruby", doc: []string{"#"}, cmt: []string{"#"}, rules: []rule{
		{re: r(`^(\s*)(?:class|module)\s+([\w:]+)`), opens: true},
		{re: r(`^(\s*)def\s+(?:self\.)?(\w+[?!=]?)`)},
	}}

	cpp := lang{ends: "brace", doc: slashDoc, cmt: slashCmt, rules: []rule{
		{re: r(`^(\s*)(?:template\s*<[^>]*>\s*)?(?:class|struct|union|enum(?:\s+class)?|namespace)\s+(\w+)`), opens: true, noSemi: true},
		{re: r(`^()(?:[A-Za-z_][\w:<>,*&~\s]*?[\s*&])?(~?\w+(?:::~?\w+)*)\s*\([^;]*$`), topOnly: true, leaf: true},
		{re: r(`^(\s+)(?:(?:virtual|static|inline|explicit|constexpr|friend)\s+)*(?:[\w:<>,*&~]+\s+)+?(~?\w+)\s*\([^;]*\)\s*(?:const)?\s*(?:override|noexcept|final)?\s*\{\s*$`), member: true, leaf: true},
	}}
	for _, e := range []string{".c", ".h", ".cc", ".cpp", ".cxx", ".hpp", ".hh"} {
		langs[e] = cpp
	}

	langs[".swift"] = lang{ends: "brace", doc: slashDoc, cmt: slashCmt, rules: []rule{
		{re: r(`^(\s*)(?:(?:public|private|fileprivate|internal|open|final)\s+)*(?:class|struct|enum|protocol|extension|actor)\s+(\w+)`), opens: true},
		{re: r(`^(\s*)(?:(?:public|private|fileprivate|internal|open|final|static|class|override|mutating|@\w+)\s+)*func\s+(\w+)`), leaf: true},
		{re: r(`^(\s*)(?:(?:public|private|fileprivate|internal|open|required|convenience|override)\s+)*(init)\??\s*\(`), leaf: true},
	}}

	sh := lang{ends: "brace", sq: true, doc: []string{"#"}, cmt: []string{"#"}, rules: []rule{
		{re: r(`^(\s*)function\s+(\w[\w-]*)`), leaf: true},
		{re: r(`^(\s*)(\w[\w-]*)\s*\(\)\s*\{?`), leaf: true},
	}}
	for _, e := range []string{".sh", ".bash", ".zsh"} {
		langs[e] = sh
	}
	langs[".ps1"] = lang{ends: "brace", sq: true, doc: []string{"#"}, cmt: []string{"#"}, rules: []rule{
		{re: r(`(?i)^(\s*)function\s+([\w-]+)`), leaf: true},
	}}

	langs[".sql"] = lang{ends: "semi", cmt: []string{"--"}, rules: []rule{
		{re: r(`(?i)^(\s*)create\s+(?:or\s+replace\s+)?(?:temp(?:orary)?\s+)?(?:unique\s+)?(?:materialized\s+)?(?:table|view|function|procedure|index|trigger|type)\s+(?:if\s+not\s+exists\s+)?([\w."\[\]]+)`), leaf: true},
	}}

	// Config files: top-level keys only.
	yml := lang{ends: "indent", cmt: []string{"#"}, rules: []rule{
		{re: r(`^()([A-Za-z_][\w.-]*):`), topOnly: true},
	}}
	langs[".yml"], langs[".yaml"] = yml, yml
	langs[".toml"] = lang{ends: "indent", cmt: []string{"#"}, rules: []rule{
		{re: r(`^()\[+([^\]]+)\]+`), topOnly: true},
	}}
	langs[".json"] = lang{ends: "indent", rules: []rule{
		{re: r(`^( {2}|\t)"([^"]+)"\s*:`)},
	}}
}

// ---------- scanning ----------

var notMethod = map[string]bool{"if": true, "for": true, "while": true, "switch": true, "catch": true, "function": true, "return": true,
	"else": true, "with": true, "synchronized": true, "new": true, "using": true, "lock": true, "foreach": true, "sizeof": true, "typeof": true}

var stopFirst = map[string]bool{"return": true, "new": true, "throw": true, "else": true, "await": true, "yield": true,
	"case": true, "using": true, "goto": true, "break": true, "continue": true, "delete": true, "import": true, "package": true}

func firstWord(t string) string {
	i := 0
	for i < len(t) && (t[i] == '_' || t[i] >= 'a' && t[i] <= 'z' || t[i] >= 'A' && t[i] <= 'Z') {
		i++
	}
	return t[:i]
}

func indentOf(l string) int {
	n := 0
	for _, c := range l {
		switch c {
		case ' ':
			n++
		case '\t':
			n += 4
		default:
			return n
		}
	}
	return n
}

type scope struct {
	indent int
	name   string
}

func hasAnyPrefix(t string, ps []string) bool {
	for _, p := range ps {
		if strings.HasPrefix(t, p) {
			return true
		}
	}
	return false
}

// extendUp moves a declaration start over directly preceding docs/annotations/decorators.
func extendUp(lines []string, decl int, lg lang) int {
	start := decl
	for start > 1 {
		t := strings.TrimSpace(lines[start-2])
		if t == "" || strings.HasPrefix(t, "#!") || !hasAnyPrefix(t, lg.doc) {
			break
		}
		if strings.HasPrefix(t, "[") && !strings.HasSuffix(t, "]") {
			break
		}
		start--
	}
	return start
}

func parseLang(lines []string, lg lang) []Symbol {
	var syms []Symbol
	var scopes []scope
	skipUntil := 0
	for i, l := range lines {
		ln := i + 1
		if ln <= skipUntil {
			continue
		}
		t := strings.TrimSpace(l)
		if t == "" || hasAnyPrefix(t, lg.cmt) {
			continue
		}
		ind := indentOf(l)
		first := firstWord(t)
		closer := strings.HasPrefix(t, "}") || strings.HasPrefix(t, ")") || strings.HasPrefix(t, "]") || strings.HasPrefix(t, "{") ||
			((first == "public" || first == "private" || first == "protected") && strings.HasSuffix(t, ":"))
		for len(scopes) > 0 && ind <= scopes[len(scopes)-1].indent && !closer {
			scopes = scopes[:len(scopes)-1]
		}
		for _, ru := range lg.rules {
			if ru.topOnly && ind > 0 {
				continue
			}
			if ru.member && (len(scopes) == 0 || stopFirst[first]) {
				continue
			}
			m := ru.re.FindStringSubmatch(l)
			if m == nil {
				continue
			}
			g := ru.nameGrp
			if g == 0 {
				g = 2
			}
			name := strings.TrimSpace(m[g])
			if ru.fix != nil {
				name = ru.fix(name)
			}
			if name == "" || ((ru.member || ru.leaf) && notMethod[name]) {
				continue
			}
			if ru.noSemi && strings.HasSuffix(t, ";") {
				continue
			}
			full := name
			if len(scopes) > 0 && !ru.topOnly && !ru.noQual {
				full = scopes[len(scopes)-1].name + "." + name
			}
			sym := Symbol{Name: full, Text: trunc(l, 110), Start: extendUp(lines, ln, lg), Indent: ind, decl: ln}
			if ru.endFmt != "" {
				sym.End = endByPattern(lines, ln, ru.endFmt, name)
			} else if lg.ends == "brace" {
				if e, ok := braceEnd(lines, ln, lg.sq); ok {
					sym.End = e
				}
			}
			syms = append(syms, sym)
			if ru.opens {
				scopes = append(scopes, scope{ind, full})
			}
			if ru.leaf && sym.End > 0 {
				skipUntil = sym.End
			}
			break
		}
	}
	return syms
}

var mdHeading = regexp.MustCompile(`^(#{1,6})\s+(.*\S)`)

func parseMarkdown(lines []string) []Symbol {
	var syms []Symbol
	fence := false
	for i, l := range lines {
		if strings.HasPrefix(strings.TrimSpace(l), "```") {
			fence = !fence
			continue
		}
		if fence {
			continue
		}
		if m := mdHeading.FindStringSubmatch(l); m != nil {
			syms = append(syms, Symbol{Name: m[2], Text: trunc(l, 110), Start: i + 1, Indent: len(m[1]), decl: i + 1})
		}
	}
	return syms
}

// ---------- end-of-symbol computation ----------

// braceEnd finds the line where the brace opened at/after decl closes.
// ok=false when no body is found (caller falls back to indentation).
func braceEnd(lines []string, decl int, sq bool) (int, bool) {
	depth, parens, found, inBlock := 0, 0, false, false
	for i := decl - 1; i < len(lines) && i < decl-1+20000; i++ {
		l := lines[i]

		for j := 0; j < len(l); j++ {
			c := l[j]
			if inBlock {
				if c == '*' && j+1 < len(l) && l[j+1] == '/' {
					inBlock = false
					j++
				}
				continue
			}
			switch c {
			case '/':
				if j+1 < len(l) && l[j+1] == '/' {
					j = len(l)
				} else if j+1 < len(l) && l[j+1] == '*' {
					inBlock = true
					j++
				}
			case '#':
				if sq && (j == 0 || l[j-1] == ' ' || l[j-1] == '\t') { // shell/php comment
					j = len(l)
				}
			case '"', '`':
				j = skipString(l, j)
			case '\'':
				if sq {
					j = skipString(l, j)
				} else if j+2 < len(l) && l[j+2] == '\'' {
					j += 2
				} else if j+3 < len(l) && l[j+1] == '\\' && l[j+3] == '\'' {
					j += 3
				}
			case '(':
				parens++
			case ')':
				if parens > 0 {
					parens--
				}
			case '{':
				if parens == 0 || found {
					depth++
					found = true
				}
			case '}':
				if parens == 0 || found {
					depth--
					if found && depth <= 0 {
						return i + 1, true
					}
				}
			}
		}

		if !found {
			t := strings.TrimSpace(stripComment(l))
			if strings.HasSuffix(t, ";") {
				return i + 1, true
			}
			if i-(decl-1) >= 6 {
				return 0, false
			}
			if i+1 >= len(lines) || !continues(t, strings.TrimSpace(lines[i+1])) {
				if parens > 0 {
					continue
				}
				return i + 1, true // bodyless / expression-bodied declaration
			}
		}
	}
	return 0, false
}

func stripComment(l string) string {
	if i := strings.Index(l, "//"); i >= 0 {
		return l[:i]
	}
	return l
}

func skipString(l string, j int) int {
	q := l[j]
	k := j + 1
	for k < len(l) && l[k] != q {
		if l[k] == '\\' {
			k++
		}
		k++
	}
	return k
}

func fillEnds(syms []Symbol, lines []string, kind string) {
	total := len(lines)
	for i := range syms {
		if syms[i].End != 0 {
			continue
		}
		switch kind {
		case "ruby":
			if e, ok := rubyEnd(lines, syms[i].decl, syms[i].Indent); ok {
				syms[i].End = e
				continue
			}
		case "semi":
			if e, ok := semiEnd(lines, syms[i].decl); ok {
				syms[i].End = e
				continue
			}
		}
		if kind == "indent" && pyOneLiner.MatchString(lines[syms[i].decl-1]) {
			syms[i].End = syms[i].decl
			continue
		}
		end := total
		for j := i + 1; j < len(syms); j++ {
			if syms[j].Indent <= syms[i].Indent {
				end = syms[j].Start - 1
				break
			}
		}
		syms[i].End = end
	}
}

var (
	endWord      = regexp.MustCompile(`(^|[\s;)\]}])end[\s,;)]*$`)
	endlessDef   = regexp.MustCompile(`^\s*def\s+[\w.?!]+(\([^)]*\))?\s*=[^=~>]`)
	blockEndLine = regexp.MustCompile(`^end([^\w]|$)`)
	pyOneLiner   = regexp.MustCompile(`^\s*(async\s+)?def\s.*\)\s*(->[^:]+)?:\s*[^\s#]`)
)

// rubyEnd finds the closing `end` of Ruby/Lua/Elixir/Julia blocks; one-liners end on their own line.
func rubyEnd(lines []string, decl, indent int) (int, bool) {
	first := lines[decl-1]
	if strings.Contains(first, ", do:") || endlessDef.MatchString(first) || endWord.MatchString(strings.TrimSpace(first)) {
		return decl, true
	}
	for i := decl; i < len(lines); i++ {
		t := strings.TrimSpace(lines[i])
		if t != "" && indentOf(lines[i]) == indent && blockEndLine.MatchString(t) {
			return i + 1, true
		}
	}
	return 0, false
}

// endByPattern returns the line of the first match of pattern after decl (decl itself when none).
func endByPattern(lines []string, decl int, format, name string) int {
	pat := format
	last := strings.HasPrefix(format, "last:")
	if last {
		pat = strings.TrimPrefix(format, "last:")
		format = pat
	}
	if strings.Contains(format, "%s") {
		pat = strings.Replace(format, "%s", regexp.QuoteMeta(name), 1)
	}
	re, err := regexp.Compile(pat)
	if err != nil {
		return decl
	}
	end := decl
	for i := decl; i < len(lines); i++ {
		if re.MatchString(lines[i]) {
			if !last {
				return i + 1
			}
			end = i + 1
		}
	}
	return end
}

func semiEnd(lines []string, decl int) (int, bool) {
	for i := decl - 1; i < len(lines) && i < decl+2000; i++ {
		if strings.Contains(lines[i], ";") {
			return i + 1, true
		}
	}
	return 0, false
}

// continues reports whether a declaration without '{' yet spills onto the next line
// (multi-line signature, Allman-style brace, inheritance clause on its own line).
func continues(cur, next string) bool {
	if cur == "" || next == "" {
		return false
	}
	if strings.HasSuffix(cur, ",") || strings.HasSuffix(cur, "(") {
		return true
	}
	for _, p := range []string{"{", ":", "where ", "extends ", "implements ", "throws ", "->", "="} {
		if strings.HasPrefix(next, p) {
			return true
		}
	}
	return false
}
