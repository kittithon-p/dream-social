package config

import (
	"testing"

	"gopkg.in/yaml.v3"
)

// A Traefik on the same server publishes every container that is not switched off. Only caddy may be reached from
// outside, and it reaches the others by names that nobody else on a shared network would use.
func TestOnlyCaddyMayBeRoutedToFromOutside(t *testing.T) {
	for _, file := range []string{"docker-compose.yml", "docker-compose.monitoring.yml", "infrastructure/deployment/compose.local.yml"} {
		var compose struct {
			Services map[string]struct {
				Labels map[string]string `yaml:"labels"`
			} `yaml:"services"`
		}
		if err := yaml.Unmarshal([]byte(readRepoFile(t, file)), &compose); err != nil {
			t.Fatalf("%s: %v", file, err)
		}
		for name, s := range compose.Services {
			if name != "caddy" && s.Labels["traefik.enable"] != "false" {
				t.Errorf("%s: service %s lacks traefik.enable=false", file, name)
			}
		}
	}
}
