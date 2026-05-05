# dev-harness

**dev-harness is a local-first quality control plane for coding agents.**

It turns project checks, git state, context, failures, and reviews into deterministic, machine-readable artifacts that coding agents (Codex, Claude, Gemini, Cursor), CI pipelines, and humans share without translation.

The command name is `dh`.

## What it is — and what it is not

`dh` sits beside the coding agent, not in front of it. It does not run the agent, orchestrate workflows, or compete on review intelligence.

| Tool | Role |
|---|---|
| Archon | AI coding workflow engine — plan → implement → validate → PR |
| harness.lol | Unified execution interface for agent CLIs |
| Claude Agent SDK | SDK for building agents |
| **dev-harness** | Quality control plane: turns checks, git state, context, and failures into deterministic artifacts that agents and CI can read |

`dh` is the layer that makes your existing quality gates legible to AI agents. It does not replace them.

## How it fits in the agent loop

```
agent implements
    ↓
dh check --profile fast --json   # run a cheap gate
    ↓
dh summarize-failure --json      # compress failures without calling LLM
    ↓
dh context --summary             # observe project state
    ↓
dh status --json                 # decide next action
    ↓
dh review --failed               # optional: LLM review of failures
```

Each step writes a `.harness/` artifact. Check and context artifacts carry git `HEAD` and diff metadata so agents and CI can detect staleness without guessing. Checks can also be skipped deterministically when `run_when.changed_files_match` does not match the current diff. `dh check` is intended for read-only checks; use separate fix commands for mutating repairs.

## Design principles

**Deterministic first.** Tests, lint, typecheck, and git state are resolved mechanically before any LLM is invoked. `dh summarize-failure --json` extracts evidence and likely files from check output without calling a model.

**Agent-readable.** JSON over Markdown. Core agent-facing commands (`check`, `summarize-failure`, `status`) expose `--json` flags. `dh context` uses `--summary` for lightweight output. The artifact schema is stable and versioned.

**Provider-neutral.** No dependency on a specific agent SDK. Codex, Claude Code, Gemini, Cursor, and CI scripts all read the same `.harness/` artifacts.

**Local-first, repo-local.** Each repository carries its own `harness.yaml`. Quality gates are explicit and version-controlled alongside the code they guard.

**Provenance and staleness.** Check and context artifacts record the git `HEAD` and diff hash at the time they were written. `dh status --json` marks them stale when the repository has moved on, and marks the review stale when it predates the latest check or context artifact.

## Install

```sh
go install ./cmd/dh
```

Or run without installing:

```sh
go run ./cmd/dh --help
```

## Quick Start

```sh
dh init
```

Edit the generated `harness.yaml`:

```yaml
project:
  name: my-project
  type: generic

checks:
  - name: test
    command: npm test
    profiles:
      - fast
      - full
    timeout_seconds: 300
  - name: lint
    command: npm run lint
    profiles:
      - instant
      - fast
      - full
    timeout_seconds: 60

context:
  include:
    - src/**
    - package.json
  exclude:
    - node_modules/**
    - dist/**
    - .env
    - "**/*.pem"
    - "**/*.key"
```

> **Security note:** `dh context` captures file contents matched by `context.include`. Always exclude secret files — `.env`, credential files, private keys — using `context.exclude`. See the security section below.

## Commands

### `dh check [--json] [--profile <name>] [--force]`

Runs all checks defined in `harness.yaml` sequentially. Captures stdout, stderr, exit code, and duration. Writes `.harness/last-check.json`. Exits non-zero when any check fails.

`--json` prints the result to stdout in addition to writing the file. Use this in CI and agent integrations.

`--profile` narrows execution to checks whose `profiles` include the requested profile. Checks without `profiles` run in every profile. Checks with `run_when.changed_files_match` are marked `skipped` when the current diff does not match.

`--force` ignores `run_when.changed_files_match` and runs all checks selected by profile.

Skipped checks include `skip_reason`, `run_when`, and `matched_files` in the JSON result so agents can see why a gate did not run. Forced runs are recorded as `forced: true` in the check result JSON and in `dh status --json`.

### `dh summarize-failure --json`

Reads `.harness/last-check.json` and `.harness/context.json`. Extracts failed checks, evidence lines, output tails, and likely affected files — without calling an LLM. Skipped checks are ignored. This is the preferred failure signal for agents deciding where to inspect or edit next.

### `dh context [--summary]`

Captures a project snapshot to `.harness/context.json`: project metadata, git branch, diff against HEAD, changed files, and contents of files matched by `context.include`.

`--summary` also prints lightweight JSON to stdout:

```json
{
  "project": "my-project",
  "branch": "main",
  "changed_files_count": 3,
  "files_count": 17,
  "diff_bytes": 1240,
  "context_bytes": 47231,
  "truncated_files": []
}
```

### `dh status --json`

Prints current artifact state, git dirty state, skipped check count, LLM settings, and suggested next actions. This is the recommended entry point for agents that need to decide whether to run `check`, `context`, or `review`.

Artifacts are marked stale when their recorded git `HEAD` or diff hash does not match the current repository state.

`status` also reports `last_check_profile`, which helps agents decide whether a cheap gate or a full gate was last run.

### `dh review --failed [--dry-run] [--prompt-out <path>]`

Reads failed checks, git diff, changed files, and context files. Assembles a prompt within the configured byte budget and sends it to the local LLM. Writes output to `.harness/review.md`.

Use `--dry-run --prompt-out .harness/review-prompt.md` to inspect the assembled prompt without calling the LLM.

### `dh report`

Reads `.harness/last-check.json` and writes:

- `reports/harness-report.json` — for automation and CI artifact storage
- `reports/harness-report.md` — for humans and pull request comments

### `dh llm ping`

Checks connectivity to the configured local LLM provider.

## Profiles

Profiles let the same `harness.yaml` drive cheap agent loops and heavier CI gates.

- `instant` - editor-time checks such as format and very cheap lint
- `fast` - agent loop checks such as lint, typecheck, and unit tests
- `full` - pre-PR or human-review checks, including heavier tests
- `ci` - CI-specific gates such as integration, e2e, and security scans

Recommended hook usage:

```yaml
checks:
  - name: format
    command: biome format --check src
    profiles: [instant, fast, full]

  - name: lint
    command: biome check src
    profiles: [fast, full]

  - name: unit-test
    command: npm test
    profiles: [fast, full]

  - name: e2e
    command: npm run e2e
    profiles: [full, ci]
```

Claude Code Hook example:

```json
{
  "hooks": {
    "PostToolUse": [
      {
        "matcher": "Edit|Write",
        "hooks": [
          {
            "type": "command",
            "command": "dh check --profile instant --json"
          }
        ]
      }
    ],
    "Stop": [
      {
        "hooks": [
          {
            "type": "command",
            "command": "dh check --profile fast --json"
          },
          {
            "type": "command",
            "command": "dh summarize-failure --json"
          }
        ]
      }
    ]
  }
}
```

`run_when.changed_files_match` is the other execution filter. Use it when a check should only run for specific file types or paths, and leave `profiles` for coarse execution sets like `instant`, `fast`, `full`, and `ci`.
Checks should be read-only by default. If a command mutates files, prefer a separate `dh fix-*` command rather than putting the mutation behind `dh check`.

## Config schema

```yaml
project:
  name: string          # required
  type: string          # optional label

checks:
  - name: string        # required, unique
    command: string     # required shell command
    profiles: [string, ...]  # optional execution profiles
    run_when:
      changed_files_match: [glob, ...]  # optional diff filter
    timeout_seconds: int       # default 300
    working_dir: string        # optional
    env:                       # optional key/value map
      KEY: value

context:
  include: [glob, ...]  # files to capture
  exclude: [glob, ...]  # files to skip (use for secrets)

llm:
  provider: ollama      # default
  base_url: string      # default http://localhost:11434
  model: string

review:
  max_prompt_bytes: int        # default 30000
  max_diff_bytes: int          # default 10000
  max_check_output_bytes: int  # default 12000
  max_file_bytes: int          # default 8000
```

## Security: secret redaction

`dh context` captures file contents and `dh review` forwards them to an LLM. If `context.include` matches files containing secrets — `.env`, tokens, private keys — those secrets will be written to `.harness/context.json` and may be sent to a local or remote LLM.

**Always set `context.exclude` before running `dh context` on a real project.**

Recommended baseline:

```yaml
context:
  exclude:
    - .env
    - .env.*
    - "**/*.pem"
    - "**/*.key"
    - "**/*.p12"
    - "**/credentials*"
    - "**/secrets*"
    - node_modules/**
    - .git/**
```

A built-in redaction layer with pattern matching for common secret formats (`API_KEY=`, `TOKEN=`, `-----BEGIN`) is on the roadmap.

## Repository layout

```
cmd/dh/              CLI entry point
internal/config/     YAML config loading and validation
internal/checks/     check execution and output capture
internal/report/     JSON and Markdown report writers
internal/context/    project context snapshot generation
internal/git/        branch, diff, and changed-file collection
internal/llm/        local LLM provider connectivity
internal/review/     review prompt assembly and output
examples/            sample harness configs
reports/             generated report output
```

## Roadmap

Next:

- `dh agent-brief --json` — single unified JSON aggregating status, check summary, context summary, failure summary, and next actions; the recommended first call for any coding agent integration
- Secret redaction — pattern-based scrubbing of known secret formats before context capture and prompt assembly
- `dh doctor` — validate config, check for common misconfigurations, warn on missing excludes
- CI artifact mode — structured output suitable for GitHub Actions annotations and artifact upload

Not planned:

- Workflow orchestration (plan → implement → PR loops)
- Agent runner or unified agent CLI
- Competing on LLM review quality
- Automatic fix loops
- Web UI
- Plugin sandboxing
