package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/yamada2/dev-harness/internal/config"
)

const (
	defaultProvider = "ollama"
	defaultBaseURL  = "http://localhost:11434"
	defaultModel    = "qwen3.5:4b"
	defaultTimeout  = 5 * time.Second
)

type Status struct {
	Provider string
	BaseURL  string
	Model    string
	Status   string
	Models   []string
}

type Settings struct {
	Provider string `json:"provider"`
	BaseURL  string `json:"base_url"`
	Model    string `json:"model"`
}

func Resolve(cfg config.LLMConfig) Settings {
	cfg = withDefaults(cfg)
	return Settings{
		Provider: cfg.Provider,
		BaseURL:  strings.TrimRight(cfg.BaseURL, "/"),
		Model:    cfg.Model,
	}
}

func Ping(cfg config.LLMConfig) (*Status, error) {
	cfg = withDefaults(cfg)
	if cfg.Provider != "ollama" {
		return nil, fmt.Errorf("unsupported llm provider %q", cfg.Provider)
	}
	return pingOllama(cfg)
}

func Generate(cfg config.LLMConfig, prompt string) (string, error) {
	cfg = withDefaults(cfg)
	if cfg.Provider != "ollama" {
		return "", fmt.Errorf("unsupported llm provider %q", cfg.Provider)
	}
	return generateOllama(cfg, prompt)
}

func withDefaults(cfg config.LLMConfig) config.LLMConfig {
	if cfg.Provider == "" {
		cfg.Provider = defaultProvider
	}
	if cfg.BaseURL == "" {
		cfg.BaseURL = defaultBaseURL
	}
	if cfg.Model == "" {
		cfg.Model = defaultModel
	}
	return cfg
}

func pingOllama(cfg config.LLMConfig) (*Status, error) {
	baseURL := strings.TrimRight(cfg.BaseURL, "/")
	client := &http.Client{Timeout: defaultTimeout}
	ctx, cancel := context.WithTimeout(context.Background(), defaultTimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, baseURL+"/api/tags", nil)
	if err != nil {
		return nil, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("ping ollama: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("ping ollama: unexpected status %s", resp.Status)
	}

	models, err := parseOllamaTags(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("parse ollama tags: %w", err)
	}

	return &Status{
		Provider: cfg.Provider,
		BaseURL:  baseURL,
		Model:    cfg.Model,
		Status:   "ok",
		Models:   models,
	}, nil
}

func parseOllamaTags(r io.Reader) ([]string, error) {
	var tags struct {
		Models []struct {
			Name string `json:"name"`
		} `json:"models"`
	}
	if err := json.NewDecoder(r).Decode(&tags); err != nil {
		return nil, err
	}
	models := make([]string, 0, len(tags.Models))
	for _, model := range tags.Models {
		models = append(models, model.Name)
	}
	return models, nil
}

func generateOllama(cfg config.LLMConfig, prompt string) (string, error) {
	baseURL := strings.TrimRight(cfg.BaseURL, "/")
	body, err := json.Marshal(map[string]any{
		"model":  cfg.Model,
		"prompt": prompt,
		"stream": false,
		"think":  false,
	})
	if err != nil {
		return "", err
	}

	client := &http.Client{Timeout: 2 * time.Minute}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, baseURL+"/api/generate", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("generate ollama: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("generate ollama: unexpected status %s", resp.Status)
	}
	response, err := parseOllamaGenerate(resp.Body)
	if err != nil {
		return "", fmt.Errorf("parse ollama generate: %w", err)
	}
	return response, nil
}

func parseOllamaGenerate(r io.Reader) (string, error) {
	var result struct {
		Response string `json:"response"`
	}
	if err := json.NewDecoder(r).Decode(&result); err != nil {
		return "", err
	}
	return result.Response, nil
}
