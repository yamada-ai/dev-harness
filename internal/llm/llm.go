package llm

import (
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
	defaultTimeout  = 5 * time.Second
)

type Status struct {
	Provider string
	BaseURL  string
	Model    string
	Status   string
	Models   []string
}

func Ping(cfg config.LLMConfig) (*Status, error) {
	if cfg.Provider == "" {
		cfg.Provider = defaultProvider
	}
	if cfg.BaseURL == "" {
		cfg.BaseURL = defaultBaseURL
	}
	if cfg.Provider != "ollama" {
		return nil, fmt.Errorf("unsupported llm provider %q", cfg.Provider)
	}
	return pingOllama(cfg)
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
