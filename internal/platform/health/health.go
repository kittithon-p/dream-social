// Package health serves liveness and readiness endpoints for every process.
package health

import (
	"context"
	"net/http"
	"time"

	"github.com/kittithon-p/dream-social/internal/platform/httpx"
)

// Check is one named readiness probe.
type Check struct {
	Name string
	Fn   func(ctx context.Context) error
}

// Live always answers 200 while the process runs.
func Live(w http.ResponseWriter, _ *http.Request) {
	httpx.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// Ready runs every check with a short timeout and answers 503 when any fails (details carry no secrets).
func Ready(version string, checks ...Check) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
		defer cancel()
		results := map[string]string{}
		status := http.StatusOK
		for _, c := range checks {
			if err := c.Fn(ctx); err != nil {
				results[c.Name] = "down"
				status = http.StatusServiceUnavailable
			} else {
				results[c.Name] = "up"
			}
		}
		httpx.WriteJSON(w, status, map[string]any{"status": map[bool]string{true: "ok", false: "degraded"}[status == http.StatusOK], "checks": results, "version": version})
	}
}
