package outline

import (
	"strings"
	"testing"
)

func mustHave(t *testing.T, file, src string, want map[string][2]int) {
	t.Helper()
	syms, ok := Parse(file, []byte(src))
	if !ok {
		t.Fatalf("%s unsupported", file)
	}
	for n, rg := range want {
		s := has(syms, n)
		if s == nil {
			t.Fatalf("%s: missing %q in %v", file, n, names(syms))
		}
		if rg[0] != 0 && (s.Start != rg[0] || s.End != rg[1]) {
			t.Fatalf("%s: %q range %d-%d, want %d-%d", file, n, s.Start, s.End, rg[0], rg[1])
		}
	}
}

func TestJava(t *testing.T) {
	src := `package a;

/** Doc. */
@Service
public class Foo {
    private int x = compute(1);

    @Override
    public String name(int a) {
        if (a > 0) {
            return "}";
        }
        return "x";
    }

    Foo() {
    }

    public Foo(int a) {
        this.x = a;
    }

    abstract void run();
}
`
	mustHave(t, "Foo.java", src, map[string][2]int{"Foo": {3, 24}, "Foo.name": {8, 14}, "Foo.run": {23, 23}})
	syms, _ := Parse("Foo.java", []byte(src))
	if has(syms, "Foo.if") != nil || has(syms, "Foo.compute") != nil {
		t.Fatalf("false positive: %v", names(syms))
	}
}

func TestCSharpAllman(t *testing.T) {
	src := `namespace App
{
    /// <summary>x</summary>
    public class Svc
    {
        [Obsolete]
        public async Task<int> LoadAsync(string id)
        {
            return 1;
        }

        public string Name { get; set; }
    }
}
`
	mustHave(t, "a.cs", src, map[string][2]int{"App": {1, 14}, "Svc": {3, 13}, "Svc.LoadAsync": {6, 10}, "Svc.Name": {12, 12}})
}

func TestKotlin(t *testing.T) {
	src := "package a\n\ndata class User(val id: Int)\n\nclass Repo {\n    suspend fun load(id: Int): User {\n        return User(id)\n    }\n}\n\nfun top() {\n}\n"
	mustHave(t, "a.kt", src, map[string][2]int{"User": {3, 3}, "Repo": {5, 9}, "Repo.load": {6, 8}, "top": {11, 12}})
}

func TestPHP(t *testing.T) {
	src := "<?php\nclass A {\n    public function m($x) {\n        return $x;\n    }\n}\nfunction f() {\n}\n"
	mustHave(t, "a.php", src, map[string][2]int{"A": {2, 6}, "A.m": {3, 5}, "f": {7, 8}})
}

func TestRuby(t *testing.T) {
	src := "module M\n  class A\n    def go\n      1\n    end\n\n    def self.make\n    end\n  end\nend\n"
	mustHave(t, "a.rb", src, map[string][2]int{"M": {1, 10}, "M.A": {2, 9}, "M.A.go": {3, 5}, "M.A.make": {7, 8}})
}

func TestCpp(t *testing.T) {
	src := "#include <x>\n\nstruct fwd;\n\nclass Foo {\npublic:\n    int get() const {\n        return 1;\n    }\n};\n\nint Foo::other(int a) {\n    return a;\n}\n\nint main(int argc, char** argv)\n{\n    return 0;\n}\n"
	mustHave(t, "a.cpp", src, map[string][2]int{"Foo": {5, 10}, "Foo.get": {7, 9}, "Foo::other": {12, 14}, "main": {16, 19}})
	syms, _ := Parse("a.cpp", []byte(src))
	if has(syms, "fwd") != nil {
		t.Fatal("forward declaration should be ignored")
	}
}

func TestRustImplQualified(t *testing.T) {
	src := "pub struct S;\n\nimpl<T> Tr for S {\n    fn run<'a>(&self, x: &'a str) {\n        let c = '{';\n    }\n}\n\npub fn free() {\n}\n"
	mustHave(t, "a.rs", src, map[string][2]int{"S.run": {4, 6}, "free": {9, 10}})
}

func TestSwift(t *testing.T) {
	src := "struct P {\n    init(a: Int) {\n    }\n    func go() {\n    }\n}\n"
	mustHave(t, "a.swift", src, map[string][2]int{"P": {1, 6}, "P.init": {2, 3}, "P.go": {4, 5}})
}

func TestShellSQLYAMLJSON(t *testing.T) {
	mustHave(t, "a.sh", "#!/bin/sh\nbuild() {\n  echo \"}\"\n}\nfunction deploy {\n  :\n}\n", map[string][2]int{"build": {2, 4}, "deploy": {5, 7}})
	mustHave(t, "a.sql", "-- c\nCREATE TABLE users (\n  id int\n);\n\ncreate or replace view v as\nselect 1;\n", map[string][2]int{"users": {2, 4}, "v": {6, 7}})
	mustHave(t, "a.yml", "name: x\non:\n  push:\njobs:\n  a: 1\n", map[string][2]int{"name": {1, 1}, "on": {2, 3}, "jobs": {4, 5}})
	mustHave(t, "package.json", "{\n  \"name\": \"x\",\n  \"scripts\": {\n    \"a\": \"b\"\n  }\n}\n", map[string][2]int{"name": {2, 2}, "scripts": {3, 6}})
}

func TestSupportedHasMany(t *testing.T) {
	if len(strings.Join(Supported(), " ")) < 60 {
		t.Fatal("expected many extensions")
	}
}
