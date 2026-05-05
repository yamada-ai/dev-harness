package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"github.com/yamada2/dev-harness/internal/checks"
	"github.com/yamada2/dev-harness/internal/config"
	harnesscontext "github.com/yamada2/dev-harness/internal/context"
	harnessgit "github.com/yamada2/dev-harness/internal/git"
	"github.com/yamada2/dev-harness/internal/llm"
	"github.com/yamada2/dev-harness/internal/report"
	"github.com/yamada2/dev-harness/internal/review"
	"github.com/yamada2/dev-harness/internal/status"
	"github.com/yamada2/dev-harness/internal/summarize"
)

const (
	defaultConfigPath  = "harness.yaml"
	defaultStatePath   = ".harness/last-check.json"
	defaultContextPath = ".harness/context.json"
	defaultReviewPath  = ".harness/review.md"
	defaultReportsDir  = "reports"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintf(os.Stderr, "dh: %v\n", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 {
		printUsage()
		return nil
	}

	switch args[0] {
	case "init":
		return runInit(args[1:])
	case "check":
		return runCheck(args[1:])
	case "context":
		return runContext(args[1:])
	case "report":
		return runReport(args[1:])
	case "review":
		return runReview(args[1:])
	case "status":
		return runStatus(args[1:])
	case "summarize-failure":
		return runSummarizeFailure(args[1:])
	case "llm":
		return runLLM(args[1:])
	case "help", "-h", "--help":
		printUsage()
		return nil
	default:
		return fmt.Errorf("unknown command %q", args[0])
	}
}

func runInit(args []string) error {
	fs := flag.NewFlagSet("init", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	path := fs.String("config", defaultConfigPath, "config file to create")
	force := fs.Bool("force", false, "overwrite an existing config")
	if err := fs.Parse(args); err != nil {
		return err
	}

	if _, err := os.Stat(*path); err == nil && !*force {
		return fmt.Errorf("%s already exists; use -force to overwrite", *path)
	} else if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}

	if err := config.WriteSample(*path); err != nil {
		return err
	}
	fmt.Printf("created %s\n", *path)
	return nil
}

func runCheck(args []string) error {
	fs := flag.NewFlagSet("check", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	configPath := fs.String("config", defaultConfigPath, "config file to read")
	statePath := fs.String("state", defaultStatePath, "path to write the latest check result")
	profile := fs.String("profile", "", "check profile to run")
	jsonOutput := fs.Bool("json", false, "print check result JSON to stdout")
	if err := fs.Parse(args); err != nil {
		return err
	}

	cfg, err := config.Load(*configPath)
	if err != nil {
		return err
	}

	result := checks.RunAll(cfg, *profile)
	gitSnapshot, err := harnessgit.Collect(".")
	if err == nil {
		result.Git = checks.GitMetadata{
			Head:              gitSnapshot.Head,
			Branch:            gitSnapshot.Branch,
			DiffHash:          gitSnapshot.DiffHash,
			Dirty:             len(gitSnapshot.ChangedFiles) > 0,
			ChangedFilesCount: len(gitSnapshot.ChangedFiles),
		}
	}
	if err := os.MkdirAll(filepath.Dir(*statePath), 0o755); err != nil {
		return err
	}
	if err := report.WriteJSON(*statePath, result); err != nil {
		return err
	}

	if *jsonOutput {
		data, err := report.MarshalJSON(result)
		if err != nil {
			return err
		}
		fmt.Print(string(data))
	} else {
		report.PrintCheckSummary(os.Stdout, result)
	}
	if !result.Success {
		return fmt.Errorf("one or more checks failed")
	}
	return nil
}

func runContext(args []string) error {
	fs := flag.NewFlagSet("context", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	configPath := fs.String("config", defaultConfigPath, "config file to read")
	outPath := fs.String("out", defaultContextPath, "path to write context JSON")
	summaryOutput := fs.Bool("summary", false, "print context summary JSON to stdout")
	if err := fs.Parse(args); err != nil {
		return err
	}

	cfg, err := config.Load(*configPath)
	if err != nil {
		return err
	}
	snapshot, err := harnesscontext.Collect(".", cfg)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(*outPath), 0o755); err != nil {
		return err
	}
	if err := harnesscontext.WriteJSON(*outPath, snapshot); err != nil {
		return err
	}

	if *summaryOutput {
		data, err := harnesscontext.MarshalSummaryJSON(snapshot)
		if err != nil {
			return err
		}
		fmt.Print(string(data))
		return nil
	}

	fmt.Printf("wrote %s\n", *outPath)
	fmt.Printf("files: %d\n", len(snapshot.Files))
	fmt.Printf("changed_files: %d\n", len(snapshot.Git.ChangedFiles))
	return nil
}

func runReview(args []string) error {
	fs := flag.NewFlagSet("review", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	configPath := fs.String("config", defaultConfigPath, "config file to read")
	contextPath := fs.String("context", defaultContextPath, "context JSON to read")
	statePath := fs.String("state", defaultStatePath, "latest check result JSON to read")
	outPath := fs.String("out", defaultReviewPath, "path to write review Markdown")
	promptOutPath := fs.String("prompt-out", "", "path to write the assembled review prompt")
	dryRun := fs.Bool("dry-run", false, "assemble the prompt without calling the LLM")
	failedOnly := fs.Bool("failed", false, "review failed checks only")
	if err := fs.Parse(args); err != nil {
		return err
	}

	cfg, err := config.Load(*configPath)
	if err != nil {
		return err
	}
	contextSnapshot, err := harnesscontext.ReadJSON(*contextPath)
	if err != nil {
		return err
	}
	checkResult, err := report.ReadJSON(*statePath)
	if err != nil {
		return err
	}

	input := review.Input{
		Config:      cfg,
		Context:     contextSnapshot,
		CheckResult: checkResult,
		FailedOnly:  *failedOnly,
	}

	prepared := review.Prepare(input)
	if *promptOutPath != "" && prepared.Prompt != "" {
		if err := os.MkdirAll(filepath.Dir(*promptOutPath), 0o755); err != nil {
			return err
		}
		if err := review.WriteMarkdown(*promptOutPath, prepared.Prompt); err != nil {
			return err
		}
		fmt.Printf("wrote %s\n", *promptOutPath)
	}
	fmt.Printf("prompt_bytes: %d\n", prepared.PromptBytes)
	fmt.Printf("approx_prompt_tokens: %d\n", prepared.ApproxPromptTokens)
	fmt.Printf("selected_checks: %d\n", len(prepared.SelectedChecks))

	var content string
	if *dryRun {
		if prepared.SkippedLLM {
			content = review.NoopReview(input, prepared)
		} else {
			content = review.FormatReview(input, prepared, "Dry run: prompt assembled but LLM was not called.")
		}
	} else {
		var err error
		content, _, err = review.Run(input)
		if err != nil {
			return err
		}
	}
	if err := os.MkdirAll(filepath.Dir(*outPath), 0o755); err != nil {
		return err
	}
	if err := review.WriteMarkdown(*outPath, content); err != nil {
		return err
	}
	fmt.Printf("wrote %s\n", *outPath)
	return nil
}

func runReport(args []string) error {
	fs := flag.NewFlagSet("report", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	inputPath := fs.String("input", defaultStatePath, "latest check result JSON")
	outDir := fs.String("out", defaultReportsDir, "report output directory")
	if err := fs.Parse(args); err != nil {
		return err
	}

	result, err := report.ReadJSON(*inputPath)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(*outDir, 0o755); err != nil {
		return err
	}

	jsonPath := filepath.Join(*outDir, "harness-report.json")
	mdPath := filepath.Join(*outDir, "harness-report.md")
	if err := report.WriteJSON(jsonPath, result); err != nil {
		return err
	}
	if err := report.WriteMarkdown(mdPath, result); err != nil {
		return err
	}

	fmt.Printf("wrote %s\n", jsonPath)
	fmt.Printf("wrote %s\n", mdPath)
	return nil
}

func runSummarizeFailure(args []string) error {
	fs := flag.NewFlagSet("summarize-failure", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	statePath := fs.String("state", defaultStatePath, "latest check result JSON to read")
	contextPath := fs.String("context", defaultContextPath, "context JSON to read")
	jsonOutput := fs.Bool("json", false, "print failure summary JSON to stdout")
	if err := fs.Parse(args); err != nil {
		return err
	}

	result, err := report.ReadJSON(*statePath)
	if err != nil {
		return err
	}
	var contextSnapshot *harnesscontext.Snapshot
	if snapshot, err := harnesscontext.ReadJSON(*contextPath); err == nil {
		contextSnapshot = snapshot
	}
	summary := summarize.Build(result, contextSnapshot)
	data, err := summarize.MarshalJSON(summary)
	if err != nil {
		return err
	}
	if *jsonOutput {
		fmt.Print(string(data))
		return nil
	}
	fmt.Print(string(data))
	return nil
}

func runStatus(args []string) error {
	fs := flag.NewFlagSet("status", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	configPath := fs.String("config", defaultConfigPath, "config file to read")
	checkPath := fs.String("check", defaultStatePath, "latest check result JSON to read")
	contextPath := fs.String("context", defaultContextPath, "context JSON to read")
	reviewPath := fs.String("review", defaultReviewPath, "review Markdown to inspect")
	jsonOutput := fs.Bool("json", false, "print status JSON to stdout")
	if err := fs.Parse(args); err != nil {
		return err
	}

	cfg, err := config.Load(*configPath)
	if err != nil {
		return err
	}
	result, err := status.Collect(".", cfg, status.Paths{
		Config:  *configPath,
		Check:   *checkPath,
		Context: *contextPath,
		Review:  *reviewPath,
	})
	if err != nil {
		return err
	}
	data, err := status.MarshalJSON(result)
	if err != nil {
		return err
	}
	if *jsonOutput {
		fmt.Print(string(data))
		return nil
	}
	fmt.Print(string(data))
	return nil
}

func runLLM(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("missing llm subcommand")
	}
	switch args[0] {
	case "ping":
		return runLLMPing(args[1:])
	default:
		return fmt.Errorf("unknown llm subcommand %q", args[0])
	}
}

func runLLMPing(args []string) error {
	fs := flag.NewFlagSet("llm ping", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	configPath := fs.String("config", defaultConfigPath, "config file to read")
	if err := fs.Parse(args); err != nil {
		return err
	}

	cfg, err := config.Load(*configPath)
	if err != nil {
		return err
	}
	status, err := llm.Ping(cfg.LLM)
	if err != nil {
		return err
	}
	fmt.Printf("provider: %s\n", status.Provider)
	fmt.Printf("base_url: %s\n", status.BaseURL)
	if status.Model != "" {
		fmt.Printf("model: %s\n", status.Model)
	}
	fmt.Printf("status: %s\n", status.Status)
	if len(status.Models) > 0 {
		fmt.Printf("models:\n")
		for _, model := range status.Models {
			fmt.Printf("  - %s\n", model)
		}
	}
	return nil
}

func printUsage() {
	fmt.Fprintln(os.Stdout, `dh - development harness CLI

Usage:
  dh init [-config harness.yaml] [-force]
  dh check [--json] [--profile <name>] [-config harness.yaml] [-state .harness/last-check.json]
  dh context [--summary] [-config harness.yaml] [-out .harness/context.json]
  dh report [-input .harness/last-check.json] [-out reports]
  dh review [--failed] [--dry-run] [-prompt-out .harness/review-prompt.md] [-config harness.yaml] [-context .harness/context.json] [-state .harness/last-check.json] [-out .harness/review.md]
  dh status --json [-config harness.yaml]
  dh summarize-failure --json [-state .harness/last-check.json] [-context .harness/context.json]
  dh llm ping [-config harness.yaml]`)
}
