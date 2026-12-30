package workspace

import (
	"bytes"
	"fmt"
	"os"

	"go.yaml.in/yaml/v3"
)

// Config is the content of .workspace/config.yaml
type Config struct {
	Name        string            `yaml:"name"`
	Description string            `yaml:"description"`
	Template    string            `yaml:"template"`
	Version     ConfigVersion     `yaml:"version"`
	Answers     map[string]string `yaml:"answers,omitempty"`
}

// ConfigVersion holds the versions of what created the workspace
type ConfigVersion struct {
	Workspace string `yaml:"workspace"`
	Template  string `yaml:"template"`
}

// Config reads the configuration of the workspace
func (w Workspace) Config() (Config, error) {
	var cfg Config
	path := w.MetaPath("config.yaml")
	data, err := os.ReadFile(path) // #nosec G304 - path of a registered workspace
	if err != nil {
		return cfg, err
	}
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return cfg, fmt.Errorf("cannot parse %s: %w", path, err)
	}
	return cfg, nil
}

func (c Config) marshal() ([]byte, error) {
	var buf bytes.Buffer
	buf.WriteString("---\n")
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(c); err != nil {
		return nil, err
	}
	return buf.Bytes(), enc.Close()
}
