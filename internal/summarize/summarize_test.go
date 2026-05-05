package summarize

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/yamada2/dev-harness/internal/checks"
	harnesscontext "github.com/yamada2/dev-harness/internal/context"
	"github.com/yamada2/dev-harness/internal/git"
)

func TestBuildNoFailures(t *testing.T) {
	summary := Build(&checks.RunResult{
		Success: true,
		Checks: []checks.CheckResult{
			{Name: "skip", Status: checks.CheckStatusSkipped, Success: true},
			{Name: "test", Success: true},
		},
	}, nil)

	if !summary.Success || summary.FailedChecksCount != 0 || len(summary.FailedChecks) != 0 {
		t.Fatalf("summary = %+v", summary)
	}
}

func TestBuildFailedCheck(t *testing.T) {
	summary := Build(&checks.RunResult{
		Checks: []checks.CheckResult{{
			Name:     "test",
			ExitCode: 1,
			Duration: "1.2s",
			Stdout:   "FAIL internal/review\ninternal/review/review_test.go:42: expected foo got bar\n",
			Success:  false,
		}},
	}, &harnesscontext.Snapshot{
		Git: git.Snapshot{ChangedFiles: []string{"internal/review/review.go"}},
		Files: []harnesscontext.FileSnapshot{
			{Path: "internal/review/review.go"},
			{Path: "internal/review/review_test.go"},
		},
	})

	if summary.Success || summary.FailedChecksCount != 1 {
		t.Fatalf("summary = %+v", summary)
	}
	check := summary.FailedChecks[0]
	if check.Name != "test" || check.ExitCode != 1 || check.Duration != "1.2s" {
		t.Fatalf("check = %+v", check)
	}
	if len(check.Evidence) == 0 {
		t.Fatalf("evidence = %#v", check.Evidence)
	}
	if !contains(check.LikelyFiles, "internal/review/review_test.go") {
		t.Fatalf("likely files = %#v", check.LikelyFiles)
	}
}

func TestEvidenceLimit(t *testing.T) {
	lines := make([]string, 0, MaxEvidenceLines+5)
	for i := 0; i < MaxEvidenceLines+5; i++ {
		lines = append(lines, "ERROR line")
	}
	evidence := extractEvidence(strings.Join(lines, "\n"))
	if len(evidence) != 1 {
		t.Fatalf("dedup evidence = %#v", evidence)
	}

	lines = lines[:0]
	for i := 0; i < MaxEvidenceLines+5; i++ {
		lines = append(lines, "ERROR line "+itoa(i))
	}
	evidence = extractEvidence(strings.Join(lines, "\n"))
	if len(evidence) != MaxEvidenceLines {
		t.Fatalf("evidence len = %d", len(evidence))
	}
}

func TestContextOptional(t *testing.T) {
	summary := Build(&checks.RunResult{
		Checks: []checks.CheckResult{{
			Name:    "test",
			Stdout:  "src/app.go:10: expected x got y\n",
			Success: false,
		}},
	}, nil)

	if !contains(summary.FailedChecks[0].LikelyFiles, "src/app.go") {
		t.Fatalf("likely files = %#v", summary.FailedChecks[0].LikelyFiles)
	}
}

func TestSkippedIgnored(t *testing.T) {
	summary := Build(&checks.RunResult{
		Checks: []checks.CheckResult{{
			Name:    "skip",
			Status:  checks.CheckStatusSkipped,
			Success: true,
		}},
	}, nil)
	if !summary.Success || summary.FailedChecksCount != 0 || len(summary.FailedChecks) != 0 {
		t.Fatalf("summary = %+v", summary)
	}
}

func TestMarshalJSONAddsNewline(t *testing.T) {
	data, err := MarshalJSON(Summary{Success: true, FailedChecks: []FailedCheckSummary{}})
	if err != nil {
		t.Fatal(err)
	}
	if len(data) == 0 || data[len(data)-1] != '\n' {
		t.Fatalf("json = %q", string(data))
	}
	var summary Summary
	if err := json.Unmarshal(data, &summary); err != nil {
		t.Fatal(err)
	}
}

func TestTailLimit(t *testing.T) {
	value := strings.Repeat("a", MaxTailBytes+5)
	got := tail(value, MaxTailBytes)
	if len(got) != MaxTailBytes {
		t.Fatalf("tail len = %d", len(got))
	}
}

func contains(values []string, needle string) bool {
	for _, value := range values {
		if value == needle {
			return true
		}
	}
	return false
}
