package review

import (
	"strings"
	"testing"
	"time"

	"github.com/yamada2/dev-harness/internal/checks"
	"github.com/yamada2/dev-harness/internal/config"
	harnesscontext "github.com/yamada2/dev-harness/internal/context"
	"github.com/yamada2/dev-harness/internal/git"
)

func TestBuildPromptIncludesFailedChecksAndContext(t *testing.T) {
	input := Input{
		Config: &config.Config{Project: config.ProjectConfig{Name: "app", Type: "go"}},
		Context: &harnesscontext.Snapshot{
			Project: config.ProjectConfig{Name: "app", Type: "go"},
			Git: git.Snapshot{
				Branch:       "main",
				Diff:         "diff --git a/app.go b/app.go",
				ChangedFiles: []string{"app.go"},
			},
			Files: []harnesscontext.FileSnapshot{{Path: "app.go", Content: "package main\n"}},
		},
		CheckResult: &checks.RunResult{
			StartedAt: time.Now(),
			Checks: []checks.CheckResult{
				{Name: "test", Success: false, ExitCode: 1, Stdout: "failed\n"},
				{Name: "lint", Success: true, ExitCode: 0},
			},
		},
		FailedOnly: true,
	}

	prompt := BuildPrompt(input, selectedChecks(input.CheckResult, true))
	if !strings.Contains(prompt, "test") || strings.Contains(prompt, "## lint") {
		t.Fatalf("unexpected prompt:\n%s", prompt)
	}
	if !strings.Contains(prompt, "app.go") {
		t.Fatalf("prompt missing context file:\n%s", prompt)
	}
}

func TestRunFailedOnlyWithoutFailuresDoesNotCallLLM(t *testing.T) {
	content, prepared, err := Run(Input{
		Config:  &config.Config{},
		Context: &harnesscontext.Snapshot{},
		CheckResult: &checks.RunResult{
			Checks: []checks.CheckResult{{Name: "test", Success: true}},
		},
		FailedOnly: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !prepared.SkippedLLM {
		t.Fatal("expected LLM to be skipped")
	}
	if !strings.Contains(content, "No failed checks") {
		t.Fatalf("content = %q", content)
	}
}

func TestPrepareReportsPromptSize(t *testing.T) {
	input := Input{
		Config: &config.Config{},
		Context: &harnesscontext.Snapshot{
			Project: config.ProjectConfig{Name: "app"},
			Git:     git.Snapshot{ChangedFiles: []string{}},
		},
		CheckResult: &checks.RunResult{
			Checks: []checks.CheckResult{{Name: "test", Success: false}},
		},
		FailedOnly: true,
	}

	prepared := Prepare(input)
	if prepared.PromptBytes == 0 || prepared.ApproxPromptTokens == 0 {
		t.Fatalf("prepared = %+v", prepared)
	}
}

func TestPrepareRespectsMaxPromptBytes(t *testing.T) {
	input := Input{
		Config: &config.Config{
			Review: config.ReviewConfig{
				MaxPromptBytes:      1200,
				MaxDiffBytes:        400,
				MaxCheckOutputBytes: 300,
				MaxFileBytes:        250,
			},
		},
		Context: &harnesscontext.Snapshot{
			Project: config.ProjectConfig{Name: "app", Type: "go"},
			Git: git.Snapshot{
				Branch:       "main",
				Diff:         strings.Repeat("diff line\n", 200),
				ChangedFiles: []string{"changed.go"},
			},
			Files: []harnesscontext.FileSnapshot{
				{Path: "unchanged.go", Content: strings.Repeat("unchanged\n", 200)},
				{Path: "changed.go", Content: strings.Repeat("changed\n", 200)},
			},
		},
		CheckResult: &checks.RunResult{
			Checks: []checks.CheckResult{{
				Name:     "test",
				Success:  false,
				ExitCode: 1,
				Stdout:   strings.Repeat("stdout\n", 200),
			}},
		},
		FailedOnly: true,
	}

	prepared := Prepare(input)
	if prepared.PromptBytes > input.Config.Review.MaxPromptBytes {
		t.Fatalf("prompt bytes = %d, max = %d", prepared.PromptBytes, input.Config.Review.MaxPromptBytes)
	}
	if !strings.Contains(prepared.Prompt, "## changed.go") {
		t.Fatalf("changed file was not prioritized:\n%s", prepared.Prompt)
	}
}
