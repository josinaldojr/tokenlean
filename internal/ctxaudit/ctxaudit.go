// Package ctxaudit inventories what the user controls in Claude Code's fixed context
// (instructions, skills, agents, memory, MCP servers, plugins) and estimates its token cost.
package ctxaudit

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

type Item struct {
	Kind   string
	Name   string
	Path   string
	Tokens int // bytes/4 estimate; 0 = not measurable (e.g. MCP schemas)
	Lines  int
	Note   string
}

func tok(n int) int { return (n + 3) / 4 }

var (
	nameRe   = regexp.MustCompile(`(?m)^name:\s*["']?(.+?)["']?\s*$`)
	nonAlnum = regexp.MustCompile(`[^A-Za-z0-9]`)
)

// frontmatter returns the YAML block of a markdown file (what skills/agents load eagerly).
func frontmatter(b []byte) string {
	s := strings.ReplaceAll(string(b), "\r\n", "\n")
	if !strings.HasPrefix(s, "---\n") {
		return ""
	}
	if i := strings.Index(s[4:], "\n---"); i >= 0 {
		return s[4 : 4+i]
	}
	return ""
}

func fileItem(kind, path string) (Item, bool) {
	b, err := os.ReadFile(path)
	if err != nil {
		return Item{}, false
	}
	return Item{Kind: kind, Name: filepath.Base(path), Path: path, Tokens: tok(len(b)), Lines: strings.Count(string(b), "\n") + 1}, true
}

func skillItem(kind, path string) (Item, bool) {
	b, err := os.ReadFile(path)
	if err != nil {
		return Item{}, false
	}
	fm := frontmatter(b)
	name := filepath.Base(filepath.Dir(path))
	if m := nameRe.FindStringSubmatch(fm); m != nil {
		name = strings.TrimSpace(m[1])
	}
	return Item{Kind: kind, Name: name, Path: path, Tokens: tok(len(fm) + len(name)), Note: fmt.Sprintf("corpo: ~%d tokens (carregado só ao invocar)", tok(len(b)))}, true
}

func glob(pattern string) []string { m, _ := filepath.Glob(pattern); return m }

func walkMD(dir string) []string {
	var out []string
	_ = filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() && strings.HasSuffix(strings.ToLower(p), ".md") {
			out = append(out, p)
		}
		return nil
	})
	return out
}

func jsonKeys(path string, pick func(map[string]any) []string) []string {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var m map[string]any
	if json.Unmarshal(b, &m) != nil {
		return nil
	}
	return pick(m)
}

func keysOf(v any) []string {
	m, _ := v.(map[string]any)
	var out []string
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// Inventory lists the fixed-context sources for a working directory.
func Inventory(cwd, home string) []Item {
	var items []Item
	cl := filepath.Join(home, ".claude")

	// instructions: global + every dir from cwd up to the root
	if it, ok := fileItem("instruções", filepath.Join(cl, "CLAUDE.md")); ok {
		items = append(items, it)
	}
	for _, f := range walkMD(filepath.Join(cl, "rules")) {
		if it, ok := fileItem("regras", f); ok {
			items = append(items, it)
		}
	}
	for d := cwd; ; {
		for _, rel := range []string{"CLAUDE.md", "CLAUDE.local.md", filepath.Join(".claude", "CLAUDE.md")} {
			if it, ok := fileItem("instruções", filepath.Join(d, rel)); ok {
				items = append(items, it)
			}
		}
		for _, f := range walkMD(filepath.Join(d, ".claude", "rules")) {
			if it, ok := fileItem("regras", f); ok {
				items = append(items, it)
			}
		}
		p := filepath.Dir(d)
		if p == d {
			break
		}
		d = p
	}

	// memory index
	mem := filepath.Join(cl, "projects", nonAlnum.ReplaceAllString(cwd, "-"), "memory", "MEMORY.md")
	if it, ok := fileItem("memória", mem); ok {
		items = append(items, it)
	}

	// skills (frontmatter is what sits in context) and agents
	for _, p := range glob(filepath.Join(cl, "skills", "*", "SKILL.md")) {
		if it, ok := skillItem("skill", p); ok {
			items = append(items, it)
		}
	}
	for _, p := range glob(filepath.Join(cl, "skills", "synced", "*", "*", "SKILL.md")) {
		if it, ok := skillItem("skill (sync da conta)", p); ok {
			items = append(items, it)
		}
	}
	for _, p := range glob(filepath.Join(cwd, ".claude", "skills", "*", "SKILL.md")) {
		if it, ok := skillItem("skill (projeto)", p); ok {
			items = append(items, it)
		}
	}
	for _, d := range []string{filepath.Join(cl, "agents"), filepath.Join(cwd, ".claude", "agents")} {
		for _, p := range glob(filepath.Join(d, "*.md")) {
			if b, err := os.ReadFile(p); err == nil {
				items = append(items, Item{Kind: "agente", Name: strings.TrimSuffix(filepath.Base(p), ".md"), Path: p, Tokens: tok(len(frontmatter(b)))})
			}
		}
	}

	// MCP servers (names only: tool schemas are not measurable from disk)
	seen := map[string]bool{}
	addMCP := func(src string, names []string) {
		names = append([]string(nil), names...)
		sort.Strings(names)
		for _, n := range names {
			if !seen[n] {
				seen[n] = true
				items = append(items, Item{Kind: "mcp", Name: n, Path: src, Note: "schemas de ferramentas não medidos"})
			}
		}
	}
	addMCP(".claude.json", jsonKeys(filepath.Join(home, ".claude.json"), func(m map[string]any) []string {
		out := keysOf(m["mcpServers"])
		if pr, ok := m["projects"].(map[string]any); ok {
			for k, v := range pr {
				if strings.EqualFold(filepath.Clean(k), filepath.Clean(cwd)) {
					if pm, ok := v.(map[string]any); ok {
						out = append(out, keysOf(pm["mcpServers"])...)
					}
				}
			}
		}
		return out
	}))
	for _, p := range []string{filepath.Join(cl, ".mcp.json"), filepath.Join(cwd, ".mcp.json")} {
		addMCP(p, jsonKeys(p, func(m map[string]any) []string { return keysOf(m["mcpServers"]) }))
	}

	// plugins
	for _, n := range jsonKeys(filepath.Join(cl, "settings.json"), func(m map[string]any) []string {
		var out []string
		if ep, ok := m["enabledPlugins"].(map[string]any); ok {
			for k, v := range ep {
				if b, _ := v.(bool); b {
					out = append(out, k)
				}
			}
		}
		sort.Strings(out)
		return out
	}) {
		items = append(items, Item{Kind: "plugin", Name: n, Note: "skills/comandos/ferramentas do plugin não medidos"})
	}
	return items
}
