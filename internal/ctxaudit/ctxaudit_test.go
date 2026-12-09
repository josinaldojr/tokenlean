package ctxaudit

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/josinaldojr/tokenlean/internal/audit"
)

func write(t *testing.T, p, s string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestInventoryAndFormat(t *testing.T) {
	home, cwd := t.TempDir(), filepath.Join(t.TempDir(), "proj")
	write(t, filepath.Join(home, ".claude", "CLAUDE.md"), strings.Repeat("regra\n", 2000))
	write(t, filepath.Join(home, ".claude", "skills", "usada", "SKILL.md"), "---\nname: usada\ndescription: x\n---\nbody body body")
	write(t, filepath.Join(home, ".claude", "skills", "synced", "u1", "velha", "SKILL.md"), "---\nname: velha\ndescription: "+strings.Repeat("d", 2000)+"\n---\n")
	write(t, filepath.Join(home, ".claude", ".mcp.json"), `{"mcpServers":{"srv":{}}}`)
	write(t, filepath.Join(home, ".claude", "settings.json"), `{"enabledPlugins":{"p@m":true,"off@m":false}}`)
	write(t, filepath.Join(cwd, "CLAUDE.md"), "x")

	items := Inventory(cwd, home)
	kinds := map[string]int{}
	for _, it := range items {
		kinds[it.Kind]++
	}
	if kinds["skill"] != 1 || kinds["skill (sync da conta)"] != 1 || kinds["mcp"] != 1 || kinds["plugin"] != 1 || kinds["instruções"] != 2 {
		t.Fatalf("kinds: %v", kinds)
	}

	st := audit.NewCtx()
	st.Baselines = []audit.Baseline{{First: 20000, Turns: 10, Sum: 400000}}
	st.Skills["anthropic-skills:usada"] = 3
	out := Format(items, st)
	for _, w := range []string{"mediana 20000", "50%", "nunca foram invocadas (velha)", "CLAUDE.md", "enxugue", "descrição/frontmatter"} {
		if !strings.Contains(out, w) {
			t.Fatalf("missing %q in:\n%s", w, out)
		}
	}
	if strings.Contains(out, "(usada") {
		t.Fatal("used skill must not be flagged as unused")
	}
}
