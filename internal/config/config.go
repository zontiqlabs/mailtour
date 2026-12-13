// Package config reads the service configuration from environment variables.
package config

import (
	"errors"
	"fmt"
	"os"
)

type Config struct {
	// DATABASE_URL: a PostgreSQL connection string.
	DatabaseURL string
	// MASTER_KEY: manages tenants.
	MasterKey string
	// INBOUND_EMAIL_KEY: used by the mail receiver to hand over emails.
	InboundEmailKey string
	// LISTEN_ADDR: the HTTP listen address. Default :8080.
	ListenAddr string
	// ANTHROPIC_API_KEY: reads emails with Claude.
	AnthropicAPIKey string
	// ANTHROPIC_MODEL: the Claude model. Empty means extract.DefaultModel.
	AnthropicModel string
}

// minKeyLength keeps configured keys from being guessable.
const minKeyLength = 32

func FromEnv() (Config, error) {
	c := Config{
		DatabaseURL:     os.Getenv("DATABASE_URL"),
		MasterKey:       os.Getenv("MASTER_KEY"),
		InboundEmailKey: os.Getenv("INBOUND_EMAIL_KEY"),
		ListenAddr:      os.Getenv("LISTEN_ADDR"),
		AnthropicAPIKey: os.Getenv("ANTHROPIC_API_KEY"),
		AnthropicModel:  os.Getenv("ANTHROPIC_MODEL"),
	}
	if c.ListenAddr == "" {
		c.ListenAddr = ":8080"
	}

	var errs []error
	if c.DatabaseURL == "" {
		errs = append(errs, errors.New("DATABASE_URL is required"))
	}
	if c.AnthropicAPIKey == "" {
		errs = append(errs, errors.New("ANTHROPIC_API_KEY is required"))
	}
	for name, value := range map[string]string{
		"MASTER_KEY":        c.MasterKey,
		"INBOUND_EMAIL_KEY": c.InboundEmailKey,
	} {
		if len(value) < minKeyLength {
			errs = append(errs, fmt.Errorf("%s must be at least %d characters", name, minKeyLength))
		}
	}
	if c.MasterKey != "" && c.MasterKey == c.InboundEmailKey {
		errs = append(errs, errors.New("MASTER_KEY and INBOUND_EMAIL_KEY must differ"))
	}
	return c, errors.Join(errs...)
}
