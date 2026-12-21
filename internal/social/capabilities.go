// Package social will host the provider adapters (Phase 2/3). Phase 1 ships the capability matrix: what each
// platform's official API really supports, with the Thai reason shown when the UI disables a feature.
// Source: internal/social/capabilities.yaml, extracted from docs/SOCIAL_API_MATRIX.md (verified 2026-12-21).
package social

import (
	_ "embed"
	"fmt"
	"slices"
	"strings"
	"sync"

	"gopkg.in/yaml.v3"
)

// Status values.
const (
	Supported    = "supported"
	Partial      = "partial"
	NotSupported = "not_supported"
	Unverified   = "unverified"
)

// Capability is one row of the matrix.
type Capability struct {
	Status   string `yaml:"status" json:"status"`
	ReasonTH string `yaml:"reason_th" json:"reason_th,omitempty"`
	Source   string `yaml:"source" json:"source"`
	Note     string `yaml:"note" json:"note,omitempty"`
}

// Enabled reports whether the feature may be offered without extra conditions.
func (c Capability) Enabled() bool { return c.Status == Supported }

// Platform describes one provider.
type Platform struct {
	DisplayName  string                `yaml:"display_name" json:"display_name"`
	APIVersion   string                `yaml:"api_version" json:"api_version"`
	Capabilities map[string]Capability `yaml:"capabilities" json:"capabilities"`
}

// Matrix is the whole document.
type Matrix struct {
	SchemaVersion  int                 `yaml:"schema_version" json:"schema_version"`
	VerifiedAt     string              `yaml:"verified_at" json:"verified_at"`
	CapabilityKeys []string            `yaml:"capability_keys" json:"capability_keys"`
	Platforms      map[string]Platform `yaml:"platforms" json:"platforms"`
}

//go:embed capabilities.yaml
var rawMatrix []byte

var (
	once   sync.Once
	matrix *Matrix
	errMat error
)

// Load parses and validates the embedded matrix once.
func Load() (*Matrix, error) {
	once.Do(func() { matrix, errMat = Parse(rawMatrix) })
	return matrix, errMat
}

// Parse decodes and validates a matrix document.
func Parse(b []byte) (*Matrix, error) {
	var m Matrix
	if err := yaml.Unmarshal(b, &m); err != nil {
		return nil, fmt.Errorf("social: capabilities.yaml: %w", err)
	}
	return &m, m.Validate()
}

// Validate enforces the matrix rules: every platform lists every capability, statuses are known, a Thai reason exists
// whenever a feature is not fully supported (so the UI can always explain why it is disabled), and sources are
// official https URLs.
func (m *Matrix) Validate() error {
	if len(m.CapabilityKeys) == 0 || len(m.Platforms) == 0 {
		return fmt.Errorf("social: matrix is empty")
	}
	var problems []string
	for key, p := range m.Platforms {
		for _, ck := range m.CapabilityKeys {
			c, ok := p.Capabilities[ck]
			if !ok {
				problems = append(problems, key+"."+ck+": missing")
				continue
			}
			if !slices.Contains([]string{Supported, Partial, NotSupported, Unverified}, c.Status) {
				problems = append(problems, key+"."+ck+": unknown status "+c.Status)
			}
			if c.Status != Supported && strings.TrimSpace(c.ReasonTH) == "" {
				problems = append(problems, key+"."+ck+": reason_th required")
			}
			if !strings.HasPrefix(c.Source, "https://") {
				problems = append(problems, key+"."+ck+": source must be an https URL")
			}
		}
	}
	if len(problems) > 0 {
		slices.Sort(problems)
		return fmt.Errorf("social: invalid capability matrix:\n  %s", strings.Join(problems, "\n  "))
	}
	return nil
}

// Capability returns one entry; ok is false for unknown platform/capability (treat as not supported).
func (m *Matrix) Capability(platform, capability string) (Capability, bool) {
	p, ok := m.Platforms[platform]
	if !ok {
		return Capability{}, false
	}
	c, ok := p.Capabilities[capability]
	return c, ok
}
