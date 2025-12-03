package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// Config holds runtime configuration pulled from env vars or a config file.
type Config struct {
	OrganizationURL string `json:"organization_url"`
	Project         string `json:"project"`
	PAT             string `json:"pat"`
}

// Load returns configuration using env vars as the highest priority and a JSON
// config file (defaults to ~/.azdo-tui.json) as a fallback. An error is
// returned if required fields are missing.
func Load() (Config, error) {
	cfg := Config{}

	fileCfg, _ := loadFromFile()
	mergeConfig(&cfg, fileCfg)
	mergeConfig(&cfg, loadFromEnv())

	if err := validate(cfg); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

func loadFromEnv() Config {
	return Config{
		OrganizationURL: os.Getenv("AZDO_ORG_URL"),
		Project:         os.Getenv("AZDO_PROJECT"),
		PAT:             os.Getenv("AZDO_PAT"),
	}
}

func loadFromFile() (Config, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return Config{}, err
	}
	path := filepath.Join(home, ".azdo-tui.json")
	data, err := os.ReadFile(path)
	if err != nil {
		return Config{}, err
	}
	cfg := Config{}
	if err := json.Unmarshal(data, &cfg); err != nil {
		return Config{}, fmt.Errorf("failed to parse config file %s: %w", path, err)
	}
	return cfg, nil
}

func mergeConfig(target *Config, incoming Config) {
	if incoming.OrganizationURL != "" {
		target.OrganizationURL = incoming.OrganizationURL
	}
	if incoming.Project != "" {
		target.Project = incoming.Project
	}
	if incoming.PAT != "" {
		target.PAT = incoming.PAT
	}
}

func validate(cfg Config) error {
	if cfg.OrganizationURL == "" || cfg.Project == "" || cfg.PAT == "" {
		return errors.New("missing configuration: set AZDO_ORG_URL, AZDO_PROJECT, and AZDO_PAT or provide ~/.azdo-tui.json")
	}
	return nil
}
