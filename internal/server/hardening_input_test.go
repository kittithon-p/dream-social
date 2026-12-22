package server_test

import (
	"context"
	"strings"
	"testing"
)

// An unauthenticated caller must not be able to make the server store or key on an arbitrarily long address.
func TestOverlongLoginInputIsRefused(t *testing.T) {
	e := newEnv(t)
	c := e.client()
	long := strings.Repeat("a", 100_000) + "@example.com"
	c.do("POST", "/api/v1/auth/login", map[string]string{"email": long, "password": "whatever"}).expectErr(t, 422, "validation_failed")
	var stored int
	if err := e.pool.QueryRow(context.Background(), "SELECT count(*) FROM audit_logs WHERE length(metadata::text) > 1000").Scan(&stored); err != nil {
		t.Fatal(err)
	}
	if stored != 0 {
		t.Fatalf("%d audit rows hold the long address", stored)
	}
}
