package checks

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"runtime"
	"time"

	"github.com/yamada2/dev-harness/internal/config"
)

const DefaultTimeout = 5 * time.Minute

type RunResult struct {
	Project   config.ProjectConfig `json:"project"`
	Git       GitMetadata          `json:"git,omitempty"`
	Profile   string               `json:"profile"`
	StartedAt time.Time            `json:"started_at"`
	EndedAt   time.Time            `json:"ended_at"`
	Duration  string               `json:"duration"`
	Success   bool                 `json:"success"`
	Checks    []CheckResult        `json:"checks"`
}

type GitMetadata struct {
	Head              string `json:"head,omitempty"`
	Branch            string `json:"branch,omitempty"`
	DiffHash          string `json:"diff_hash,omitempty"`
	Dirty             bool   `json:"dirty"`
	ChangedFilesCount int    `json:"changed_files_count"`
}

type CheckResult struct {
	Name      string    `json:"name"`
	Command   string    `json:"command"`
	StartedAt time.Time `json:"started_at"`
	EndedAt   time.Time `json:"ended_at"`
	Duration  string    `json:"duration"`
	ExitCode  int       `json:"exit_code"`
	Stdout    string    `json:"stdout"`
	Stderr    string    `json:"stderr"`
	TimedOut  bool      `json:"timed_out"`
	Success   bool      `json:"success"`
}

func RunAll(cfg *config.Config, profile string) *RunResult {
	selected := selectChecks(cfg.Checks, profile)
	started := time.Now()
	result := &RunResult{
		Project:   cfg.Project,
		Profile:   profile,
		StartedAt: started,
		Success:   true,
		Checks:    make([]CheckResult, 0, len(selected)),
	}

	for _, check := range selected {
		checkResult := RunOne(check)
		if !checkResult.Success {
			result.Success = false
		}
		result.Checks = append(result.Checks, checkResult)
	}

	result.EndedAt = time.Now()
	result.Duration = result.EndedAt.Sub(result.StartedAt).Round(time.Millisecond).String()
	return result
}

func selectChecks(checks []config.CheckConfig, profile string) []config.CheckConfig {
	if profile == "" {
		return append([]config.CheckConfig(nil), checks...)
	}
	selected := make([]config.CheckConfig, 0, len(checks))
	for _, check := range checks {
		if len(check.Profiles) == 0 || containsProfile(check.Profiles, profile) {
			selected = append(selected, check)
		}
	}
	return selected
}

func containsProfile(profiles []string, profile string) bool {
	for _, candidate := range profiles {
		if candidate == profile {
			return true
		}
	}
	return false
}

func RunOne(check config.CheckConfig) CheckResult {
	timeout := DefaultTimeout
	if check.TimeoutSeconds > 0 {
		timeout = time.Duration(check.TimeoutSeconds) * time.Second
	}

	started := time.Now()
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	cmd := shellCommand(ctx, check.Command)
	if check.WorkingDir != "" {
		cmd.Dir = check.WorkingDir
	}
	cmd.Env = os.Environ()
	for key, value := range check.Env {
		cmd.Env = append(cmd.Env, key+"="+value)
	}

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	err := cmd.Run()
	ended := time.Now()
	exitCode := 0
	if err != nil {
		exitCode = 1
		if exitErr, ok := err.(*exec.ExitError); ok {
			exitCode = exitErr.ExitCode()
		}
	}
	timedOut := ctx.Err() == context.DeadlineExceeded
	if timedOut && exitCode == 0 {
		exitCode = 124
	}

	return CheckResult{
		Name:      check.Name,
		Command:   check.Command,
		StartedAt: started,
		EndedAt:   ended,
		Duration:  ended.Sub(started).Round(time.Millisecond).String(),
		ExitCode:  exitCode,
		Stdout:    stdout.String(),
		Stderr:    stderr.String(),
		TimedOut:  timedOut,
		Success:   err == nil && !timedOut,
	}
}

func shellCommand(ctx context.Context, command string) *exec.Cmd {
	if runtime.GOOS == "windows" {
		return exec.CommandContext(ctx, "cmd", "/C", command)
	}
	return exec.CommandContext(ctx, "sh", "-c", command)
}
