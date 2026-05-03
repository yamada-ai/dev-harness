package llm

import (
	"strings"
	"testing"

	"github.com/yamada2/dev-harness/internal/config"
)

func TestParseOllamaTags(t *testing.T) {
	models, err := parseOllamaTags(strings.NewReader(`{"models":[{"name":"qwen3.5:4b"}]}`))
	if err != nil {
		t.Fatal(err)
	}
	if len(models) != 1 || models[0] != "qwen3.5:4b" {
		t.Fatalf("models = %#v", models)
	}
}

func TestParseOllamaGenerate(t *testing.T) {
	response, err := parseOllamaGenerate(strings.NewReader(`{"response":"review text"}`))
	if err != nil {
		t.Fatal(err)
	}
	if response != "review text" {
		t.Fatalf("response = %q", response)
	}
}

func TestPingRejectsUnsupportedProvider(t *testing.T) {
	_, err := Ping(config.LLMConfig{Provider: "other"})
	if err == nil {
		t.Fatal("expected error")
	}
}
