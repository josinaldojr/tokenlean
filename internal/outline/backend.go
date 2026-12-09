package outline

import (
	"os"
	"sort"
)

// astBackend, when set (build tag "treesitter"), parses a language with a real grammar.
// It returns ok=false for languages it does not cover, and Parse falls back to the heuristics.
var astBackend func(ext string, src []byte) ([]Symbol, bool)

// astExts lists the extensions the AST backend covers (empty without the tag).
var astExts []string

// Backend names the engine used for an extension: "ast", "heuristic" or "go-ast".
func Backend(ext string) string {
	if ext == ".go" {
		return "go-ast"
	}
	if astEnabled() {
		for _, e := range astExts {
			if e == ext {
				return "ast"
			}
		}
	}
	return "heuristic"
}

// ASTExts returns the extensions served by the AST backend, sorted.
func ASTExts() []string {
	out := append([]string{}, astExts...)
	sort.Strings(out)
	return out
}

// astEnabled is true when the backend is compiled in and not disabled with TL_OUTLINE=heuristic.
func astEnabled() bool {
	return astBackend != nil && os.Getenv("TL_OUTLINE") != "heuristic"
}
