package bench

import (
	"reflect"
	"strings"
	"testing"
)

func TestScenariosMeetThresholds(t *testing.T) {
	for _, r := range RunAll() {
		if !r.OK() {
			t.Errorf("%s: saving %.1f%% (min %.0f%%), retained %d/%d, missing=%q noise=%q\n--- lean output:\n%s",
				r.Name, r.Saving*100, r.MinSaving*100, r.Kept, r.Total, r.Missing, r.Noise, r.Lean)
		}
	}
}

func TestBenchmarkIsDeterministic(t *testing.T) {
	a, b := RunAll(), RunAll()
	if !reflect.DeepEqual(a, b) {
		t.Fatal("two runs produced different results")
	}
	if Format(a) != Format(b) {
		t.Fatal("formatted report differs between runs")
	}
	if !reflect.DeepEqual(Scenarios(), Scenarios()) {
		t.Fatal("scenario corpus is not stable")
	}
}

func TestNeverExpandsMaterially(t *testing.T) {
	for _, r := range RunAll() {
		if r.Tokens > r.RawTokens+20 {
			t.Errorf("%s: lean (%d) larger than raw (%d)", r.Name, r.Tokens, r.RawTokens)
		}
	}
}

func TestAggregate(t *testing.T) {
	rs := RunAll()
	tot := Sum(rs)
	if tot.Pass != tot.Scenarios {
		t.Fatalf("only %d/%d scenarios ok\n%s", tot.Pass, tot.Scenarios, Format(rs))
	}
	if tot.Kept != tot.Critical {
		t.Fatalf("retention %d/%d, want 100%%", tot.Kept, tot.Critical)
	}
	if tot.Saving < 0.60 {
		t.Fatalf("overall saving %.1f%% below 60%%", tot.Saving*100)
	}
	if !strings.Contains(Format(rs), "TOTAL") {
		t.Fatal("report lacks totals")
	}
}
