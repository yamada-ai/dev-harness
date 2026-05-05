package status

import (
	"encoding/json"
	"os"
	"time"

	"github.com/yamada2/dev-harness/internal/checks"
	"github.com/yamada2/dev-harness/internal/config"
	harnesscontext "github.com/yamada2/dev-harness/internal/context"
	"github.com/yamada2/dev-harness/internal/git"
	"github.com/yamada2/dev-harness/internal/llm"
	"github.com/yamada2/dev-harness/internal/report"
)

type Status struct {
	Project            string         `json:"project"`
	Git                GitStatus      `json:"git"`
	Artifacts          ArtifactStatus `json:"artifacts"`
	LLM                llm.Settings   `json:"llm"`
	LastCheckProfile   string         `json:"last_check_profile"`
	LastCheckForced    bool           `json:"last_check_forced"`
	SkippedChecksCount int            `json:"skipped_checks_count"`
	NextActions        []string       `json:"next_actions"`
}

type GitStatus struct {
	Head              string `json:"head"`
	Branch            string `json:"branch"`
	Dirty             bool   `json:"dirty"`
	DiffHash          string `json:"diff_hash"`
	ChangedFilesCount int    `json:"changed_files_count"`
}

type ArtifactStatus struct {
	Check   CheckArtifact   `json:"check"`
	Context ContextArtifact `json:"context"`
	Review  ReviewArtifact  `json:"review"`
}

type CheckArtifact struct {
	Exists    bool       `json:"exists"`
	Success   bool       `json:"success"`
	Profile   string     `json:"profile,omitempty"`
	Forced    bool       `json:"forced"`
	Head      string     `json:"head,omitempty"`
	DiffHash  string     `json:"diff_hash,omitempty"`
	UpdatedAt *time.Time `json:"updated_at,omitempty"`
	Stale     bool       `json:"stale"`
}

type ContextArtifact struct {
	Exists       bool       `json:"exists"`
	Head         string     `json:"head,omitempty"`
	DiffHash     string     `json:"diff_hash,omitempty"`
	FilesCount   int        `json:"files_count"`
	ContextBytes int        `json:"context_bytes"`
	UpdatedAt    *time.Time `json:"updated_at,omitempty"`
	Stale        bool       `json:"stale"`
}

type ReviewArtifact struct {
	Exists    bool       `json:"exists"`
	UpdatedAt *time.Time `json:"updated_at,omitempty"`
	Stale     bool       `json:"stale"`
}

type Paths struct {
	Config  string
	Check   string
	Context string
	Review  string
}

func Collect(root string, cfg *config.Config, paths Paths) (*Status, error) {
	gitSnapshot, err := git.Collect(root)
	if err != nil {
		return nil, err
	}
	check := checkArtifact(paths.Check, gitSnapshot)
	contextArtifact := contextArtifact(paths.Context, gitSnapshot)
	review := reviewArtifact(paths.Review)
	skippedChecksCount := skippedCount(paths.Check)
	dirty := len(gitSnapshot.ChangedFiles) > 0
	status := &Status{
		Project: cfg.Project.Name,
		Git: GitStatus{
			Head:              gitSnapshot.Head,
			Branch:            gitSnapshot.Branch,
			Dirty:             dirty,
			DiffHash:          gitSnapshot.DiffHash,
			ChangedFilesCount: len(gitSnapshot.ChangedFiles),
		},
		Artifacts: ArtifactStatus{
			Check:   check,
			Context: contextArtifact,
			Review:  review,
		},
		LLM:                llm.Resolve(cfg.LLM),
		LastCheckProfile:   check.Profile,
		LastCheckForced:    check.Forced,
		SkippedChecksCount: skippedChecksCount,
	}
	status.Artifacts.Review.Stale = reviewStale(status)
	status.NextActions = nextActions(status)
	return status, nil
}

func MarshalJSON(status *Status) ([]byte, error) {
	data, err := json.MarshalIndent(status, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(data, '\n'), nil
}

func checkArtifact(path string, current git.Snapshot) CheckArtifact {
	info, ok := stat(path)
	if !ok {
		return CheckArtifact{Exists: false, Stale: true}
	}
	result, err := report.ReadJSON(path)
	if err != nil {
		return CheckArtifact{Exists: true, UpdatedAt: &info.ModTime, Stale: true}
	}
	stale := result.Git.Head == "" || result.Git.Head != current.Head || result.Git.DiffHash != current.DiffHash
	return CheckArtifact{
		Exists:    true,
		Success:   result.Success,
		Profile:   result.Profile,
		Forced:    result.Forced,
		Head:      result.Git.Head,
		DiffHash:  result.Git.DiffHash,
		UpdatedAt: &info.ModTime,
		Stale:     stale,
	}
}

func contextArtifact(path string, current git.Snapshot) ContextArtifact {
	info, ok := stat(path)
	if !ok {
		return ContextArtifact{Exists: false, Stale: true}
	}
	snapshot, err := harnesscontext.ReadJSON(path)
	if err != nil {
		return ContextArtifact{Exists: true, UpdatedAt: &info.ModTime, Stale: true}
	}
	summary := harnesscontext.NewSummary(snapshot)
	stale := snapshot.Git.Head == "" || snapshot.Git.Head != current.Head || snapshot.Git.DiffHash != current.DiffHash
	return ContextArtifact{
		Exists:       true,
		Head:         snapshot.Git.Head,
		DiffHash:     snapshot.Git.DiffHash,
		FilesCount:   summary.FilesCount,
		ContextBytes: summary.ContextBytes,
		UpdatedAt:    &info.ModTime,
		Stale:        stale,
	}
}

func reviewArtifact(path string) ReviewArtifact {
	info, ok := stat(path)
	if !ok {
		return ReviewArtifact{Exists: false, Stale: true}
	}
	return ReviewArtifact{
		Exists:    true,
		UpdatedAt: &info.ModTime,
	}
}

func skippedCount(path string) int {
	result, err := report.ReadJSON(path)
	if err != nil {
		return 0
	}
	count := 0
	for _, check := range result.Checks {
		if check.Status == checks.CheckStatusSkipped {
			count++
		}
	}
	return count
}

func nextActions(status *Status) []string {
	actions := []string{}
	if !status.Artifacts.Check.Exists || status.Artifacts.Check.Stale {
		actions = append(actions, "run_check")
	}
	if !status.Artifacts.Context.Exists || status.Artifacts.Context.Stale {
		actions = append(actions, "run_context")
	}
	if status.Artifacts.Check.Exists && !status.Artifacts.Check.Stale && !status.Artifacts.Check.Success {
		if !status.Artifacts.Context.Exists || status.Artifacts.Context.Stale {
			actions = append(actions, "run_context")
		}
		if !status.Artifacts.Review.Exists || status.Artifacts.Review.Stale {
			actions = append(actions, "run_review_failed")
		}
	}
	if len(actions) == 0 {
		return []string{"no_action_needed"}
	}
	return dedupe(actions)
}

func reviewStale(status *Status) bool {
	review := status.Artifacts.Review
	if !review.Exists {
		return true
	}
	if status.Artifacts.Check.Stale || status.Artifacts.Context.Stale {
		return true
	}
	if review.UpdatedAt == nil {
		return true
	}
	if status.Artifacts.Check.UpdatedAt != nil && review.UpdatedAt.Before(*status.Artifacts.Check.UpdatedAt) {
		return true
	}
	if status.Artifacts.Context.UpdatedAt != nil && review.UpdatedAt.Before(*status.Artifacts.Context.UpdatedAt) {
		return true
	}
	return false
}

type fileInfo struct {
	ModTime time.Time
}

func stat(path string) (fileInfo, bool) {
	info, err := os.Stat(path)
	if err != nil {
		return fileInfo{}, false
	}
	return fileInfo{ModTime: info.ModTime()}, true
}

func dedupe(values []string) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, value := range values {
		if seen[value] {
			continue
		}
		seen[value] = true
		out = append(out, value)
	}
	return out
}
