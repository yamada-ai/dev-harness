package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadSample(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "harness.yaml")
	if err := WriteSample(path); err != nil {
		t.Fatal(err)
	}

	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Project.Name != "sample-project" {
		t.Fatalf("project name = %q", cfg.Project.Name)
	}
	if len(cfg.Checks) != 2 {
		t.Fatalf("checks len = %d", len(cfg.Checks))
	}
}

func TestLoadRejectsMissingCommand(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "harness.yaml")
	err := os.WriteFile(path, []byte(`project:
  name: app
checks:
  - name: test
`), 0o644)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := Load(path); err == nil {
		t.Fatal("expected validation error")
	}
}
