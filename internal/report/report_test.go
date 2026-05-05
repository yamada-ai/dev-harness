package report

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/yamada2/dev-harness/internal/checks"
	"github.com/yamada2/dev-harness/internal/config"
)

func TestWriteAndReadJSON(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "result.json")
	result := sampleResult()

	if err := WriteJSON(path, result); err != nil {
		t.Fatal(err)
	}
	got, err := ReadJSON(path)
	if err != nil {
		t.Fatal(err)
	}
	if got.Project.Name != "app" || len(got.Checks) != 1 {
		t.Fatalf("unexpected result: %+v", got)
	}
	if got.Profile != "full" {
		t.Fatalf("profile = %q", got.Profile)
	}
}

func TestMarshalJSON(t *testing.T) {
	data, err := MarshalJSON(sampleResult())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `"success": true`) {
		t.Fatalf("json = %s", string(data))
	}
}

func TestWriteMarkdown(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "report.md")
	if err := WriteMarkdown(path, sampleResult()); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "| test | passed | 0 | 1ms |") {
		t.Fatalf("markdown missing check row:\n%s", string(data))
	}
}

func TestWriteMarkdownSkips(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "report.md")
	result := sampleResult()
	result.Checks = append(result.Checks, checks.CheckResult{
		Name:     "e2e",
		Command:  "npm test",
		Status:   checks.CheckStatusSkipped,
		Duration: "0s",
		Success:  true,
	})
	if err := WriteMarkdown(path, result); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "| e2e | skipped | 0 | 0s |") {
		t.Fatalf("markdown missing skipped row:\n%s", string(data))
	}
}

func sampleResult() *checks.RunResult {
	now := time.Date(2026, 5, 3, 12, 0, 0, 0, time.UTC)
	return &checks.RunResult{
		Project:   config.ProjectConfig{Name: "app", Type: "generic"},
		Profile:   "full",
		StartedAt: now,
		EndedAt:   now.Add(time.Millisecond),
		Duration:  "1ms",
		Success:   true,
		Checks: []checks.CheckResult{{
			Name:      "test",
			Command:   "go test ./...",
			Status:    checks.CheckStatusPassed,
			StartedAt: now,
			EndedAt:   now.Add(time.Millisecond),
			Duration:  "1ms",
			ExitCode:  0,
			Stdout:    "ok\n",
			Success:   true,
		}},
	}
}
