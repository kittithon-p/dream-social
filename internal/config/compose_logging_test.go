package config

import (
	"testing"

	"gopkg.in/yaml.v3"
)

// A container log without a size limit fills the disk, and a full disk stops publishing.
func TestEveryServiceRotatesItsLog(t *testing.T) {
	for _, file := range []string{"docker-compose.yml", "docker-compose.monitoring.yml"} {
		var compose struct {
			Services map[string]struct {
				Logging struct {
					Options map[string]string `yaml:"options"`
				} `yaml:"logging"`
			} `yaml:"services"`
		}
		if err := yaml.Unmarshal([]byte(readRepoFile(t, file)), &compose); err != nil {
			t.Fatalf("%s: %v", file, err)
		}
		if len(compose.Services) == 0 {
			t.Fatalf("%s: no services found", file)
		}
		for name, s := range compose.Services {
			if s.Logging.Options["max-size"] == "" || s.Logging.Options["max-file"] == "" {
				t.Errorf("%s: service %s has no log limit", file, name)
			}
		}
	}
}
