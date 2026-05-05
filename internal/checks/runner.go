package checks

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/yamada2/dev-harness/internal/config"
	"github.com/yamada2/dev-harness/internal/git"
)

const DefaultTimeout = 5 * time.Minute

const (
	CheckStatusPassed  = "passed"
	CheckStatusFailed  = "failed"
	CheckStatusSkipped = "skipped"
)

type RunResult struct {
	Project            config.ProjectConfig `json:"project"`
	Git                GitMetadata          `json:"git,omitempty"`
	Profile            string               `json:"profile"`
	StartedAt          time.Time            `json:"started_at"`
	EndedAt            time.Time            `json:"ended_at"`
	Duration           string               `json:"duration"`
	Success            bool                 `json:"success"`
	Checks             []CheckResult        `json:"checks"`
	SkippedChecksCount int                  `json:"skipped_checks_count"`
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
	Status    string    `json:"status"`
	StartedAt time.Time `json:"started_at"`
	EndedAt   time.Time `json:"ended_at"`
	Duration  string    `json:"duration"`
	ExitCode  int       `json:"exit_code"`
	Stdout    string    `json:"stdout"`
	Stderr    string    `json:"stderr"`
	TimedOut  bool      `json:"timed_out"`
	Success   bool      `json:"success"`
}

func RunAll(cfg *config.Config, profile string, currentGit *git.Snapshot, force bool) *RunResult {
	selected := selectChecks(cfg.Checks, profile)
	started := time.Now()
	result := &RunResult{
		Project:   cfg.Project,
		Profile:   profile,
		StartedAt: started,
		Success:   true,
		Checks:    make([]CheckResult, 0, len(selected)),
	}
	if currentGit != nil {
		result.Git = GitMetadata{
			Head:              currentGit.Head,
			Branch:            currentGit.Branch,
			DiffHash:          currentGit.DiffHash,
			Dirty:             len(currentGit.ChangedFiles) > 0,
			ChangedFilesCount: len(currentGit.ChangedFiles),
		}
	}

	for _, check := range selected {
		if !force && shouldSkipCheck(check, currentGit) {
			checkResult := SkipCheck(check)
			result.SkippedChecksCount++
			result.Checks = append(result.Checks, checkResult)
			continue
		}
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

func shouldSkipCheck(check config.CheckConfig, currentGit *git.Snapshot) bool {
	if len(check.RunWhen.ChangedFilesMatch) == 0 {
		return false
	}
	if currentGit == nil {
		return false
	}
	for _, changedFile := range currentGit.ChangedFiles {
		for _, pattern := range check.RunWhen.ChangedFilesMatch {
			if matchPath(changedFile, pattern) {
				return false
			}
		}
	}
	return true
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
	status := CheckStatusPassed
	success := err == nil && !timedOut
	if !success {
		status = CheckStatusFailed
	}

	return CheckResult{
		Name:      check.Name,
		Command:   check.Command,
		Status:    status,
		StartedAt: started,
		EndedAt:   ended,
		Duration:  ended.Sub(started).Round(time.Millisecond).String(),
		ExitCode:  exitCode,
		Stdout:    stdout.String(),
		Stderr:    stderr.String(),
		TimedOut:  timedOut,
		Success:   success,
	}
}

func SkipCheck(check config.CheckConfig) CheckResult {
	now := time.Now()
	return CheckResult{
		Name:      check.Name,
		Command:   check.Command,
		Status:    CheckStatusSkipped,
		StartedAt: now,
		EndedAt:   now,
		Duration:  "0s",
		ExitCode:  0,
		TimedOut:  false,
		Success:   true,
	}
}

func shellCommand(ctx context.Context, command string) *exec.Cmd {
	if runtime.GOOS == "windows" {
		return exec.CommandContext(ctx, "cmd", "/C", command)
	}
	return exec.CommandContext(ctx, "sh", "-c", command)
}

func matchPath(path, pattern string) bool {
	path = normalizePath(path)
	pattern = normalizePath(pattern)
	if path == "" || pattern == "" {
		return false
	}
	return matchSegments(splitPath(path), splitPath(pattern))
}

func splitPath(path string) []string {
	if path == "" {
		return []string{}
	}
	var parts []string
	for _, part := range bytes.Split([]byte(path), []byte("/")) {
		parts = append(parts, string(part))
	}
	return parts
}

func matchSegments(pathParts, patternParts []string) bool {
	if len(patternParts) == 0 {
		return len(pathParts) == 0
	}
	if patternParts[0] == "**" {
		if len(patternParts) == 1 {
			return true
		}
		for i := 0; i <= len(pathParts); i++ {
			if matchSegments(pathParts[i:], patternParts[1:]) {
				return true
			}
		}
		return false
	}
	if len(pathParts) == 0 {
		return false
	}
	ok, err := filepathMatch(patternParts[0], pathParts[0])
	if err != nil || !ok {
		return false
	}
	return matchSegments(pathParts[1:], patternParts[1:])
}

func filepathMatch(pattern, name string) (bool, error) {
	return filepath.Match(pattern, name)
}

func normalizePath(path string) string {
	path = filepath.Clean(path)
	path = filepath.ToSlash(path)
	path = strings.TrimPrefix(path, "./")
	return path
}
