package report

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/yamada2/dev-harness/internal/checks"
)

func WriteJSON(path string, result *checks.RunResult) error {
	data, err := MarshalJSON(result)
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}

func MarshalJSON(result *checks.RunResult) ([]byte, error) {
	data, err := json.MarshalIndent(result, "", "  ")
	if err != nil {
		return nil, err
	}
	data = append(data, '\n')
	return data, nil
}

func ReadJSON(path string) (*checks.RunResult, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read result: %w", err)
	}
	var result checks.RunResult
	if err := json.Unmarshal(data, &result); err != nil {
		return nil, fmt.Errorf("parse result: %w", err)
	}
	return &result, nil
}

func WriteMarkdown(path string, result *checks.RunResult) error {
	var b strings.Builder
	status := "passed"
	if !result.Success {
		status = "failed"
	}
	fmt.Fprintf(&b, "# Harness Report\n\n")
	fmt.Fprintf(&b, "- Project: %s\n", result.Project.Name)
	fmt.Fprintf(&b, "- Status: %s\n", status)
	fmt.Fprintf(&b, "- Started: %s\n", result.StartedAt.Format("2006-01-02 15:04:05 MST"))
	fmt.Fprintf(&b, "- Duration: %s\n\n", result.Duration)
	fmt.Fprintf(&b, "| Check | Status | Exit Code | Duration |\n")
	fmt.Fprintf(&b, "| --- | --- | ---: | ---: |\n")
	for _, check := range result.Checks {
		checkStatus := resultStatus(check)
		fmt.Fprintf(&b, "| %s | %s | %d | %s |\n", escapeTable(check.Name), checkStatus, check.ExitCode, check.Duration)
	}

	fmt.Fprintf(&b, "\n## Output\n")
	for _, check := range result.Checks {
		fmt.Fprintf(&b, "\n### %s\n\n", check.Name)
		fmt.Fprintf(&b, "- Command: `%s`\n", strings.ReplaceAll(check.Command, "`", "\\`"))
		fmt.Fprintf(&b, "- Timed out: %t\n\n", check.TimedOut)
		if check.Stdout != "" {
			fmt.Fprintf(&b, "#### stdout\n\n```text\n%s\n```\n", strings.TrimRight(check.Stdout, "\n"))
		}
		if check.Stderr != "" {
			fmt.Fprintf(&b, "\n#### stderr\n\n```text\n%s\n```\n", strings.TrimRight(check.Stderr, "\n"))
		}
	}

	return os.WriteFile(path, []byte(b.String()), 0o644)
}

func PrintCheckSummary(w io.Writer, result *checks.RunResult) {
	for _, check := range result.Checks {
		status := "PASS"
		switch resultStatus(check) {
		case checks.CheckStatusFailed:
			status = "FAIL"
		case checks.CheckStatusSkipped:
			status = "SKIP"
		}
		fmt.Fprintf(w, "%s %s (%s, exit %d)\n", status, check.Name, check.Duration, check.ExitCode)
		if check.Stdout != "" {
			fmt.Fprint(w, check.Stdout)
			if !strings.HasSuffix(check.Stdout, "\n") {
				fmt.Fprintln(w)
			}
		}
		if check.Stderr != "" {
			fmt.Fprint(w, check.Stderr)
			if !strings.HasSuffix(check.Stderr, "\n") {
				fmt.Fprintln(w)
			}
		}
	}
	if result.Success {
		fmt.Fprintf(w, "all checks passed in %s\n", result.Duration)
		return
	}
	fmt.Fprintf(w, "checks failed in %s\n", result.Duration)
}

func escapeTable(value string) string {
	return strings.ReplaceAll(value, "|", "\\|")
}

func resultStatus(check checks.CheckResult) string {
	switch check.Status {
	case checks.CheckStatusPassed, checks.CheckStatusFailed, checks.CheckStatusSkipped:
		return check.Status
	}
	if check.Success {
		return checks.CheckStatusPassed
	}
	return checks.CheckStatusFailed
}
