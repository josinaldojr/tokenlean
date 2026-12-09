//go:build treesitter

package outline

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func parseWith(t testing.TB, path string, src []byte, heuristic bool) []Symbol {
	if heuristic {
		t.Setenv("TL_OUTLINE", "heuristic")
	} else {
		t.Setenv("TL_OUTLINE", "")
	}
	s, ok := Parse(path, src)
	if !ok {
		t.Fatalf("unsupported %s", path)
	}
	return s
}

func astFixtures(t testing.TB) []string {
	var out []string
	for _, f := range fixtureFiles(t) {
		if Backend(strings.ToLower(filepath.Ext(f))) == "ast" {
			out = append(out, f)
		}
	}
	return out
}

func TestASTBackendCoversExpectedLanguages(t *testing.T) {
	want := []string{".cs", ".java", ".py", ".ts", ".tsx"}
	have := ASTExts()
	for _, w := range want {
		found := false
		for _, h := range have {
			found = found || h == w
		}
		if !found {
			t.Errorf("AST backend lacks %s (have %v)", w, have)
		}
	}
	if len(astFixtures(t)) < 4 {
		t.Fatalf("expected fixtures for AST languages, got %v", astFixtures(t))
	}
}

func TestASTInvariantsAndDeterminism(t *testing.T) {
	for _, f := range astFixtures(t) {
		src, _ := os.ReadFile(f)
		a := parseWith(t, f, src, false)
		checkInvariants(t, f, src, a)
		if b := parseWith(t, f, src, false); !reflect.DeepEqual(a, b) {
			t.Fatalf("%s: AST backend not deterministic", f)
		}
	}
}

// TestCompareBackends prints where the AST and heuristic outlines disagree.
// Run with: go test -tags treesitter -run TestCompareBackends -v ./internal/outline
func TestCompareBackends(t *testing.T) {
	for _, f := range astFixtures(t) {
		src, _ := os.ReadFile(f)
		h := parseWith(t, f, src, true)
		a := parseWith(t, f, src, false)
		fmt.Printf("\n##### %s  heuristic=%d symbols  ast=%d symbols\n", filepath.Base(f), len(h), len(a))
		idx := func(ss []Symbol) map[string]Symbol {
			m := map[string]Symbol{}
			for _, s := range ss {
				m[s.Name] = s
			}
			return m
		}
		hm, am := idx(h), idx(a)
		for _, s := range a {
			if x, ok := hm[s.Name]; !ok {
				fmt.Printf("  only AST       %-32s %d-%d\n", s.Name, s.Start, s.End)
			} else if x.Start != s.Start || x.End != s.End {
				fmt.Printf("  range differs  %-32s heur %d-%d  ast %d-%d\n", s.Name, x.Start, x.End, s.Start, s.End)
			}
		}
		for _, s := range h {
			if _, ok := am[s.Name]; !ok {
				fmt.Printf("  only heuristic %-32s %d-%d\n", s.Name, s.Start, s.End)
			}
		}
	}
}

func TestASTGolden(t *testing.T) {
	update := os.Getenv("UPDATE_GOLDEN") != ""
	for _, f := range astFixtures(t) {
		t.Run(filepath.Base(f), func(t *testing.T) {
			src, _ := os.ReadFile(f)
			got := goldenFormat(filepath.Base(f), len(splitLines(src)), parseWith(t, f, src, false))
			golden := f + ".ast.golden"
			if update {
				if err := os.WriteFile(golden, []byte(got), 0o644); err != nil {
					t.Fatal(err)
				}
				return
			}
			want, err := os.ReadFile(golden)
			if err != nil {
				t.Fatalf("missing %s (UPDATE_GOLDEN=1 -tags treesitter, then review)", golden)
			}
			if w := strings.ReplaceAll(string(want), "\r\n", "\n"); w != got {
				t.Fatalf("AST outline of %s changed.\n--- want\n%s\n--- got\n%s", f, w, got)
			}
		})
	}
}

// Broken code is the normal state of a file being edited: the AST backend must still return valid symbols.
func TestASTMutatedFixtures(t *testing.T) {
	for _, f := range astFixtures(t) {
		src, _ := os.ReadFile(f)
		for i := 0; i < 20; i++ {
			b := append([]byte(nil), src...)
			switch i % 2 {
			case 0:
				b = b[:len(b)*(i+1)/21]
			case 1:
				for k := 0; k < 4; k++ {
					b[(len(b)*(k+1)*(i+3))/37%len(b)] = junk[(k+i)%len(junk)]
				}
			}
			a := parseWith(t, f, b, false)
			checkStructure(t, f, b, a, false)
			if !reflect.DeepEqual(a, parseWith(t, f, b, false)) {
				t.Fatalf("%s mutation %d: non-deterministic", f, i)
			}
		}
	}
}

func TestASTCRLF(t *testing.T) {
	for _, f := range astFixtures(t) {
		src, _ := os.ReadFile(f)
		lf := []byte(strings.ReplaceAll(string(src), "\r\n", "\n"))
		crlf := []byte(strings.ReplaceAll(string(lf), "\n", "\r\n"))
		a, b := parseWith(t, f, lf, false), parseWith(t, f, crlf, false)
		if len(a) != len(b) {
			t.Fatalf("%s: CRLF changes symbol count %d vs %d", f, len(a), len(b))
		}
		for i := range a {
			if a[i].Name != b[i].Name || a[i].Start != b[i].Start || a[i].End != b[i].End {
				t.Fatalf("%s: CRLF changes %+v vs %+v", f, a[i], b[i])
			}
		}
	}
}
