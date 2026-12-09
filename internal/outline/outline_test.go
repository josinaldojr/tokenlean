package outline

import "testing"

func names(s []Symbol) []string {
	var o []string
	for _, x := range s {
		o = append(o, x.Name)
	}
	return o
}

func has(s []Symbol, n string) *Symbol {
	for i := range s {
		if s[i].Name == n {
			return &s[i]
		}
	}
	return nil
}

func TestGo(t *testing.T) {
	src := "package p\n\n// Start runs.\nfunc (s *Server) Start() error {\n\treturn nil\n}\n\ntype Server struct {\n\tA int\n}\n\nconst (\n\tX = 1\n\tY = 2\n)\n"
	syms, ok := Parse("a.go", []byte(src))
	if !ok {
		t.Fatal("unsupported")
	}
	m := has(syms, "Server.Start")
	if m == nil || m.Start != 3 || m.End != 6 {
		t.Fatalf("method range: %+v", syms)
	}
	if ty := has(syms, "Server"); ty == nil || ty.Start != 8 || ty.End != 10 {
		t.Fatalf("type: %+v", syms)
	}
	if c := has(syms, "X"); c == nil || c.End != 15 {
		t.Fatalf("const: %+v", syms)
	}
}

func TestTS(t *testing.T) {
	src := "import x from 'x';\n\nexport class Svc {\n  private n = 1;\n  async load(id: string): Promise<void> {\n    if (id) {\n    }\n  }\n}\n\nexport const f = async (a: number) => {\n  return a;\n};\n\nexport interface Opts {\n  a: 1;\n}\n"
	syms, _ := Parse("a.ts", []byte(src))
	for _, n := range []string{"Svc", "Svc.load", "f", "Opts"} {
		if has(syms, n) == nil {
			t.Fatalf("missing %s in %v", n, names(syms))
		}
	}
	if has(syms, "if") != nil || has(syms, "Svc.if") != nil {
		t.Fatal("keyword matched as method")
	}
	if s := has(syms, "Svc"); s.End != 10 && s.End != 9 {
		t.Fatalf("class end %d", s.End)
	}
}

func TestPython(t *testing.T) {
	src := "import os\n\nclass A:\n    def m(self):\n        pass\n\n    def n(self):\n        pass\n\ndef top():\n    pass\n"
	syms, _ := Parse("a.py", []byte(src))
	for _, n := range []string{"A", "A.m", "A.n", "top"} {
		if has(syms, n) == nil {
			t.Fatalf("missing %s in %v", n, names(syms))
		}
	}
	if m := has(syms, "A.m"); m.End != 6 && m.End != 5 {
		t.Fatalf("m end %d", m.End)
	}
}

func TestMarkdownIgnoresFences(t *testing.T) {
	syms, _ := Parse("a.md", []byte("# T\n```\n# not heading\n```\n## S\n"))
	if len(syms) != 2 {
		t.Fatalf("%v", names(syms))
	}
}

func TestFind(t *testing.T) {
	syms := []Symbol{{Name: "Server.Start"}, {Name: "Stop"}}
	if len(Find(syms, "Start")) != 1 || len(Find(syms, "stop")) != 1 || len(Find(syms, "nope")) != 0 {
		t.Fatal("find")
	}
}
