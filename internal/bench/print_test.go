package bench

import (
	"fmt"
	"os"
	"testing"
)

func TestPrint(t *testing.T) {
	want := os.Getenv("BENCH_SHOW")
	if want == "" {
		t.Skip("set BENCH_SHOW=<scenario> to print its lean output")
	}
	for _, r := range RunAll() {
		if r.Name == want {
			fmt.Printf("=== %s\n%s\n", r.Name, r.Lean)
		}
	}
}
