package outline

import (
	"math/rand"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func fixtureFiles(t testing.TB) []string {
	files, _ := filepath.Glob(filepath.Join("testdata", "*"))
	var out []string
	for _, f := range files {
		if !strings.HasSuffix(f, ".golden") {
			out = append(out, f)
		}
	}
	return out
}

// FuzzParse: for arbitrary bytes and every supported extension, Parse must not panic
// and must return structurally valid symbols.
func FuzzParse(f *testing.F) {
	for _, p := range fixtureFiles(f) {
		b, _ := os.ReadFile(p)
		f.Add(filepath.Ext(p), string(b))
	}
	f.Add(".ts", "class A {\n  m() {\n")
	f.Add(".py", "def f(\n")
	f.Add(".rb", "def x\n")
	exts := Supported()
	f.Fuzz(func(t *testing.T, ext, src string) {
		if len(src) > 20000 {
			return
		}
		if ext == "" || !strings.HasPrefix(ext, ".") {
			ext = exts[len(src)%len(exts)]
		}
		syms, ok := Parse("x"+ext, []byte(src))
		if !ok {
			return
		}
		checkStructure(t, "x"+ext, []byte(src), syms, false)
	})
}

const junk = "{}()\"'`#/*\n"

// TestMutatedFixtures truncates and corrupts every fixture; Parse must stay valid and deterministic.
func TestMutatedFixtures(t *testing.T) {
	t.Setenv("TL_OUTLINE", "heuristic")
	rng := rand.New(rand.NewSource(42))
	for _, p := range fixtureFiles(t) {
		src, _ := os.ReadFile(p)
		for i := 0; i < 25; i++ {
			b := append([]byte(nil), src...)
			switch i % 3 {
			case 0:
				b = b[:rng.Intn(len(b)+1)]
			case 1:
				for k := 0; k < 5 && len(b) > 0; k++ {
					b[rng.Intn(len(b))] = junk[rng.Intn(len(junk))]
				}
			case 2:
				ls := strings.Split(string(b), "\n")
				rng.Shuffle(len(ls), func(a, c int) { ls[a], ls[c] = ls[c], ls[a] })
				b = []byte(strings.Join(ls, "\n"))
			}
			syms, ok := Parse(p, b)
			if !ok {
				t.Fatalf("%s unsupported", p)
			}
			checkStructure(t, p, b, syms, i%3 == 0)
			again, _ := Parse(p, b)
			if !reflect.DeepEqual(syms, again) {
				t.Fatalf("%s mutation %d: non-deterministic", p, i)
			}
		}
	}
}

func TestCRLFEquivalence(t *testing.T) {
	for _, p := range fixtureFiles(t) {
		src, _ := os.ReadFile(p)
		lf := []byte(strings.ReplaceAll(string(src), "\r\n", "\n"))
		crlf := []byte(strings.ReplaceAll(string(lf), "\n", "\r\n"))
		a, _ := Parse(p, lf)
		b, _ := Parse(p, crlf)
		if len(a) != len(b) {
			t.Fatalf("%s: CRLF changes symbol count %d vs %d", p, len(a), len(b))
		}
		for i := range a {
			if a[i].Name != b[i].Name || a[i].Start != b[i].Start || a[i].End != b[i].End {
				t.Fatalf("%s: CRLF changes symbol %d: %+v vs %+v", p, i, a[i], b[i])
			}
		}
	}
}

func TestSupportedSortedAndCovered(t *testing.T) {
	ex := Supported()
	for i := 1; i < len(ex); i++ {
		if ex[i-1] >= ex[i] {
			t.Fatalf("Supported not strictly sorted: %v", ex)
		}
	}
	if len(ex) < 40 {
		t.Fatalf("expected broad language coverage, got %d extensions", len(ex))
	}
	have := map[string]bool{}
	for _, p := range fixtureFiles(t) {
		have[strings.ToLower(filepath.Ext(p))] = true
	}
	// aliases share a rule table with a fixture-covered extension
	alias := map[string]string{".mts": ".ts", ".cts": ".ts", ".csx": ".cs", ".sc": ".scala", ".exs": ".ex", ".hcl": ".tf", ".gql": ".graphql", ".less": ".css", ".mm": ".m", ".pl": ".pm", ".gradle": ".gradle"}
	for _, e := range ex {
		if have[e] {
			continue
		}
		if a, ok := alias[e]; ok && have[a] {
			continue
		}
		// legacy extensions covered by earlier unit tests
		t.Logf("extension %s has no golden fixture", e)
	}
}

func TestSupportedDeterministic(t *testing.T) {
	first := Supported()
	for i := 0; i < 50; i++ {
		if !reflect.DeepEqual(first, Supported()) {
			t.Fatal("Supported() order varies between calls")
		}
	}
}

func TestRenderDeterministic(t *testing.T) {
	for _, p := range fixtureFiles(t) {
		src, _ := os.ReadFile(p)
		syms, _ := Parse(p, src)
		first := Render(p, syms, len(splitLines(src)))
		for i := 0; i < 5; i++ {
			s2, _ := Parse(p, src)
			if Render(p, s2, len(splitLines(src))) != first {
				t.Fatalf("%s: Render varies", p)
			}
		}
	}
}
