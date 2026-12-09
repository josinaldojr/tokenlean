package outline

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// goldenFormat is the stable text form compared against testdata/*.golden.
func goldenFormat(name string, lines int, syms []Symbol) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# %s (%d lines, %d symbols)\n", name, lines, len(syms))
	for _, s := range syms {
		fmt.Fprintf(&b, "%4d-%-4d %-30s | %s\n", s.Start, s.End, s.Name, s.Text)
	}
	return b.String()
}

func splitLines(src []byte) []string {
	return strings.Split(strings.ReplaceAll(string(src), "\r\n", "\n"), "\n")
}

// checkInvariants asserts properties that must hold for ANY input, not only the fixtures.
func checkInvariants(t testing.TB, path string, src []byte, syms []Symbol) {
	checkStructure(t, path, src, syms, true)
}

// checkStructure with overlap=false is used on deliberately corrupted input, where nesting is meaningless.
func checkStructure(t testing.TB, path string, src []byte, syms []Symbol, overlap bool) {
	t.Helper()
	lines := splitLines(src)
	isGo := strings.EqualFold(filepath.Ext(path), ".go")
	prevDecl := 0
	for i, s := range syms {
		if s.Name == "" {
			t.Fatalf("%s: symbol %d has empty name: %+v", path, i, s)
		}
		if s.Start < 1 || s.End < s.Start || s.End > len(lines) {
			t.Fatalf("%s: symbol %q has invalid range %d-%d (file has %d lines)", path, s.Name, s.Start, s.End, len(lines))
		}
		if !isGo {
			if s.decl < s.Start || s.decl > s.End {
				t.Fatalf("%s: symbol %q decl line %d outside range %d-%d", path, s.Name, s.decl, s.Start, s.End)
			}
			if want := trunc(lines[s.decl-1], 110); s.Text != want {
				t.Fatalf("%s: symbol %q text %q != source line %q", path, s.Name, s.Text, want)
			}
			if s.decl < prevDecl {
				t.Fatalf("%s: symbols out of order at %q (decl %d after %d)", path, s.Name, s.decl, prevDecl)
			}
			prevDecl = s.decl
		}
	}
	if !overlap {
		return
	}
	// ranges either nest or are disjoint: no partial overlap
	for i := 0; i < len(syms); i++ {
		for j := i + 1; j < len(syms); j++ {
			a, b := syms[i], syms[j]
			if b.Start < a.End && b.End > a.End && b.Start > a.Start {
				t.Fatalf("%s: partial overlap between %q (%d-%d) and %q (%d-%d)", path, a.Name, a.Start, a.End, b.Name, b.Start, b.End)
			}
		}
	}
}

func TestGolden(t *testing.T) {
	t.Setenv("TL_OUTLINE", "heuristic") // goldens pin the heuristic engine; AST goldens live in treesitter_test.go
	files, err := filepath.Glob(filepath.Join("testdata", "*"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no fixtures: %v", err)
	}
	update := os.Getenv("UPDATE_GOLDEN") != ""
	n := 0
	for _, f := range files {
		if strings.HasSuffix(f, ".golden") {
			continue
		}
		n++
		t.Run(filepath.Base(f), func(t *testing.T) {
			src, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			syms, ok := Parse(f, src)
			if !ok {
				t.Fatalf("unsupported fixture %s", f)
			}
			checkInvariants(t, f, src, syms)

			again, _ := Parse(f, src)
			if !reflect.DeepEqual(syms, again) {
				t.Fatalf("%s: Parse is not deterministic", f)
			}

			lines := splitLines(src)
			got := goldenFormat(filepath.Base(f), len(lines), syms)
			golden := f + ".golden"
			if update {
				if err := os.WriteFile(golden, []byte(got), 0o644); err != nil {
					t.Fatal(err)
				}
				return
			}
			want, err := os.ReadFile(golden)
			if err != nil {
				t.Fatalf("missing golden %s (run with UPDATE_GOLDEN=1 and review it)", golden)
			}
			if w := strings.ReplaceAll(string(want), "\r\n", "\n"); w != got {
				t.Fatalf("outline of %s changed.\n--- want\n%s\n--- got\n%s", f, w, got)
			}
		})
	}
	if n < 40 {
		t.Fatalf("expected at least 40 fixtures, found %d", n)
	}
}
