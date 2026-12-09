package bench

import (
	"fmt"
	"strings"
)

// All generators are pure functions of their arguments (no clock, no randomness),
// so the benchmark is reproducible byte for byte.

func pad(n, w int) string { return fmt.Sprintf("%0*d", w, n) }

// Scenarios returns the full benchmark corpus.
func Scenarios() []Scenario {
	return []Scenario{
		goTestPass(), goTestFail(), pytestFail(), cargoTestFail(),
		tscErrors(), eslintProblems(), dockerBuildFail(), dockerPull(),
		gitDiffMedium(), logSpam(), hugeOutput(), npmInstall(),
		readGoFile(), readTSFile(), readPyFile(),
	}
}

func goTestPass() Scenario {
	var b strings.Builder
	for p := 1; p <= 6; p++ {
		for i := 1; i <= 40; i++ {
			fmt.Fprintf(&b, "=== RUN   TestPkg%dCase%s\n--- PASS: TestPkg%dCase%s (0.00s)\n", p, pad(i, 2), p, pad(i, 2))
		}
		fmt.Fprintf(&b, "PASS\nok  \texample.com/app/pkg%d\t0.%03ds\n", p, 10+p)
	}
	return Scenario{Name: "go-test-pass", Kind: "command", Cmd: []string{"go", "test", "-v", "./..."}, Raw: b.String(),
		Must: []string{"ok", "example.com/app/pkg1", "example.com/app/pkg6"}, MinSaving: 0.80}
}

func goTestFail() Scenario {
	var b strings.Builder
	for i := 1; i <= 120; i++ {
		if i == 37 || i == 88 {
			fmt.Fprintf(&b, "=== RUN   TestOrder%s\n    order_test.go:%d: total = %d, want %d\n--- FAIL: TestOrder%s (0.00s)\n", pad(i, 3), 40+i, i+1, i, pad(i, 3))
			continue
		}
		fmt.Fprintf(&b, "=== RUN   TestOrder%s\n--- PASS: TestOrder%s (0.00s)\n", pad(i, 3), pad(i, 3))
	}
	b.WriteString("FAIL\nFAIL\texample.com/app/order\t0.041s\nFAIL\n")
	return Scenario{Name: "go-test-fail", Kind: "command", Cmd: []string{"go", "test", "-v", "./..."}, Raw: b.String(), Exit: 1,
		Must:    []string{"TestOrder037", "TestOrder088", "order_test.go:77: total = 38, want 37", "order_test.go:128: total = 89, want 88", "FAIL"},
		MustNot: []string{"--- PASS: TestOrder001"}, MinSaving: 0.80}
}

func pytestFail() Scenario {
	var b strings.Builder
	b.WriteString("============================= test session starts ==============================\nplatform linux -- Python 3.12.1, pytest-8.0.0\ncollected 150 items\n\n")
	for f := 1; f <= 10; f++ {
		fmt.Fprintf(&b, "tests/test_mod%d.py %s [%3d%%]\n", f, strings.Repeat(".", 15), f*10)
	}
	b.WriteString("\n=================================== FAILURES ===================================\n")
	for _, n := range []string{"test_total", "test_refund"} {
		fmt.Fprintf(&b, "_______________________________ %s ________________________________\n\n    def %s():\n>       assert compute(2) == 4\nE       assert 3 == 4\nE        +  where 3 = compute(2)\n\ntests/test_mod3.py:12: AssertionError\n", n, n)
	}
	b.WriteString("=========================== short test summary info ============================\nFAILED tests/test_mod3.py::test_total - assert 3 == 4\nFAILED tests/test_mod3.py::test_refund - assert 3 == 4\n========================= 2 failed, 148 passed in 1.23s ========================\n")
	return Scenario{Name: "pytest-fail", Kind: "command", Cmd: []string{"pytest"}, Raw: b.String(), Exit: 1,
		Must: []string{"test_total", "test_refund", "assert 3 == 4", "2 failed, 148 passed"}, MinSaving: 0.25}
}

func cargoTestFail() Scenario {
	var b strings.Builder
	b.WriteString("   Compiling demo v0.1.0 (/work/demo)\n    Finished test [unoptimized + debuginfo] target(s) in 2.31s\n     Running unittests src/lib.rs (target/debug/deps/demo-abc123)\n\nrunning 80 tests\n")
	for i := 1; i <= 80; i++ {
		if i == 41 {
			fmt.Fprintf(&b, "test tests::case_%s ... FAILED\n", pad(i, 2))
			continue
		}
		fmt.Fprintf(&b, "test tests::case_%s ... ok\n", pad(i, 2))
	}
	b.WriteString("\nfailures:\n\n---- tests::case_41 stdout ----\nthread 'tests::case_41' panicked at src/lib.rs:90:9:\nassertion `left == right` failed\n  left: 3\n right: 4\n\nfailures:\n    tests::case_41\n\ntest result: FAILED. 79 passed; 1 failed; 0 ignored; 0 measured; 0 filtered out; finished in 0.02s\n")
	return Scenario{Name: "cargo-test-fail", Kind: "command", Cmd: []string{"cargo", "test"}, Raw: b.String(), Exit: 101,
		Must: []string{"tests::case_41", "src/lib.rs:90:9", "79 passed; 1 failed"}, MinSaving: 0.50}
}

func tscErrors() Scenario {
	var b strings.Builder
	var must []string
	n := 0
	for f := 1; f <= 8; f++ {
		for e := 1; e <= 5; e++ {
			n++
			code := []string{"TS2322", "TS2339", "TS7006", "TS2345", "TS2304"}[e-1]
			fmt.Fprintf(&b, "src/feature%d/component%d.ts(%d,%d): error %s: Type 'string' is not assignable to type 'number'.\n", f, f, 10*e, e+3, code)
			if e == 1 || e == 3 {
				must = append(must, fmt.Sprintf("src/feature%d/component%d.ts", f, f))
			}
		}
	}
	fmt.Fprintf(&b, "\nFound %d errors in 8 files.\n", n)
	must = append(must, "TS2322", "TS2339", "TS7006", "TS2345", "TS2304")
	return Scenario{Name: "tsc-errors", Kind: "command", Cmd: []string{"npx", "tsc", "--noEmit"}, Raw: b.String(), Exit: 2, Must: must, MinSaving: 0.10}
}

func eslintProblems() Scenario {
	var b strings.Builder
	rules := []string{"no-unused-vars", "semi", "eqeqeq", "no-console"}
	for f := 1; f <= 6; f++ {
		fmt.Fprintf(&b, "/work/app/src/mod%d.js\n", f)
		for p := 1; p <= 6; p++ {
			sev := "error"
			if p%3 == 0 {
				sev = "warning"
			}
			fmt.Fprintf(&b, "  %d:%d  %s  Unexpected thing number %d here  %s\n", p*7, p+1, sev, p, rules[p%4])
		}
		b.WriteString("\n")
	}
	b.WriteString("✖ 36 problems (24 errors, 12 warnings)\n  8 errors and 0 warnings potentially fixable with the `--fix` option.\n")
	return Scenario{Name: "eslint-problems", Kind: "command", Cmd: []string{"npx", "eslint", "src"}, Raw: b.String(), Exit: 1,
		Must: []string{"36 problems", "no-unused-vars", "eqeqeq", "mod1.js", "mod6.js"}, MinSaving: 0.10}
}

func dockerBuildFail() Scenario {
	var b strings.Builder
	b.WriteString("#1 [internal] load build definition from Dockerfile\n#1 transferring dockerfile: 512B done\n#1 DONE 0.0s\n")
	for i := 2; i <= 9; i++ {
		fmt.Fprintf(&b, "#%d [%d/9] RUN step number %d\n#%d CACHED\n", i, i-1, i, i)
	}
	b.WriteString("#10 [9/9] RUN npm ci\n")
	for i := 1; i <= 60; i++ {
		fmt.Fprintf(&b, "#10 %d.%d npm http fetch GET 200 https://registry.example.org/pkg-%d 12ms\n", i/10, i%10, i)
	}
	b.WriteString("#10 62.1 npm ERR! code ELIFECYCLE\n#10 62.1 npm ERR! errno 1\n#10 ERROR: process \"/bin/sh -c npm ci\" did not complete successfully: exit code: 1\n")
	return Scenario{Name: "docker-build-fail", Kind: "command", Cmd: []string{"docker", "build", "."}, Raw: b.String(), Exit: 1,
		Must: []string{"npm ERR! code ELIFECYCLE", "exit code: 1"}, MinSaving: 0.40}
}

func dockerPull() Scenario {
	var b strings.Builder
	b.WriteString("Using default tag: latest\nlatest: Pulling from library/app\n")
	for i := 1; i <= 12; i++ {
		fmt.Fprintf(&b, "%012x: Pulling fs layer\n%012x: Downloading  4.2MB/12.1MB\n%012x: Verifying Checksum\n%012x: Download complete\n%012x: Pull complete\n", i, i, i, i, i)
	}
	b.WriteString("Digest: sha256:0123456789abcdef\nStatus: Downloaded newer image for app:latest\n")
	return Scenario{Name: "docker-pull", Kind: "command", Cmd: []string{"docker", "pull", "app"}, Raw: b.String(),
		Must: []string{"Status: Downloaded newer image for app:latest", "sha256:0123456789abcdef"}, MinSaving: 0.50}
}

func gitDiffMedium() Scenario {
	var b strings.Builder
	var must []string
	for f := 1; f <= 3; f++ {
		fmt.Fprintf(&b, "diff --git a/src/f%d.go b/src/f%d.go\nindex 83db48f..bf2a1c3 100644\n--- a/src/f%d.go\n+++ b/src/f%d.go\n@@ -10,6 +10,7 @@ func f%d() {\n", f, f, f, f, f)
		for c := 0; c < 3; c++ {
			fmt.Fprintf(&b, " \tcontext line %d\n", c)
		}
		fmt.Fprintf(&b, "-\told%d := compute()\n+\tnew%d := computeFast()\n", f, f)
		must = append(must, fmt.Sprintf("+\tnew%d := computeFast()", f), fmt.Sprintf("-\told%d := compute()", f), fmt.Sprintf("+++ b/src/f%d.go", f))
	}
	return Scenario{Name: "git-diff-medium", Kind: "command", Cmd: []string{"git", "diff"}, Raw: b.String(), Must: must,
		MustNot: []string{"index 83db48f"}, MinSaving: 0.0}
}

func logSpam() Scenario {
	var b strings.Builder
	for i := 0; i < 300; i++ {
		b.WriteString("WARN retrying connection to upstream\n")
	}
	b.WriteString("ERROR gave up after 300 attempts\n")
	return Scenario{Name: "log-spam", Kind: "command", Cmd: []string{"tail", "app.log"}, Raw: b.String(),
		Must: []string{"WARN retrying connection to upstream", "ERROR gave up after 300 attempts"}, MinSaving: 0.90}
}

func hugeOutput() Scenario {
	var b strings.Builder
	for i := 1; i <= 2000; i++ {
		fmt.Fprintf(&b, "record %05d: value=%d status=ok\n", i, i*7)
	}
	return Scenario{Name: "huge-output", Kind: "command", Cmd: []string{"cat", "data.txt"}, Raw: b.String(),
		Must: []string{"record 00001", "record 02000"}, MinSaving: 0.85}
}

func npmInstall() Scenario {
	var b strings.Builder
	for i := 1; i <= 80; i++ {
		fmt.Fprintf(&b, "npm WARN deprecated package-%d@1.%d.0: this package is no longer supported\n", i, i%10)
	}
	b.WriteString("added 812 packages, and audited 813 packages in 14s\n\n3 vulnerabilities (1 moderate, 2 high)\n")
	return Scenario{Name: "npm-install", Kind: "command", Cmd: []string{"npm", "install"}, Raw: b.String(),
		Must: []string{"added 812 packages", "3 vulnerabilities (1 moderate, 2 high)"}, MinSaving: 0.50}
}

// ---------- read scenarios: whole file vs outline + one symbol ----------

func readGoFile() Scenario {
	var b strings.Builder
	b.WriteString("package billing\n\nimport \"fmt\"\n\n")
	for i := 1; i <= 40; i++ {
		fmt.Fprintf(&b, "// Handler%d processes batch %d.\nfunc Handler%d(n int) (string, error) {\n\tif n < 0 {\n\t\treturn \"\", fmt.Errorf(\"negative %%d\", n)\n\t}\n\tfor i := 0; i < n; i++ {\n\t\t_ = i * %d\n\t}\n\treturn fmt.Sprint(n * %d), nil\n}\n\n", i, i, i, i, i)
	}
	return Scenario{Name: "read-go-symbol", Kind: "read", File: "billing.go", Source: b.String(), Symbol: "Handler23", MinSaving: 0.70,
		Body: []string{"func Handler23(n int) (string, error) {", "_ = i * 23", "return fmt.Sprint(n * 23), nil"}}
}

func readTSFile() Scenario {
	var b strings.Builder
	b.WriteString("import { Db } from './db';\n\nexport class Repo {\n")
	for i := 1; i <= 30; i++ {
		fmt.Fprintf(&b, "  async find%d(id: string): Promise<Row | undefined> {\n    const rows = await this.db.query('select * from t%d where id = ?', [id]);\n    if (!rows.length) {\n      return undefined;\n    }\n    return rows[%d];\n  }\n\n", i, i, 0)
	}
	b.WriteString("}\n")
	return Scenario{Name: "read-ts-symbol", Kind: "read", File: "repo.ts", Source: b.String(), Symbol: "Repo.find17", MinSaving: 0.60,
		Body: []string{"async find17(id: string)", "select * from t17 where id = ?"}}
}

func readPyFile() Scenario {
	var b strings.Builder
	b.WriteString("import os\n\n")
	for i := 1; i <= 35; i++ {
		fmt.Fprintf(&b, "def task_%d(x):\n    \"\"\"Task %d.\"\"\"\n    total = 0\n    for i in range(x):\n        total += i * %d\n    return total\n\n", i, i, i)
	}
	return Scenario{Name: "read-py-symbol", Kind: "read", File: "tasks.py", Source: b.String(), Symbol: "task_9", MinSaving: 0.70,
		Body: []string{"def task_9(x):", "total += i * 9", "return total"}}
}
