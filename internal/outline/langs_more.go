package outline

import "strings"

// langByName handles extension-less files (Dockerfile, Makefile) and Dockerfile.<variant>.
func langByName(base string) (lang, bool) {
	b := strings.ToLower(base)
	switch {
	case b == "dockerfile" || b == "containerfile" || strings.HasPrefix(b, "dockerfile.") || strings.HasSuffix(b, ".dockerfile"):
		return dockerfileLang, true
	case b == "makefile" || b == "gnumakefile" || strings.HasSuffix(b, ".mk"):
		return makefileLang, true
	}
	return lang{}, false
}

var (
	dockerfileLang = lang{ends: "indent", doc: []string{"#"}, cmt: []string{"#"}, rules: []rule{
		{re: r(`(?i)^()(FROM\s+\S+(?:\s+AS\s+\S+)?)`), topOnly: true},
	}}
	makefileLang = lang{ends: "indent", doc: []string{"#"}, cmt: []string{"#"}, rules: []rule{
		{re: r(`^()([A-Za-z_][\w.\/%-]*(?:[ ]+[\w.\/%-]+)*)\s*:(?:[^=]|$)`), topOnly: true},
	}}
)

const (
	scalaMods  = `private|protected|final|sealed|abstract|implicit|case|open|transparent|inline|override|lazy`
	dartTyp    = `[A-Za-z_][\w<>?,.\[\]]*`
	groovyMods = `public|private|protected|static|final|abstract|synchronized`
)

func init() {
	// ---- JVM / mobile ----
	scala := lang{ends: "brace", doc: slashDoc, cmt: slashCmt, rules: []rule{
		{re: r(`^(\s*)(?:(?:` + scalaMods + `)\s+)*(?:class|object|trait|enum)\s+(\w+)`), opens: true},
		{re: r(`^(\s*)(?:(?:` + scalaMods + `)\s+)*def\s+(\w+)`), leaf: true},
	}}
	langs[".scala"], langs[".sc"] = scala, scala

	langs[".dart"] = lang{ends: "brace", sq: true, doc: slashDoc, cmt: slashCmt, rules: []rule{
		{re: r(`^(\s*)(?:(?:abstract|base|final|sealed|interface|mixin|augment)\s+)*(?:class|mixin|enum|extension(?:\s+type)?)\s+(\w+)`), opens: true},
		{re: r(`^(\s+)(?:(?:static|external)\s+)*` + dartTyp + `\s+(?:get|set)\s+(\w+)\s*(?:\{|=>)`), member: true, leaf: true},
		{re: r(`^(\s+)(?:(?:static|final|external|abstract|late|const|factory)\s+)*(?:` + dartTyp + `\s+)?(\w+)\s*(?:<[^>]*>)?\([^;=]*\)\s*(?:async\*?|sync\*)?\s*(?:\{|=>)`), member: true, leaf: true},
		{re: r(`^()(?:(?:static|final|external)\s+)*` + dartTyp + `\s+(\w+)\s*(?:<[^>]*>)?\([^;=]*\)\s*(?:async\*?\s*)?(?:\{|=>)`), topOnly: true, leaf: true},
	}}

	groovy := lang{ends: "brace", sq: true, doc: slashDoc, cmt: slashCmt, rules: append([]rule{
		{re: r(`^(\s*)(?:(?:` + groovyMods + `)\s+)*(?:class|interface|enum|trait)\s+(\w+)`), opens: true},
		{re: r(`^(\s*)(?:(?:` + groovyMods + `)\s+)*def\s+(\w+)\s*\(`), leaf: true},
	}, memberRules(groovyMods)...)} // memberRules: typed Java-style methods
	langs[".groovy"] = groovy
	gradle := groovy
	gradle.rules = append(append([]rule{}, groovy.rules...), rule{re: r(`^()(\w+)\s*\{`), topOnly: true})
	langs[".gradle"] = gradle

	langs[".sol"] = lang{ends: "brace", doc: slashDoc, cmt: slashCmt, rules: []rule{
		{re: r(`^(\s*)(?:abstract\s+)?(?:contract|interface|library)\s+(\w+)`), opens: true},
		{re: r(`^(\s*)(constructor|fallback|receive)\s*\(`), leaf: true},
		{re: r(`^(\s*)(?:function|modifier|event|error|struct|enum)\s+(\w+)`), leaf: true},
	}}

	// ---- scripting / functional ----
	lua := lang{ends: "ruby", doc: []string{"--"}, cmt: []string{"--"}, rules: []rule{
		{re: r(`^(\s*)(?:local\s+)?function\s+([\w.:]+)`)},
		{re: r(`^(\s*)(?:local\s+)?([\w.]+)\s*=\s*function\s*\(`)},
	}}
	langs[".lua"] = lua

	elixir := lang{ends: "ruby", doc: []string{"#", "@"}, cmt: []string{"#"}, rules: []rule{
		{re: r(`^(\s*)defmodule\s+([\w.]+)`), opens: true},
		{re: r(`^(\s*)(?:defp?|defmacrop?|defguardp?|defdelegate)\s+(\w+[?!]?)`)},
	}}
	langs[".ex"], langs[".exs"] = elixir, elixir

	langs[".jl"] = lang{ends: "ruby", doc: []string{"#"}, cmt: []string{"#"}, rules: []rule{
		{re: r(`^(\s*)(?:module|baremodule)\s+(\w+)`), opens: true, endFmt: `last:^end\b`},
		{re: r(`^(\s*)(?:mutable\s+)?struct\s+(\w+)`)},
		{re: r(`^(\s*)(?:function|macro)\s+([\w.!]+)`)},
	}}

	perl := lang{ends: "brace", sq: true, doc: []string{"#"}, cmt: []string{"#"}, rules: []rule{
		{re: r(`^(\s*)package\s+([\w:]+)`)},
		{re: r(`^(\s*)sub\s+(\w+)`), leaf: true},
	}}
	langs[".pl"], langs[".pm"] = perl, perl

	langs[".hs"] = lang{ends: "indent", doc: []string{"--"}, cmt: []string{"--"}, rules: []rule{
		{re: r(`^()(module\s+[\w.]+)`), topOnly: true},
		{re: r(`^()(?:data|newtype|type|class|instance)\s+(?:[^=]*=>\s*)?([A-Z][\w']*)`), topOnly: true},
		{re: r(`^()([a-z_][\w']*)\s*::`), topOnly: true},
	}}

	langs[".zig"] = lang{ends: "brace", doc: slashDoc, cmt: slashCmt, rules: []rule{
		{re: r(`^(\s*)(?:pub\s+)?(?:inline\s+|export\s+|extern\s+)*fn\s+(\w+)`), leaf: true},
		{re: r(`^(\s*)(?:pub\s+)?const\s+(\w+)\s*=\s*(?:packed\s+|extern\s+)?(?:struct|enum|union|opaque)`), opens: true},
		{re: r(`^(\s*)test\s+"([^"]+)"`), leaf: true},
	}}

	langs[".r"] = lang{ends: "brace", sq: true, doc: []string{"#"}, cmt: []string{"#"}, rules: []rule{
		{re: r(`^()([A-Za-z.][\w.]*)\s*(?:<-|=)\s*function\b`), topOnly: true, leaf: true},
	}}

	objc := lang{ends: "brace", doc: slashCmt, cmt: slashCmt, rules: []rule{
		{re: r(`^()@(?:interface|implementation|protocol)\s+(\w+)`), topOnly: true, endFmt: `^\s*@end\b`},
		{re: r(`^()[-+]\s*\([^)]*\)\s*(\w+)`), topOnly: true, leaf: true},
		{re: r(`^()(?:[A-Za-z_][\w:<>,*&~\s]*?[\s*&])?(~?\w+(?:::~?\w+)*)\s*\([^;]*$`), topOnly: true, leaf: true},
	}}
	langs[".m"], langs[".mm"] = objc, objc

	// ---- web / data / infra ----
	vueSvelte := lang{ends: "brace", sq: true, doc: slashDoc, cmt: slashCmt, rules: append([]rule{
		{re: r(`^()<(template|script|style)\b`), topOnly: true, endFmt: `^\s*</%s>`},
	}, langs[".ts"].rules...)}
	langs[".vue"], langs[".svelte"] = vueSvelte, vueSvelte

	css := lang{ends: "brace", cmt: []string{"/*", "*", "//"}, rules: []rule{
		{re: r(`^()(@[\w-]+[^{;]*?)\s*\{`), topOnly: true},
		{re: r(`^()([^\s@/}*][^{;]*?)\s*\{\s*$`), topOnly: true},
	}}
	langs[".css"], langs[".scss"], langs[".less"] = css, css, css

	langs[".proto"] = lang{ends: "brace", doc: []string{"//"}, cmt: []string{"//"}, rules: []rule{
		{re: r(`^(\s*)(?:message|enum|service|oneof|extend)\s+(\w+)`), opens: true},
		{re: r(`^(\s+)rpc\s+(\w+)`), member: true, leaf: true},
	}}

	gql := lang{ends: "brace", doc: []string{"#"}, cmt: []string{"#"}, rules: []rule{
		{re: r(`^()(?:extend\s+)?(?:type|interface|enum|input|union|scalar|schema|directive|query|mutation|subscription|fragment)\s+(\w+)`), topOnly: true},
	}}
	langs[".graphql"], langs[".gql"] = gql, gql

	tf := lang{ends: "brace", doc: []string{"#"}, cmt: []string{"#", "//", "/*"}, rules: []rule{
		{re: r(`^()((?:resource|data|variable|output|module|provider)\s+"[^"]+"(?:\s+"[^"]+")?|locals|terraform)\s*\{`), topOnly: true},
	}}
	langs[".tf"], langs[".hcl"] = tf, tf

	// aliases for existing languages
	langs[".mts"], langs[".cts"] = langs[".ts"], langs[".ts"]
	langs[".csx"] = langs[".cs"]
}
