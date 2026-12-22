// Package perfdb opens the database of the performance check, and refuses any other.
package perfdb

import (
	"context"
	"errors"
	"fmt"
	"net"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Default is the database the scripts use unless PERF_DATABASE_URL says otherwise.
const Default = "postgres://test:test@127.0.0.1:55470/dream_social_perf?sslmode=disable" //nolint:gosec // G101: a local test database

// Open connects only when every host of url is this machine and the database name ends in _perf.
func Open(ctx context.Context, url string) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		return nil, errors.New("PERF_DATABASE_URL is not a valid PostgreSQL URL")
	}
	// The parsed configuration also covers hosts given by query parameters or the PG* variables.
	c := cfg.ConnConfig
	hosts := []string{c.Host}
	for _, f := range c.Fallbacks {
		hosts = append(hosts, f.Host)
	}
	for _, h := range hosts {
		if ip := net.ParseIP(h); h != "localhost" && (ip == nil || !ip.IsLoopback()) {
			return nil, fmt.Errorf("refusing host %q: the performance data goes to this machine only", h)
		}
	}
	if !strings.HasSuffix(c.Database, "_perf") {
		return nil, fmt.Errorf("refusing database %q: its name must end in _perf", c.Database)
	}
	return pgxpool.NewWithConfig(ctx, cfg)
}
