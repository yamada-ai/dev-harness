package git

import (
	"bytes"
	"os/exec"
	"strings"
)

type Snapshot struct {
	Branch       string   `json:"branch"`
	Diff         string   `json:"diff"`
	ChangedFiles []string `json:"changed_files"`
}

func Collect(root string) (Snapshot, error) {
	branch, err := run(root, "rev-parse", "--abbrev-ref", "HEAD")
	if err != nil {
		return Snapshot{}, nil
	}
	diff, err := run(root, "diff", "HEAD", "--")
	if err != nil {
		diff = ""
	}
	changed, err := changedFiles(root)
	if err != nil {
		changed = []string{}
	}
	return Snapshot{
		Branch:       strings.TrimSpace(branch),
		Diff:         diff,
		ChangedFiles: changed,
	}, nil
}

func changedFiles(root string) ([]string, error) {
	diffNames, err := run(root, "diff", "--name-only", "HEAD", "--")
	if err != nil {
		return nil, err
	}
	untracked, err := run(root, "ls-files", "--others", "--exclude-standard")
	if err != nil {
		untracked = ""
	}
	seen := map[string]bool{}
	files := []string{}
	for _, list := range []string{diffNames, untracked} {
		for _, file := range strings.Fields(list) {
			if !seen[file] {
				seen[file] = true
				files = append(files, file)
			}
		}
	}
	return files, nil
}

func run(root string, args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = root
	var stdout bytes.Buffer
	var stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return "", err
	}
	return stdout.String(), nil
}
