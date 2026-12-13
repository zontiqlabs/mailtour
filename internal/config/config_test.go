package config

import (
	"strings"
	"testing"
)

func setValid(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://x")
	t.Setenv("MASTER_KEY", strings.Repeat("m", 32))
	t.Setenv("INBOUND_EMAIL_KEY", strings.Repeat("i", 32))
	t.Setenv("ANTHROPIC_API_KEY", "sk-test")
	t.Setenv("ANTHROPIC_MODEL", "")
	t.Setenv("LISTEN_ADDR", "")
}

func TestFromEnv(t *testing.T) {
	setValid(t)
	c, err := FromEnv()
	if err != nil {
		t.Fatal(err)
	}
	if c.AnthropicAPIKey != "sk-test" || c.AnthropicModel != "" || c.ListenAddr != ":8080" {
		t.Errorf("config %+v", c)
	}

	t.Setenv("ANTHROPIC_MODEL", "claude-sonnet-5-5")
	if c, _ := FromEnv(); c.AnthropicModel != "claude-sonnet-5-5" {
		t.Errorf("model %q", c.AnthropicModel)
	}
}

func TestFromEnvRequiresAnthropicKey(t *testing.T) {
	setValid(t)
	t.Setenv("ANTHROPIC_API_KEY", "")
	if _, err := FromEnv(); err == nil || !strings.Contains(err.Error(), "ANTHROPIC_API_KEY is required") {
		t.Errorf("got %v", err)
	}
}
