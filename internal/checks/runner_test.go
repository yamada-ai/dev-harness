package checks

import (
	"runtime"
	"strings"
	"testing"

	"github.com/yamada2/dev-harness/internal/config"
)

func TestRunAllCapturesOutput(t *testing.T) {
	command := "printf hello"
	if runtime.GOOS == "windows" {
		command = "echo hello"
	}

	result := RunAll(&config.Config{
		Project: config.ProjectConfig{Name: "app", Type: "generic"},
		Checks:  []config.CheckConfig{{Name: "say", Command: command}},
	})

	if !result.Success {
		t.Fatalf("expected success: %+v", result.Checks[0])
	}
	if !strings.Contains(result.Checks[0].Stdout, "hello") {
		t.Fatalf("stdout = %q", result.Checks[0].Stdout)
	}
}

func TestRunAllContinuesAfterFailure(t *testing.T) {
	fail := "exit 7"
	pass := "printf ok"
	if runtime.GOOS == "windows" {
		fail = "exit /B 7"
		pass = "echo ok"
	}

	result := RunAll(&config.Config{
		Project: config.ProjectConfig{Name: "app", Type: "generic"},
		Checks: []config.CheckConfig{
			{Name: "fail", Command: fail},
			{Name: "pass", Command: pass},
		},
	})

	if result.Success {
		t.Fatal("expected overall failure")
	}
	if len(result.Checks) != 2 {
		t.Fatalf("checks len = %d", len(result.Checks))
	}
	if result.Checks[0].ExitCode != 7 {
		t.Fatalf("exit code = %d", result.Checks[0].ExitCode)
	}
	if !result.Checks[1].Success {
		t.Fatal("expected second check to run and pass")
	}
}
