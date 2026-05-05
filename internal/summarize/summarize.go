package summarize

import (
	"encoding/json"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/yamada2/dev-harness/internal/checks"
	harnesscontext "github.com/yamada2/dev-harness/internal/context"
)

const (
	MaxEvidenceLines = 20
	MaxTailBytes     = 12_000
	MaxLikelyFiles   = 20
)

var (
	pathLinePattern = regexp.MustCompile(`(?:^|[\s"'([])([A-Za-z0-9_./-]+\.[A-Za-z0-9_+-]+):\d+`)
	pathPattern     = regexp.MustCompile(`[A-Za-z0-9_./-]+\.[A-Za-z0-9_+-]+`)
)

type Summary struct {
	Success           bool                 `json:"success"`
	FailedChecksCount int                  `json:"failed_checks_count"`
	FailedChecks      []FailedCheckSummary `json:"failed_checks"`
}

type FailedCheckSummary struct {
	Name        string   `json:"name"`
	ExitCode    int      `json:"exit_code"`
	TimedOut    bool     `json:"timed_out"`
	Duration    string   `json:"duration"`
	Summary     string   `json:"summary"`
	Evidence    []string `json:"evidence"`
	LikelyFiles []string `json:"likely_files"`
	StdoutTail  string   `json:"stdout_tail"`
	StderrTail  string   `json:"stderr_tail"`
}

func Build(result *checks.RunResult, contextSnapshot *harnesscontext.Snapshot) Summary {
	if result == nil {
		return Summary{Success: true, FailedChecks: []FailedCheckSummary{}}
	}
	failed := []FailedCheckSummary{}
	for _, check := range result.Checks {
		if check.Status == checks.CheckStatusSkipped {
			continue
		}
		if check.Success {
			continue
		}
		failed = append(failed, summarizeCheck(check, contextSnapshot))
	}
	return Summary{
		Success:           len(failed) == 0,
		FailedChecksCount: len(failed),
		FailedChecks:      failed,
	}
}

func MarshalJSON(summary Summary) ([]byte, error) {
	data, err := json.MarshalIndent(summary, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(data, '\n'), nil
}

func summarizeCheck(check checks.CheckResult, contextSnapshot *harnesscontext.Snapshot) FailedCheckSummary {
	combined := check.Stdout + "\n" + check.Stderr
	evidence := extractEvidence(combined)
	return FailedCheckSummary{
		Name:        check.Name,
		ExitCode:    check.ExitCode,
		TimedOut:    check.TimedOut,
		Duration:    check.Duration,
		Summary:     checkSummary(check),
		Evidence:    evidence,
		LikelyFiles: likelyFiles(combined, evidence, contextSnapshot),
		StdoutTail:  tail(check.Stdout, MaxTailBytes),
		StderrTail:  tail(check.Stderr, MaxTailBytes),
	}
}

func checkSummary(check checks.CheckResult) string {
	if check.TimedOut {
		return "Check " + check.Name + " timed out with exit code " + itoa(check.ExitCode) + "."
	}
	return "Check " + check.Name + " failed with exit code " + itoa(check.ExitCode) + "."
}

func extractEvidence(output string) []string {
	lines := strings.Split(output, "\n")
	evidence := []string{}
	seen := map[string]bool{}
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" || !isEvidenceLine(line) || seen[line] {
			continue
		}
		seen[line] = true
		evidence = append(evidence, line)
		if len(evidence) >= MaxEvidenceLines {
			break
		}
	}
	return evidence
}

func isEvidenceLine(line string) bool {
	lower := strings.ToLower(line)
	keywords := []string{
		"fail",
		"error",
		"failed",
		"panic",
		"exception",
		"assertion",
		"expected",
		"got",
		"stack trace",
	}
	for _, keyword := range keywords {
		if strings.Contains(lower, keyword) {
			return true
		}
	}
	if pathLinePattern.MatchString(line) {
		return true
	}
	return strings.HasPrefix(line, "at ") || strings.HasPrefix(line, "goroutine ")
}

func likelyFiles(output string, evidence []string, contextSnapshot *harnesscontext.Snapshot) []string {
	candidates := map[string]int{}
	add := func(path string, score int) {
		normalized := normalizePath(path)
		if normalized == "" {
			return
		}
		if score > candidates[normalized] {
			candidates[normalized] = score
		}
	}

	for _, token := range pathTokens(output + "\n" + strings.Join(evidence, "\n")) {
		add(token, 80)
	}
	if contextSnapshot != nil {
		for _, file := range contextSnapshot.Git.ChangedFiles {
			add(file, 70)
		}
		contextFiles := map[string]bool{}
		for _, file := range contextSnapshot.Files {
			contextFiles[file.Path] = true
			if mentionsPath(output, file.Path) || mentionsPath(strings.Join(evidence, "\n"), file.Path) {
				add(file.Path, 90)
			}
		}
		for file := range candidates {
			if !contextFiles[file] {
				continue
			}
			candidates[file] += 10
		}
	}

	type scored struct {
		path  string
		score int
	}
	scoredFiles := make([]scored, 0, len(candidates))
	for path, score := range candidates {
		scoredFiles = append(scoredFiles, scored{path: path, score: score})
	}
	sort.Slice(scoredFiles, func(i, j int) bool {
		if scoredFiles[i].score != scoredFiles[j].score {
			return scoredFiles[i].score > scoredFiles[j].score
		}
		return scoredFiles[i].path < scoredFiles[j].path
	})
	limit := MaxLikelyFiles
	if len(scoredFiles) < limit {
		limit = len(scoredFiles)
	}
	files := make([]string, 0, limit)
	for _, file := range scoredFiles[:limit] {
		files = append(files, file.path)
	}
	return files
}

func pathTokens(output string) []string {
	matches := pathPattern.FindAllString(output, -1)
	tokens := []string{}
	for _, match := range matches {
		if normalized := normalizePath(match); normalized != "" {
			tokens = append(tokens, normalized)
		}
	}
	return tokens
}

func normalizePath(path string) string {
	path = strings.Trim(path, " \t\r\n\"'`()[]{}:,;")
	path = strings.TrimPrefix(filepath.ToSlash(path), "./")
	if path == "" || strings.HasPrefix(path, "http://") || strings.HasPrefix(path, "https://") {
		return ""
	}
	if strings.Contains(path, "..") {
		return ""
	}
	if !strings.Contains(path, ".") {
		return ""
	}
	return path
}

func mentionsPath(text, path string) bool {
	return strings.Contains(text, path) || strings.Contains(text, filepath.Base(path))
}

func tail(value string, max int) string {
	if max <= 0 || len(value) <= max {
		return value
	}
	return value[len(value)-max:]
}

func itoa(value int) string {
	if value == 0 {
		return "0"
	}
	negative := value < 0
	if negative {
		value = -value
	}
	var digits []byte
	for value > 0 {
		digits = append([]byte{byte('0' + value%10)}, digits...)
		value /= 10
	}
	if negative {
		digits = append([]byte{'-'}, digits...)
	}
	return string(digits)
}
