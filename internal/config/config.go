package config

import (
	"fmt"
	"os"
	"path/filepath"

	"gopkg.in/yaml.v3"
)

type Config struct {
	Project ProjectConfig `yaml:"project" json:"project"`
	Checks  []CheckConfig `yaml:"checks" json:"checks"`
	Context ContextConfig `yaml:"context" json:"context"`
	LLM     LLMConfig     `yaml:"llm,omitempty" json:"llm,omitempty"`
	Review  ReviewConfig  `yaml:"review,omitempty" json:"review,omitempty"`
}

type ProjectConfig struct {
	Name string `yaml:"name" json:"name"`
	Type string `yaml:"type" json:"type"`
}

type CheckConfig struct {
	Name           string            `yaml:"name" json:"name"`
	Command        string            `yaml:"command" json:"command"`
	Profiles       []string          `yaml:"profiles,omitempty" json:"profiles,omitempty"`
	RunWhen        RunWhenConfig     `yaml:"run_when,omitempty" json:"run_when,omitempty"`
	TimeoutSeconds int               `yaml:"timeout_seconds,omitempty" json:"timeout_seconds,omitempty"`
	WorkingDir     string            `yaml:"working_dir,omitempty" json:"working_dir,omitempty"`
	Env            map[string]string `yaml:"env,omitempty" json:"env,omitempty"`
}

type RunWhenConfig struct {
	ChangedFilesMatch []string `yaml:"changed_files_match,omitempty" json:"changed_files_match,omitempty"`
}

type ContextConfig struct {
	Include []string `yaml:"include" json:"include"`
	Exclude []string `yaml:"exclude" json:"exclude"`
}

type LLMConfig struct {
	Provider string `yaml:"provider,omitempty" json:"provider,omitempty"`
	BaseURL  string `yaml:"base_url,omitempty" json:"base_url,omitempty"`
	Model    string `yaml:"model,omitempty" json:"model,omitempty"`
}

type ReviewConfig struct {
	MaxPromptBytes      int `yaml:"max_prompt_bytes,omitempty" json:"max_prompt_bytes,omitempty"`
	MaxDiffBytes        int `yaml:"max_diff_bytes,omitempty" json:"max_diff_bytes,omitempty"`
	MaxCheckOutputBytes int `yaml:"max_check_output_bytes,omitempty" json:"max_check_output_bytes,omitempty"`
	MaxFileBytes        int `yaml:"max_file_bytes,omitempty" json:"max_file_bytes,omitempty"`
}

func Load(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read config: %w", err)
	}

	var cfg Config
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("parse config: %w", err)
	}
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	return &cfg, nil
}

func (c *Config) Validate() error {
	if c.Project.Name == "" {
		return fmt.Errorf("project.name is required")
	}
	if len(c.Checks) == 0 {
		return fmt.Errorf("checks must contain at least one check")
	}
	seen := map[string]bool{}
	for i, check := range c.Checks {
		if check.Name == "" {
			return fmt.Errorf("checks[%d].name is required", i)
		}
		if check.Command == "" {
			return fmt.Errorf("checks[%d].command is required", i)
		}
		if seen[check.Name] {
			return fmt.Errorf("duplicate check name %q", check.Name)
		}
		seen[check.Name] = true
		if check.TimeoutSeconds < 0 {
			return fmt.Errorf("checks[%d].timeout_seconds must be zero or greater", i)
		}
	}
	if c.LLM.Provider != "" && c.LLM.Provider != "ollama" {
		return fmt.Errorf("llm.provider %q is not supported in Phase 1", c.LLM.Provider)
	}
	if c.Review.MaxPromptBytes < 0 {
		return fmt.Errorf("review.max_prompt_bytes must be zero or greater")
	}
	if c.Review.MaxDiffBytes < 0 {
		return fmt.Errorf("review.max_diff_bytes must be zero or greater")
	}
	if c.Review.MaxCheckOutputBytes < 0 {
		return fmt.Errorf("review.max_check_output_bytes must be zero or greater")
	}
	if c.Review.MaxFileBytes < 0 {
		return fmt.Errorf("review.max_file_bytes must be zero or greater")
	}
	return nil
}

func WriteSample(path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil && filepath.Dir(path) != "." {
		return err
	}
	return os.WriteFile(path, []byte(SampleYAML), 0o644)
}

const SampleYAML = `project:
  name: sample-project
  type: generic

checks:
  - name: test
    command: npm test
    profiles:
      - fast
      - full
    run_when:
      changed_files_match:
        - src/**/*.ts
        - src/**/*.tsx
        - package.json
    timeout_seconds: 300
  - name: lint
    command: npm run lint
    profiles:
      - instant
      - fast
      - full
    run_when:
      changed_files_match:
        - src/**/*.ts
        - src/**/*.tsx
        - package.json
    timeout_seconds: 300

context:
  include:
    - src/**
    - package.json
  exclude:
    - node_modules/**
    - dist/**

llm:
  provider: ollama
  base_url: http://localhost:11434
  model: qwen3.5:4b

review:
  max_prompt_bytes: 30000
  max_diff_bytes: 10000
  max_check_output_bytes: 12000
  max_file_bytes: 8000
`
