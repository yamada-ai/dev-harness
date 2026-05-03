package context

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/yamada2/dev-harness/internal/config"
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
