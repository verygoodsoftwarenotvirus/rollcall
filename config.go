package rollcall

import (
	"fmt"
	"os"
	"strings"

	"gopkg.in/yaml.v3"
)

// FileConfig represents the top-level YAML configuration file.
type FileConfig struct {
	Checks []FileCheckConfig `yaml:"checks"`
}

// FileCheckConfig represents a single check definition in the YAML config.
type FileCheckConfig struct {
	SourcePkg       string         `yaml:"source_pkg"`
	PatternType     string         `yaml:"pattern_type"`
	TargetFieldName string         `yaml:"target_field_name,omitempty"`
	Description     string         `yaml:"description"`
	TypeFilter      TypeFilterSpec `yaml:"type_filter"`
	TargetPkgs      []string       `yaml:"target_pkgs"`
}

// TypeFilterSpec defines a declarative type name filter.
type TypeFilterSpec struct {
	HasSuffix   string   `yaml:"has_suffix,omitempty"`
	HasPrefix   string   `yaml:"has_prefix,omitempty"`
	ContainsAny []string `yaml:"contains_any,omitempty"`
}

// ToFunc converts a declarative filter spec into a predicate function.
func (f *TypeFilterSpec) ToFunc() (func(string) bool, error) {
	hasSuffix := f.HasSuffix != ""
	hasPrefix := f.HasPrefix != ""
	hasContainsAny := len(f.ContainsAny) > 0

	if !hasSuffix && !hasPrefix && !hasContainsAny {
		return nil, fmt.Errorf("type_filter must specify at least one of: has_suffix, has_prefix, contains_any")
	}

	return func(s string) bool {
		if hasSuffix && !strings.HasSuffix(s, f.HasSuffix) {
			return false
		}
		if hasPrefix && !strings.HasPrefix(s, f.HasPrefix) {
			return false
		}
		if hasContainsAny {
			found := false
			for _, sub := range f.ContainsAny {
				if strings.Contains(s, sub) {
					found = true
					break
				}
			}
			if !found {
				return false
			}
		}
		return true
	}, nil
}

// ToCheckConfig converts a file config entry into a library CheckConfig.
func (f *FileCheckConfig) ToCheckConfig() (*CheckConfig, error) {
	filter, err := f.TypeFilter.ToFunc()
	if err != nil {
		return nil, fmt.Errorf("check %q: %w", f.Description, err)
	}

	return &CheckConfig{
		TypeFilter:      filter,
		SourcePkg:       f.SourcePkg,
		PatternType:     f.PatternType,
		TargetFieldName: f.TargetFieldName,
		Description:     f.Description,
		TargetPkgs:      f.TargetPkgs,
	}, nil
}

// LoadConfig reads and parses a YAML configuration file.
func LoadConfig(path string) (*FileConfig, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("reading config file: %w", err)
	}

	var config FileConfig
	if unmarshalErr := yaml.Unmarshal(data, &config); unmarshalErr != nil {
		return nil, fmt.Errorf("parsing config file: %w", unmarshalErr)
	}

	return &config, nil
}
