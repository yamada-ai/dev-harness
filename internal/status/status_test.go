package status

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/yamada2/dev-harness/internal/checks"
	"github.com/yamada2/dev-harness/internal/config"
	harnesscontext "github.com/yamada2/dev-harness/internal/context"
	"github.com/yamada2/dev-harness/internal/git"
	"github.com/yamada2/dev-harness/internal/report"
)

func TestArtifactsAndNextActions(t *testing.T) {
	dir := t.TempDir()
	checkPath := filepath.Join(dir, "last-check.json")
	contextPath := filepath.Join(dir, "context.json")
	reviewPath := filepath.Join(dir, "review.md")
	current := git.Snapshot{
		Head:         "abc123",
		Branch:       "main",
		DiffHash:     "hash123",
		ChangedFiles: []string{},
	}

	checkResult := &checks.RunResult{
		Project: config.ProjectConfig{Name: "app"},
		Profile: "fast",
		Forced:  true,
		Git: checks.GitMetadata{
			Head:     current.Head,
			Branch:   current.Branch,
			DiffHash: current.DiffHash,
		},
		Success: false,
		Checks: []checks.CheckResult{
			{Name: "skip", Status: checks.CheckStatusSkipped, Success: true},
			{Name: "test", Status: checks.CheckStatusFailed, Success: false},
		},
	}
	if err := report.WriteJSON(checkPath, checkResult); err != nil {
		t.Fatal(err)
	}
	contextSnapshot := &harnesscontext.Snapshot{
		Project: config.ProjectConfig{Name: "app"},
		Git: git.Snapshot{
			Head:         current.Head,
			Branch:       "main",
			DiffHash:     current.DiffHash,
			ChangedFiles: []string{},
		},
		Files: []harnesscontext.FileSnapshot{{Path: "app.go", Content: "package app\n"}},
	}
	if err := harnesscontext.WriteJSON(contextPath, contextSnapshot); err != nil {
		t.Fatal(err)
	}

	status := &Status{
		Artifacts: ArtifactStatus{
			Check:   checkArtifact(checkPath, current),
			Context: contextArtifact(contextPath, current),
			Review:  reviewArtifact(reviewPath),
		},
	}
	status.LastCheckProfile = status.Artifacts.Check.Profile
	status.LastCheckForced = status.Artifacts.Check.Forced
	status.SkippedChecksCount = skippedCount(checkPath)
	status.NextActions = nextActions(status)

	if !status.Artifacts.Check.Exists || status.Artifacts.Check.Success {
		t.Fatalf("check artifact = %+v", status.Artifacts.Check)
	}
	if status.Artifacts.Context.ContextBytes == 0 {
		t.Fatalf("context artifact = %+v", status.Artifacts.Context)
	}
	if !contains(status.NextActions, "run_review_failed") {
		t.Fatalf("next actions = %#v", status.NextActions)
	}
	if status.LastCheckProfile != "fast" {
		t.Fatalf("last_check_profile = %q", status.LastCheckProfile)
	}
	if !status.LastCheckForced {
		t.Fatalf("last_check_forced = %t", status.LastCheckForced)
	}
	if !status.Artifacts.Check.Forced {
		t.Fatalf("check forced = %t", status.Artifacts.Check.Forced)
	}
	if status.SkippedChecksCount != 1 {
		t.Fatalf("skipped checks = %d", status.SkippedChecksCount)
	}
}

func TestCheckArtifactStaleOnHeadMismatch(t *testing.T) {
	path := filepath.Join(t.TempDir(), "last-check.json")
	if err := report.WriteJSON(path, &checks.RunResult{
		Profile: "full",
		Forced:  true,
		Git:     checks.GitMetadata{Head: "old", DiffHash: "same"},
		Success: true,
	}); err != nil {
		t.Fatal(err)
	}

	artifact := checkArtifact(path, git.Snapshot{Head: "new", DiffHash: "same"})
	if !artifact.Stale {
		t.Fatalf("artifact = %+v", artifact)
	}
	if artifact.Profile != "full" {
		t.Fatalf("artifact profile = %q", artifact.Profile)
	}
	if !artifact.Forced {
		t.Fatalf("artifact forced = %t", artifact.Forced)
	}
}

func TestContextArtifactStaleOnDiffHashMismatch(t *testing.T) {
	path := filepath.Join(t.TempDir(), "context.json")
	if err := harnesscontext.WriteJSON(path, &harnesscontext.Snapshot{
		Git:   git.Snapshot{Head: "head", DiffHash: "old"},
		Files: []harnesscontext.FileSnapshot{},
	}); err != nil {
		t.Fatal(err)
	}

	artifact := contextArtifact(path, git.Snapshot{Head: "head", DiffHash: "new"})
	if !artifact.Stale {
		t.Fatalf("artifact = %+v", artifact)
	}
}

func TestNextActionsNoActionNeeded(t *testing.T) {
	now := time.Now()
	status := &Status{
		Artifacts: ArtifactStatus{
			Check:   CheckArtifact{Exists: true, Success: true, UpdatedAt: &now},
			Context: ContextArtifact{Exists: true, UpdatedAt: &now},
			Review:  ReviewArtifact{Exists: true, UpdatedAt: &now},
		},
	}
	actions := nextActions(status)
	if len(actions) != 1 || actions[0] != "no_action_needed" {
		t.Fatalf("actions = %#v", actions)
	}
}

func TestMarshalJSON(t *testing.T) {
	data, err := MarshalJSON(&Status{Project: "app", LastCheckProfile: "fast", NextActions: []string{"run_check"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(data) == 0 || data[len(data)-1] != '\n' {
		t.Fatalf("json = %q", string(data))
	}
}

func TestStatMissing(t *testing.T) {
	path := filepath.Join(t.TempDir(), "missing")
	if _, ok := stat(path); ok {
		t.Fatal("expected missing file")
	}
}

func TestReviewArtifactExists(t *testing.T) {
	path := filepath.Join(t.TempDir(), "review.md")
	if err := os.WriteFile(path, []byte("# review\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	artifact := reviewArtifact(path)
	if !artifact.Exists || artifact.UpdatedAt == nil {
		t.Fatalf("artifact = %+v", artifact)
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
