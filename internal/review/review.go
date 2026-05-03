package review

import (
	"fmt"
	"os"
	"sort"
	"strings"

	"github.com/yamada2/dev-harness/internal/checks"
	"github.com/yamada2/dev-harness/internal/config"
	harnesscontext "github.com/yamada2/dev-harness/internal/context"
	"github.com/yamada2/dev-harness/internal/llm"
)

const (
	DefaultMaxPromptBytes      = 30_000
	DefaultMaxDiffBytes        = 10_000
	DefaultMaxCheckOutputBytes = 12_000
	DefaultMaxFileBytes        = 8_000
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
	budget := resolveBudget(input.Config.Review)
	builder := newBudgetedBuilder(budget.MaxPromptBytes)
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
	builder.addRequired(b.String())

	builder.addCapped("\nGit diff:\n```diff\n", input.Context.Git.Diff, "\n```\n", budget.MaxDiffBytes)
	builder.addRequired("\nCheck results:\n")
	for _, check := range selected {
		var checkHeader strings.Builder
		status := "passed"
		if !check.Success {
			status = "failed"
		}
		fmt.Fprintf(&checkHeader, "\n## %s (%s, exit %d, %s)\n", check.Name, status, check.ExitCode, check.Duration)
		builder.addRequired(checkHeader.String())
		if check.Stdout != "" {
			builder.addCapped("\nstdout:\n```text\n", tail(check.Stdout, budget.MaxCheckOutputBytes), "\n```\n", budget.MaxCheckOutputBytes)
		}
		if check.Stderr != "" {
			builder.addCapped("\nstderr:\n```text\n", tail(check.Stderr, budget.MaxCheckOutputBytes), "\n```\n", budget.MaxCheckOutputBytes)
		}
	}

	builder.addRequired("\nRelevant files:\n")
	for _, file := range orderedFiles(input.Context.Files, input.Context.Git.ChangedFiles) {
		header := fmt.Sprintf("\n## %s", file.Path)
		if file.Truncated {
			header += " (context truncated)"
		}
		header += "\n```text\n"
		if !builder.addCapped(header, file.Content, "\n```\n", budget.MaxFileBytes) {
			break
		}
	}
	return builder.String()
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

type reviewBudget struct {
	MaxPromptBytes      int
	MaxDiffBytes        int
	MaxCheckOutputBytes int
	MaxFileBytes        int
}

func resolveBudget(cfg config.ReviewConfig) reviewBudget {
	budget := reviewBudget{
		MaxPromptBytes:      cfg.MaxPromptBytes,
		MaxDiffBytes:        cfg.MaxDiffBytes,
		MaxCheckOutputBytes: cfg.MaxCheckOutputBytes,
		MaxFileBytes:        cfg.MaxFileBytes,
	}
	if budget.MaxPromptBytes == 0 {
		budget.MaxPromptBytes = DefaultMaxPromptBytes
	}
	if budget.MaxDiffBytes == 0 {
		budget.MaxDiffBytes = DefaultMaxDiffBytes
	}
	if budget.MaxCheckOutputBytes == 0 {
		budget.MaxCheckOutputBytes = DefaultMaxCheckOutputBytes
	}
	if budget.MaxFileBytes == 0 {
		budget.MaxFileBytes = DefaultMaxFileBytes
	}
	return budget
}

type budgetedBuilder struct {
	max int
	b   strings.Builder
}

func newBudgetedBuilder(max int) *budgetedBuilder {
	return &budgetedBuilder{max: max}
}

func (b *budgetedBuilder) String() string {
	return b.b.String()
}

func (b *budgetedBuilder) remaining() int {
	return b.max - b.b.Len()
}

func (b *budgetedBuilder) addRequired(value string) bool {
	remaining := b.remaining()
	if remaining <= 0 {
		return false
	}
	b.b.WriteString(fit(value, remaining))
	return len(value) <= remaining
}

func (b *budgetedBuilder) addCapped(prefix, value, suffix string, maxValueBytes int) bool {
	if b.remaining() <= len(prefix)+len(suffix) {
		return false
	}
	b.b.WriteString(prefix)
	available := b.remaining() - len(suffix)
	if available <= 0 {
		return false
	}
	limit := maxValueBytes
	if limit > available {
		limit = available
	}
	truncated := len(value) > limit
	b.b.WriteString(fit(value, limit))
	if truncated && b.remaining() > len(suffix) {
		b.b.WriteString(fit("\n... truncated ...", b.remaining()-len(suffix)))
	}
	if b.remaining() < len(suffix) {
		return false
	}
	b.b.WriteString(suffix)
	return true
}

func fit(value string, max int) string {
	if max <= 0 {
		return ""
	}
	if len(value) <= max {
		return value
	}
	return value[:max]
}

func tail(value string, max int) string {
	if max <= 0 || len(value) <= max {
		return value
	}
	return "... truncated head ...\n" + value[len(value)-max:]
}

func orderedFiles(files []harnesscontext.FileSnapshot, changedFiles []string) []harnesscontext.FileSnapshot {
	changed := map[string]bool{}
	for _, file := range changedFiles {
		changed[file] = true
	}
	out := append([]harnesscontext.FileSnapshot(nil), files...)
	sort.SliceStable(out, func(i, j int) bool {
		leftChanged := changed[out[i].Path]
		rightChanged := changed[out[j].Path]
		if leftChanged != rightChanged {
			return leftChanged
		}
		return out[i].Path < out[j].Path
	})
	return out
}

func approxTokens(value string) int {
	if value == "" {
		return 0
	}
	return (len(value) + 3) / 4
}
