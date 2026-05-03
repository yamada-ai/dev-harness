package review

import (
	"fmt"
	"os"
	"strings"

	"github.com/yamada2/dev-harness/internal/checks"
	"github.com/yamada2/dev-harness/internal/config"
	harnesscontext "github.com/yamada2/dev-harness/internal/context"
	"github.com/yamada2/dev-harness/internal/llm"
)

type Input struct {
	Config      *config.Config
	Context     *harnesscontext.Snapshot
	CheckResult *checks.RunResult
	FailedOnly  bool
}

func Run(input Input) (string, error) {
	selected := selectedChecks(input.CheckResult, input.FailedOnly)
	if input.FailedOnly && len(selected) == 0 {
		return "# Harness Review\n\nNo failed checks found in `.harness/last-check.json`.\n", nil
	}
	prompt := BuildPrompt(input, selected)
	response, err := llm.Generate(input.Config.LLM, prompt)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(response) + "\n", nil
}

func WriteMarkdown(path, content string) error {
	return os.WriteFile(path, []byte(content), 0o644)
}

func BuildPrompt(input Input, selected []checks.CheckResult) string {
	var b strings.Builder
	fmt.Fprintf(&b, "You are reviewing a software change. Focus on concrete bugs, failing checks, regressions, and missing tests.\n")
	fmt.Fprintf(&b, "Return Markdown. Be concise and actionable.\n\n")
	fmt.Fprintf(&b, "Project: %s (%s)\n", input.Context.Project.Name, input.Context.Project.Type)
	fmt.Fprintf(&b, "Branch: %s\n\n", input.Context.Git.Branch)

	fmt.Fprintf(&b, "Changed files:\n")
	if len(input.Context.Git.ChangedFiles) == 0 {
		fmt.Fprintf(&b, "- (none)\n")
	} else {
		for _, file := range input.Context.Git.ChangedFiles {
			fmt.Fprintf(&b, "- %s\n", file)
		}
	}

	fmt.Fprintf(&b, "\nGit diff:\n```diff\n%s\n```\n", truncate(input.Context.Git.Diff, 60_000))
	fmt.Fprintf(&b, "\nCheck results:\n")
	for _, check := range selected {
		status := "passed"
		if !check.Success {
			status = "failed"
		}
		fmt.Fprintf(&b, "\n## %s (%s, exit %d, %s)\n", check.Name, status, check.ExitCode, check.Duration)
		if check.Stdout != "" {
			fmt.Fprintf(&b, "\nstdout:\n```text\n%s\n```\n", truncate(check.Stdout, 20_000))
		}
		if check.Stderr != "" {
			fmt.Fprintf(&b, "\nstderr:\n```text\n%s\n```\n", truncate(check.Stderr, 20_000))
		}
	}

	fmt.Fprintf(&b, "\nRelevant files:\n")
	for _, file := range input.Context.Files {
		fmt.Fprintf(&b, "\n## %s", file.Path)
		if file.Truncated {
			fmt.Fprintf(&b, " (truncated)")
		}
		fmt.Fprintf(&b, "\n```text\n%s\n```\n", truncate(file.Content, 40_000))
	}
	return b.String()
}

func selectedChecks(result *checks.RunResult, failedOnly bool) []checks.CheckResult {
	if result == nil {
		return nil
	}
	selected := []checks.CheckResult{}
	for _, check := range result.Checks {
		if failedOnly && check.Success {
			continue
		}
		selected = append(selected, check)
	}
	return selected
}

func truncate(value string, max int) string {
	if len(value) <= max {
		return value
	}
	return value[:max] + "\n... truncated ..."
}
