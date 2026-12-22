package config

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// When the off-site upload fails, the local backup is still recorded (as not off-site) and the script still fails.
func TestBackupRecordsLocalCopyWhenUploadFails(t *testing.T) {
	if _, err := exec.LookPath("bash"); err != nil {
		t.Skip("no bash")
	}
	bin, dir := t.TempDir(), t.TempDir()
	calls := filepath.Join(dir, "calls")
	write := func(name, script string) {
		if err := os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\n"+script+"\n"), 0o700); err != nil { //nolint:gosec // G306: a test stub must run
			t.Fatal(err)
		}
	}
	// Stands in for "docker compose": pg_dump writes something, psql and pg_restore only note their arguments.
	write("compose", `echo "$@" >> "$CALLS"; case "$*" in *pg_dump*) echo dump;; *pg_restore*) cat >/dev/null;; esac`)
	for _, c := range []struct {
		aws, want string
		fails     bool
	}{{"exit 1", ", false)", true}, {"exit 0", ", true)", false}} {
		write("aws", c.aws)
		_ = os.Remove(calls)
		cmd := exec.Command("bash", filepath.Join("..", "..", "scripts", "ops", "backup.sh"))
		cmd.Env = append(os.Environ(), "PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"), "COMPOSE=compose", "CALLS="+calls,
			"BACKUP_DIR="+dir, "BACKUP_S3_URI=s3://example-backups/x")
		out, err := cmd.CombinedOutput()
		if (err != nil) != c.fails {
			t.Errorf("aws %q: err = %v\n%s", c.aws, err, out)
		}
		recorded, _ := os.ReadFile(calls) //nolint:gosec // G304: inside the test's own directory
		if !strings.Contains(string(recorded), "INSERT INTO backup_runs") || !strings.Contains(string(recorded), c.want) {
			t.Errorf("aws %q: recorded %s", c.aws, recorded)
		}
	}
}
