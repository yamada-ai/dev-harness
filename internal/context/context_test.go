package context

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/yamada2/dev-harness/internal/config"
	"github.com/yamada2/dev-harness/internal/git"
)

func TestMatchingPathsAppliesIncludeAndExclude(t *testing.T) {
	root := t.TempDir()
	writeTestFile(t, root, "src/app.go", "package app\n")
	writeTestFile(t, root, "src/generated/out.go", "package generated\n")
	writeTestFile(t, root, "README.md", "# app\n")
	writeTestFile(t, root, "dist/app.js", "bundle\n")

	paths, err := matchingPaths(root, config.ContextConfig{
		Include: []string{"src/**", "README.md"},
		Exclude: []string{"src/generated/**", "dist/**"},
	})
	if err != nil {
		t.Fatal(err)
	}

	want := []string{"README.md", "src/app.go"}
	if len(paths) != len(want) {
		t.Fatalf("paths = %#v", paths)
	}
	for i := range want {
		if paths[i] != want[i] {
			t.Fatalf("paths = %#v", paths)
		}
	}
}

func TestReadFileSnapshotTruncatesLargeFiles(t *testing.T) {
	root := t.TempDir()
	writeTestFile(t, root, "large.txt", "abcdef")

	file, err := readFileSnapshot(root, "large.txt", 3)
	if err != nil {
		t.Fatal(err)
	}
	if !file.Truncated {
		t.Fatal("expected truncated file")
	}
	if file.Content != "abc" {
		t.Fatalf("content = %q", file.Content)
	}
}

func TestNewSummary(t *testing.T) {
	summary := NewSummary(&Snapshot{
		Project: config.ProjectConfig{Name: "app"},
		Git: git.Snapshot{
			Branch:       "main",
			Diff:         "abc",
			ChangedFiles: []string{"a.go"},
		},
		Files: []FileSnapshot{
			{Path: "a.go", Content: "hello"},
			{Path: "b.go", Content: "world", Truncated: true},
		},
	})

	if summary.Project != "app" {
		t.Fatalf("project = %q", summary.Project)
	}
	if summary.ChangedFilesCount != 1 || summary.FilesCount != 2 {
		t.Fatalf("summary = %+v", summary)
	}
	if summary.DiffBytes != 3 || summary.ContextBytes != 10 {
		t.Fatalf("summary = %+v", summary)
	}
	if len(summary.TruncatedFiles) != 1 || summary.TruncatedFiles[0] != "b.go" {
		t.Fatalf("truncated files = %#v", summary.TruncatedFiles)
	}
}

func TestMarshalSummaryJSON(t *testing.T) {
	data, err := MarshalSummaryJSON(&Snapshot{
		Project: config.ProjectConfig{Name: "app"},
		Git:     git.Snapshot{ChangedFiles: []string{}},
		Files:   []FileSnapshot{},
	})
	if err != nil {
		t.Fatal(err)
	}
	var summary Summary
	if err := json.Unmarshal(data, &summary); err != nil {
		t.Fatal(err)
	}
	if summary.Project != "app" {
		t.Fatalf("summary = %+v", summary)
	}
	if summary.TruncatedFiles == nil {
		t.Fatal("expected truncated_files to be []")
	}
}

func writeTestFile(t *testing.T, root, rel, content string) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}
