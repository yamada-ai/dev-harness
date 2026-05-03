# dev-harness

`dev-harness` is a project-local control plane for coding agents, local LLMs, CI, and human CLI workflows. It exposes deterministic, machine-readable project state, checks, context, and failure signals that tools such as Codex, Claude, Gemini, Cursor, and CI can share.

The command name is `dh`.

This is not intended to become an all-purpose AI reviewer or autonomous coding agent. The CLI is the control surface around development work: it runs checks, captures observable results, summarizes failures, and writes artifacts that humans, CI jobs, and agent integrations can consume safely.

## Phase 1 Scope

Phase 1 prioritizes practical local use:

- `dh init` creates a `harness.yaml` starter config.
- `dh check` reads `harness.yaml`, runs configured checks, captures `stdout`, `stderr`, exit code, and duration, then stores the latest result in `.harness/last-check.json`.
- `dh context` captures a project snapshot for future review and LLM workflows.
- `dh report` reads the latest check result and writes `reports/harness-report.json` plus `reports/harness-report.md`.
- `dh review --failed` sends failed checks plus context to the configured LLM and writes `.harness/review.md`.
- `dh summarize-failure --json` compresses failed check output into deterministic JSON for agents.
- `dh llm ping` checks connectivity to a configured local LLM provider.

The implementation is a single Go CLI. Configuration is YAML. SDKs, plugin systems, IRs, web UI, and full LLM workflows are intentionally out of scope for the MVP.

## Install From Source

```sh
go install ./cmd/dh
```

Or run without installing:

```sh
go run ./cmd/dh --help
```

## Quick Start

Create a config:

```sh
dh init
```

Edit `harness.yaml`:

```yaml
project:
  name: sample-project
  type: generic

checks:
  - name: test
    command: npm test
    timeout_seconds: 300
  - name: lint
    command: npm run lint
    timeout_seconds: 300

context:
  include:
    - src/**
    - package.json
  exclude:
    - node_modules/**
    - dist/**
```

Run checks:

```sh
dh check
```

Print machine-readable check results:

```sh
dh check --json
```

Capture project context:

```sh
dh context
```

Print a lightweight context summary for agents:

```sh
dh context --summary
```

Inspect the current harness state:

```sh
dh status --json
```

Summarize failed checks for agents:

```sh
dh summarize-failure --json
```

Write reports:

```sh
dh report
```

Review failed checks with the local LLM:

```sh
dh review --failed
```

Inspect the exact prompt without calling the LLM:

```sh
dh review --failed --dry-run --prompt-out .harness/review-prompt.md
```

Check the local LLM endpoint:

```sh
dh llm ping
```

## Config Schema

The Phase 1 schema is intentionally small:

- `project.name`: required project display name.
- `project.type`: optional project type label.
- `checks`: required list of checks.
- `checks[].name`: required unique check name.
- `checks[].command`: required shell command.
- `checks[].timeout_seconds`: optional timeout. Defaults to 300 seconds.
- `checks[].working_dir`: optional command working directory.
- `checks[].env`: optional map of environment variables.
- `context.include`: optional glob-like paths to include in `dh context`.
- `context.exclude`: optional glob-like paths to exclude from `dh context`.
- `llm.provider`: optional LLM provider. Phase 1 supports `ollama`.
- `llm.base_url`: optional provider URL. Defaults to `http://localhost:11434`.
- `llm.model`: optional default model name for future LLM commands.
- `review.max_prompt_bytes`: optional total prompt budget. Defaults to `30000`.
- `review.max_diff_bytes`: optional diff budget. Defaults to `10000`.
- `review.max_check_output_bytes`: optional check output budget. Defaults to `12000`.
- `review.max_file_bytes`: optional per-file content budget. Defaults to `8000`.

Commands are executed sequentially. A failing check does not stop later checks from running. `dh check` exits non-zero when any check fails.

`dh check --json` prints the same check result model written to `.harness/last-check.json`, making it suitable for CI and agent callers.

`dh status --json` prints the latest artifact state, Git dirty state, LLM settings, and suggested next actions. This is the preferred entry point for coding agents that need to decide whether to run check, context, or review.

Check and context artifacts include Git `head` and `diff_hash` metadata. `dh status --json` marks them stale when they do not match the current repository state. Review output is marked stale when the latest review is older than the current check or context artifact.

`dh summarize-failure --json` reads `.harness/last-check.json` and, when available, `.harness/context.json`. It extracts failed checks, important evidence lines, output tails, and likely files without calling an LLM. This is the preferred input for agents that need to decide where to inspect or edit next.

Phase 1.5 can ping the provider and generate a first-pass review from local context and failed checks. It is intentionally a narrow review command, not an autonomous fix loop.

## Context

`dh context` writes:

```text
.harness/context.json
```

The context snapshot is the stable input layer for later commands such as `dh review`, `dh fix`, or test suggestion workflows. It currently contains:

- project metadata
- current Git branch
- Git diff against `HEAD`
- changed and untracked files
- files matched by `context.include` and filtered by `context.exclude`

File contents are capped at 200 KiB per file and marked with `truncated: true` when capped. This keeps the snapshot usable before a more explicit token budget and secret redaction layer exists.

`dh context --summary` updates `.harness/context.json` and prints lightweight JSON to stdout:

```json
{
  "project": "dev-harness",
  "branch": "main",
  "changed_files_count": 0,
  "files_count": 17,
  "diff_bytes": 0,
  "context_bytes": 47231,
  "truncated_files": []
}
```

## Review

`dh review --failed` reads:

```text
harness.yaml
.harness/context.json
.harness/last-check.json
```

It extracts failed checks, adds the Git diff, changed files, and context files, then sends the assembled prompt to Ollama `/api/generate`. The output is written to:

```text
.harness/review.md
```

If there are no failed checks, `dh review --failed` writes a short Markdown note and does not call the LLM.

For debugging review quality, use:

```sh
dh review --failed --dry-run --prompt-out .harness/review-prompt.md
```

This writes the assembled prompt, prints prompt byte and approximate token counts, and skips the LLM call. Review output includes provider, model, prompt size, approximate token count, and selected check count.

Review prompt assembly is budgeted by bytes. Failed check output, changed files, and diff are prioritized over unchanged context files. The default prompt budget is 30 KiB.

## Reports

`dh check` writes the latest raw result to:

```text
.harness/last-check.json
```

`dh report` writes:

```text
reports/harness-report.json
reports/harness-report.md
```

The JSON report is intended for automation. The Markdown report is intended for humans and pull request comments.

## Repository Layout

```text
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

## Future Phases

Likely next steps:

- context bundle generation from `context.include` and `context.exclude`
- git diff and changed-file awareness
- CI-oriented output modes
- review prompt/report templates
- provider interfaces for local LLMs such as Ollama
- adapter or plugin boundaries after real usage patterns are clear
- TypeScript SDK or config DSL only after the YAML schema stabilizes

Not planned for Phase 1:

- advanced IR
- static analysis engines
- automatic test generation
- multi-agent orchestration
- web UI
- complex plugin sandboxing
- TypeScript SDK
