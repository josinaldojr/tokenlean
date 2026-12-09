package ctxaudit

import (
	"fmt"
	"testing"
)

func TestFormatDeterministicWithTies(t *testing.T) {
	var items []Item
	for i := 0; i < 30; i++ {
		items = append(items, Item{Kind: "skill", Name: fmt.Sprintf("s%02d", i), Path: fmt.Sprintf("/p/%02d", i), Tokens: 100, Lines: 10})
		items = append(items, Item{Kind: "mcp", Name: fmt.Sprintf("m%02d", i), Tokens: 0})
	}
	first := Format(items, nil)
	for i := 0; i < 60; i++ {
		// shuffle input order: the output must not depend on it
		rev := make([]Item, len(items))
		for j := range items {
			rev[len(items)-1-j] = items[j]
		}
		if i%2 == 0 {
			rev = items
		}
		if got := Format(rev, nil); got != first {
			t.Fatalf("Format depends on input order or map order (run %d)", i)
		}
	}
}
