package context

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/yamada2/dev-harness/internal/config"
	"github.com/yamada2/dev-harness/internal/git"
)

const DefaultMaxFileBytes int64 = 200 * 1024

type Snapshot struct {
	Project     config.ProjectConfig `json:"project"`
	GeneratedAt time.Time            `json:"generated_at"`
	Git         git.Snapshot         `json:"git"`
	Files       []FileSnapshot       `json:"files"`
}

type FileSnapshot struct {
	Path      string `json:"path"`
	SizeBytes int64  `json:"size_bytes"`
	Truncated bool   `json:"truncated"`
	Content   string `json:"content"`
}

type Summary struct {
	Project           string   `json:"project"`
	Branch            string   `json:"branch"`
	ChangedFilesCount int      `json:"changed_files_count"`
	FilesCount        int      `json:"files_count"`
	DiffBytes         int      `json:"diff_bytes"`
	ContextBytes      int      `json:"context_bytes"`
	TruncatedFiles    []string `json:"truncated_files"`
}

func Collect(root string, cfg *config.Config) (*Snapshot, error) {
	gitSnapshot, err := git.Collect(root)
	if err != nil {
		return nil, err
	}
	files, err := collectFiles(root, cfg.Context)
	if err != nil {
		return nil, err
	}
	return &Snapshot{
		Project:     cfg.Project,
		GeneratedAt: time.Now(),
		Git:         gitSnapshot,
		Files:       files,
	}, nil
}

func WriteJSON(path string, snapshot *Snapshot) error {
	data, err := json.MarshalIndent(snapshot, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return os.WriteFile(path, data, 0o644)
}

func MarshalSummaryJSON(snapshot *Snapshot) ([]byte, error) {
	data, err := json.MarshalIndent(NewSummary(snapshot), "", "  ")
	if err != nil {
		return nil, err
	}
	data = append(data, '\n')
	return data, nil
}

func NewSummary(snapshot *Snapshot) Summary {
	truncated := []string{}
	contextBytes := 0
	for _, file := range snapshot.Files {
		contextBytes += len(file.Content)
		if file.Truncated {
			truncated = append(truncated, file.Path)
		}
	}
	return Summary{
		Project:           snapshot.Project.Name,
		Branch:            snapshot.Git.Branch,
		ChangedFilesCount: len(snapshot.Git.ChangedFiles),
		FilesCount:        len(snapshot.Files),
		DiffBytes:         len(snapshot.Git.Diff),
		ContextBytes:      contextBytes,
		TruncatedFiles:    truncated,
	}
}

func ReadJSON(path string) (*Snapshot, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read context: %w", err)
	}
	var snapshot Snapshot
	if err := json.Unmarshal(data, &snapshot); err != nil {
		return nil, fmt.Errorf("parse context: %w", err)
	}
	if snapshot.Git.ChangedFiles == nil {
		snapshot.Git.ChangedFiles = []string{}
	}
	if snapshot.Files == nil {
		snapshot.Files = []FileSnapshot{}
	}
	return &snapshot, nil
}

func collectFiles(root string, cfg config.ContextConfig) ([]FileSnapshot, error) {
	paths, err := matchingPaths(root, cfg)
	if err != nil {
		return nil, err
	}
	files := make([]FileSnapshot, 0, len(paths))
	for _, path := range paths {
		file, err := readFileSnapshot(root, path, DefaultMaxFileBytes)
		if err != nil {
			return nil, err
		}
		files = append(files, file)
	}
	return files, nil
}

func matchingPaths(root string, cfg config.ContextConfig) ([]string, error) {
	var paths []string
	err := filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if rel == "." {
			return nil
		}
		if entry.IsDir() {
			if rel == ".git" || matchAny(rel+"/", cfg.Exclude) {
				return filepath.SkipDir
			}
			return nil
		}
		if matchAny(rel, cfg.Exclude) {
			return nil
		}
		if len(cfg.Include) > 0 && !matchAny(rel, cfg.Include) {
			return nil
		}
		paths = append(paths, rel)
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Strings(paths)
	return paths, nil
}

func readFileSnapshot(root, rel string, maxBytes int64) (FileSnapshot, error) {
	path := filepath.Join(root, filepath.FromSlash(rel))
	info, err := os.Stat(path)
	if err != nil {
		return FileSnapshot{}, err
	}
	file, err := os.Open(path)
	if err != nil {
		return FileSnapshot{}, err
	}
	defer file.Close()

	content, err := io.ReadAll(io.LimitReader(file, maxBytes))
	if err != nil {
		return FileSnapshot{}, fmt.Errorf("read %s: %w", rel, err)
	}
	return FileSnapshot{
		Path:      rel,
		SizeBytes: info.Size(),
		Truncated: info.Size() > maxBytes,
		Content:   string(content),
	}, nil
}

func matchAny(path string, patterns []string) bool {
	for _, pattern := range patterns {
		if matchPattern(path, pattern) {
			return true
		}
	}
	return false
}

func matchPattern(path, pattern string) bool {
	path = strings.TrimPrefix(filepath.ToSlash(path), "./")
	pattern = strings.TrimPrefix(filepath.ToSlash(pattern), "./")
	if strings.HasSuffix(pattern, "/**") {
		prefix := strings.TrimSuffix(pattern, "**")
		return strings.HasPrefix(path, prefix)
	}
	if strings.HasSuffix(pattern, "**") {
		prefix := strings.TrimSuffix(pattern, "**")
		return strings.HasPrefix(path, prefix)
	}
	ok, err := filepath.Match(pattern, path)
	if err == nil && ok {
		return true
	}
	return path == pattern
}
