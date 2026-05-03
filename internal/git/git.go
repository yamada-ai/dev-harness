package git

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"os/exec"
	"strings"
)

type Snapshot struct {
	Head         string   `json:"head"`
	Branch       string   `json:"branch"`
	Diff         string   `json:"diff"`
	DiffHash     string   `json:"diff_hash"`
	ChangedFiles []string `json:"changed_files"`
}

func Collect(root string) (Snapshot, error) {
	head, err := run(root, "rev-parse", "HEAD")
	if err != nil {
		head = ""
	}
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
		Head:         strings.TrimSpace(head),
		Branch:       strings.TrimSpace(branch),
		Diff:         diff,
		DiffHash:     diffHash(diff, changed),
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

func diffHash(diff string, changedFiles []string) string {
	sum := sha256.Sum256([]byte(diff + "\n--changed-files--\n" + strings.Join(changedFiles, "\n")))
	return fmt.Sprintf("%x", sum)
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
