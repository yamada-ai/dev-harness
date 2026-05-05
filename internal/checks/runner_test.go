package checks

import (
	"runtime"
	"strings"
	"testing"

	"github.com/yamada2/dev-harness/internal/config"
	"github.com/yamada2/dev-harness/internal/git"
)

func TestRunAllCapturesOutput(t *testing.T) {
	command := "printf hello"
	if runtime.GOOS == "windows" {
		command = "echo hello"
	}

	result := RunAll(&config.Config{
		Project: config.ProjectConfig{Name: "app", Type: "generic"},
		Checks:  []config.CheckConfig{{Name: "say", Command: command}},
	}, "", nil, false)

	if !result.Success {
		t.Fatalf("expected success: %+v", result.Checks[0])
	}
	if !strings.Contains(result.Checks[0].Stdout, "hello") {
		t.Fatalf("stdout = %q", result.Checks[0].Stdout)
	}
}

func TestRunAllContinuesAfterFailure(t *testing.T) {
	fail := "exit 7"
	pass := "printf ok"
	if runtime.GOOS == "windows" {
		fail = "exit /B 7"
		pass = "echo ok"
	}

	result := RunAll(&config.Config{
		Project: config.ProjectConfig{Name: "app", Type: "generic"},
		Checks: []config.CheckConfig{
			{Name: "fail", Command: fail},
			{Name: "pass", Command: pass},
		},
	}, "", nil, false)

	if result.Success {
		t.Fatal("expected overall failure")
	}
	if len(result.Checks) != 2 {
		t.Fatalf("checks len = %d", len(result.Checks))
	}
	if result.Checks[0].ExitCode != 7 {
		t.Fatalf("exit code = %d", result.Checks[0].ExitCode)
	}
	if !result.Checks[1].Success {
		t.Fatal("expected second check to run and pass")
	}
}

func TestSelectChecksByProfile(t *testing.T) {
	checks := []config.CheckConfig{
		{Name: "common", Command: "printf common"},
		{Name: "fast", Command: "printf fast", Profiles: []string{"fast", "full"}},
		{Name: "full", Command: "printf full", Profiles: []string{"full"}},
	}

	selected := selectChecks(checks, "")
	if len(selected) != 3 {
		t.Fatalf("selected all = %#v", selected)
	}

	selected = selectChecks(checks, "fast")
	if len(selected) != 2 || selected[0].Name != "common" || selected[1].Name != "fast" {
		t.Fatalf("fast = %#v", selected)
	}

	selected = selectChecks(checks, "full")
	if len(selected) != 3 {
		t.Fatalf("full = %#v", selected)
	}
}

func TestRunAllStoresProfile(t *testing.T) {
	command := "printf hello"
	if runtime.GOOS == "windows" {
		command = "echo hello"
	}
	result := RunAll(&config.Config{
		Project: config.ProjectConfig{Name: "app", Type: "generic"},
		Checks:  []config.CheckConfig{{Name: "say", Command: command}},
	}, "fast", nil, false)
	if result.Profile != "fast" {
		t.Fatalf("profile = %q", result.Profile)
	}
}

func TestRunAllSkipsUnmatchedRunWhen(t *testing.T) {
	command := "printf hello"
	if runtime.GOOS == "windows" {
		command = "echo hello"
	}
	result := RunAll(&config.Config{
		Project: config.ProjectConfig{Name: "app", Type: "generic"},
		Checks: []config.CheckConfig{{
			Name:    "ktlint",
			Command: command,
			RunWhen: config.RunWhenConfig{ChangedFilesMatch: []string{"src/**/*.kt"}},
		}},
	}, "fast", &git.Snapshot{ChangedFiles: []string{"README.md"}}, false)

	if !result.Success {
		t.Fatalf("expected success: %+v", result)
	}
	if len(result.Checks) != 1 {
		t.Fatalf("checks len = %d", len(result.Checks))
	}
	check := result.Checks[0]
	if check.Status != CheckStatusSkipped {
		t.Fatalf("status = %q", check.Status)
	}
	if check.SkipReason != "changed_files_match_not_matched" {
		t.Fatalf("skip_reason = %q", check.SkipReason)
	}
	if check.RunWhen == nil || len(check.RunWhen.ChangedFilesMatch) != 1 || check.RunWhen.ChangedFilesMatch[0] != "src/**/*.kt" {
		t.Fatalf("run_when = %#v", check.RunWhen)
	}
	if len(check.MatchedFiles) != 0 {
		t.Fatalf("matched_files = %#v", check.MatchedFiles)
	}
	if check.Stdout != "" || check.Stderr != "" {
		t.Fatalf("skipped output = %+v", check)
	}
}

func TestRunAllRunsMatchedRunWhen(t *testing.T) {
	command := "printf hello"
	if runtime.GOOS == "windows" {
		command = "echo hello"
	}
	result := RunAll(&config.Config{
		Project: config.ProjectConfig{Name: "app", Type: "generic"},
		Checks: []config.CheckConfig{{
			Name:    "ktlint",
			Command: command,
			RunWhen: config.RunWhenConfig{ChangedFilesMatch: []string{"src/**/*.kt"}},
		}},
	}, "fast", &git.Snapshot{ChangedFiles: []string{"src/main/App.kt"}}, false)

	if !result.Success {
		t.Fatalf("expected success: %+v", result)
	}
	if len(result.Checks) != 1 {
		t.Fatalf("checks len = %d", len(result.Checks))
	}
	check := result.Checks[0]
	if check.Status != CheckStatusPassed {
		t.Fatalf("status = %q", check.Status)
	}
	if len(check.MatchedFiles) != 1 || check.MatchedFiles[0] != "src/main/App.kt" {
		t.Fatalf("matched_files = %#v", check.MatchedFiles)
	}
}

func TestRunAllForceRunsRunWhenChecks(t *testing.T) {
	command := "printf hello"
	if runtime.GOOS == "windows" {
		command = "echo hello"
	}
	result := RunAll(&config.Config{
		Project: config.ProjectConfig{Name: "app", Type: "generic"},
		Checks: []config.CheckConfig{{
			Name:    "ktlint",
			Command: command,
			RunWhen: config.RunWhenConfig{ChangedFilesMatch: []string{"src/**/*.kt"}},
		}},
	}, "fast", &git.Snapshot{ChangedFiles: []string{"README.md"}}, true)

	if !result.Success {
		t.Fatalf("expected success: %+v", result)
	}
	if len(result.Checks) != 1 {
		t.Fatalf("checks len = %d", len(result.Checks))
	}
	check := result.Checks[0]
	if check.Status != CheckStatusPassed {
		t.Fatalf("status = %q", check.Status)
	}
	if check.Stdout == "" {
		t.Fatalf("expected command to run: %+v", check)
	}
	if check.RunWhen == nil || len(check.RunWhen.ChangedFilesMatch) != 1 || check.RunWhen.ChangedFilesMatch[0] != "src/**/*.kt" {
		t.Fatalf("run_when = %#v", check.RunWhen)
	}
	if len(check.MatchedFiles) != 0 {
		t.Fatalf("matched_files = %#v", check.MatchedFiles)
	}
	if result.SkippedChecksCount != 0 {
		t.Fatalf("skipped = %d", result.SkippedChecksCount)
	}
}
