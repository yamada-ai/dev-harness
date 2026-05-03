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

type Prepared struct {
	Prompt             string
	PromptBytes        int
	ApproxPromptTokens int
	SelectedChecks     []checks.CheckResult
	SkippedLLM         bool
	SkipReason         string
}

func Prepare(input Input) Prepared {
	selected := selectedChecks(input.CheckResult, input.FailedOnly)
	if input.FailedOnly && len(selected) == 0 {
		return Prepared{
			SelectedChecks: selected,
			SkippedLLM:     true,
			SkipReason:     "No failed checks found in `.harness/last-check.json`.",
		}
	}
	prompt := BuildPrompt(input, selected)
	return Prepared{
		Prompt:             prompt,
		PromptBytes:        len(prompt),
		ApproxPromptTokens: approxTokens(prompt),
		SelectedChecks:     selected,
	}
}

func Run(input Input) (string, Prepared, error) {
	prepared := Prepare(input)
	if prepared.SkippedLLM {
		return NoopReview(input, prepared), prepared, nil
	}
	response, err := llm.Generate(input.Config.LLM, prepared.Prompt)
	if err != nil {
		return "", prepared, err
	}
	return FormatReview(input, prepared, strings.TrimSpace(response)), prepared, nil
}

func NoopReview(input Input, prepared Prepared) string {
	return reviewHeader(input, prepared) + prepared.SkipReason + "\n"
}

func FormatReview(input Input, prepared Prepared, body string) string {
	return reviewHeader(input, prepared) + body + "\n"
}

func reviewHeader(input Input, prepared Prepared) string {
	settings := llm.Resolve(input.Config.LLM)
	var b strings.Builder
	fmt.Fprintf(&b, "# Harness Review\n\n")
	fmt.Fprintf(&b, "- Provider: %s\n", settings.Provider)
	fmt.Fprintf(&b, "- Model: %s\n", settings.Model)
	fmt.Fprintf(&b, "- Prompt bytes: %d\n", prepared.PromptBytes)
	fmt.Fprintf(&b, "- Approx prompt tokens: %d\n", prepared.ApproxPromptTokens)
	fmt.Fprintf(&b, "- Selected checks: %d\n\n", len(prepared.SelectedChecks))
	return b.String()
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

func approxTokens(value string) int {
	if value == "" {
		return 0
	}
	return (len(value) + 3) / 4
}
