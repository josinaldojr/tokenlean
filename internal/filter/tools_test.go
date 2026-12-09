package filter

import (
	"strings"
	"testing"
)

func TestTSC(t *testing.T) {
	in := "src/a.ts(3,5): error TS2322: Type 'string' is not assignable to type 'number'.\n" +
		"  The expected type comes from property 'x'\n" +
		"src/a.ts(9,1): error TS2322: Type 'a' is not assignable to type 'b'.\n" +
		"src/b.ts(1,1): error TS2304: Cannot find name 'foo'.\n" +
		"Found 3 errors in 2 files.\n"
	r := Apply([]string{"npx", "tsc", "--noEmit"}, in, 2)
	for _, w := range []string{"tsc: 3 errors", "src/a.ts", "3:5 TS2322", "TS2322×2", "Found 3 errors"} {
		if !strings.Contains(r.Text, w) {
			t.Fatalf("missing %q in %q", w, r.Text)
		}
	}
	if strings.Contains(r.Text, "expected type comes from") {
		t.Fatal("continuation line should be dropped")
	}
}

func TestTSCRewrite(t *testing.T) {
	if got := strings.Join(Rewrite([]string{"npx", "tsc", "--noEmit"}), " "); got != "npx tsc --noEmit --pretty false" {
		t.Fatal(got)
	}
	if got := strings.Join(Rewrite([]string{"tsc", "--pretty", "true"}), " "); got != "tsc --pretty true" {
		t.Fatal(got)
	}
}

func TestESLintSniffedFromNpmRun(t *testing.T) {
	in := "> app@1.0.0 lint\n> eslint .\n\n/proj/src/a.js\n  1:1  error  'x' is not defined  no-undef\n  2:5  warning  Unexpected console  no-console\n\n/proj/src/b.js\n  7:1  error  'y' is not defined  no-undef\n\n✖ 3 problems (2 errors, 1 warning)\n"
	r := Apply([]string{"npm", "run", "lint"}, in, 1)
	for _, w := range []string{"eslint: 2 errors, 1 warnings in 2 files", "1:1 no-undef", "no-undef×2", "3 problems"} {
		if !strings.Contains(r.Text, w) {
			t.Fatalf("missing %q in %q", w, r.Text)
		}
	}
	if strings.Contains(r.Text, "Unexpected console") {
		t.Fatal("warnings should be counted, not listed, when errors exist")
	}
}

func TestDockerBuildSuccessDropsLogs(t *testing.T) {
	in := "#1 [internal] load build definition\n#1 DONE 0.0s\n#5 [2/4] RUN npm ci\n#5 0.412 added 300 packages\n#5 1.200 more noise\n#5 DONE 3.0s\n#8 exporting to image\n#8 writing image sha256:abc done\n#8 naming to docker.io/x/y done\n"
	r := Apply([]string{"docker", "build", "."}, in, 0)
	if strings.Contains(r.Text, "added 300 packages") || !strings.Contains(r.Text, "[2/4] RUN npm ci") || !strings.Contains(r.Text, "naming to") {
		t.Fatalf("bad: %q", r.Text)
	}
}

func TestDockerPullDropsProgress(t *testing.T) {
	in := "abc: Pulling fs layer\nabc: Downloading\nabc: Pull complete\nDigest: sha256:123\nStatus: Downloaded newer image for x:1\n"
	r := Apply([]string{"docker", "pull", "x:1"}, in, 0)
	if strings.Contains(r.Text, "Downloading") || !strings.Contains(r.Text, "Digest") {
		t.Fatalf("bad: %q", r.Text)
	}
}
