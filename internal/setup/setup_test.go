package setup_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/kittithon-p/dream-social/internal/config"
	"github.com/kittithon-p/dream-social/internal/identity"
	"github.com/kittithon-p/dream-social/internal/setup"
	"github.com/kittithon-p/dream-social/internal/social"
	"github.com/kittithon-p/dream-social/internal/testutil/testdb"
)

func states(s setup.Status) map[string]string {
	out := map[string]string{}
	for _, i := range s.Items {
		out[i.Key] = i.State + ":" + i.Code
	}
	return out
}

func TestStatusSaysWhatIsMissingWithoutSecrets(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	registry, err := social.NewRegistry(false)
	if err != nil {
		t.Fatal(err)
	}
	app, _ := url.Parse("http://localhost:3000")
	cfg := &config.Config{AppURL: app, Env: config.EnvProduction}
	cfg.Mail = config.MailConfig{Driver: "smtp", Host: "smtp.example.test", Username: "SECRETUSER", Password: "SECRETPASS", TLSMode: "starttls"}
	cfg.Media = config.MediaConfig{Driver: "local", SecretKey: "SECRETKEY", AccessKeyID: "SECRETID"}
	a := &setup.API{Cfg: cfg, Pool: pool, Registry: registry, Workers: func(context.Context) (int, error) { return 0, nil }}

	got, err := a.Status(ctx)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"public_address": "warning:local_address", "mail": "ok:", "storage": "warning:local_disk", "backup": "missing:never", "worker": "missing:not_running", "publishing": "off:test_only"}
	for key, state := range want {
		if states(got)[key] != state {
			t.Errorf("%s = %q, want %q", key, states(got)[key], state)
		}
	}
	if len(got.Platforms) != 9 || got.Platforms[0].Configured {
		t.Fatalf("platforms = %+v", got.Platforms)
	}
	raw, _ := json.Marshal(got)
	if strings.Contains(string(raw), "SECRET") || strings.Contains(string(raw), "smtp.example.test") {
		t.Fatalf("configuration leaks into the answer: %s", raw)
	}

	if _, err := pool.Exec(ctx, "INSERT INTO backup_runs (finished_at, offsite) VALUES (now() - interval '3 days', true)"); err != nil {
		t.Fatal(err)
	}
	if got, _ = a.Status(ctx); states(got)["backup"] != "warning:stale" {
		t.Errorf("old backup = %q", states(got)["backup"])
	}
	if _, err := pool.Exec(ctx, "INSERT INTO backup_runs (offsite) VALUES (false)"); err != nil {
		t.Fatal(err)
	}
	if got, _ = a.Status(ctx); states(got)["backup"] != "warning:same_machine" {
		t.Errorf("local backup = %q", states(got)["backup"])
	}
	a.Now = func() time.Time { return time.Now().Add(72 * time.Hour) }
	if got, _ = a.Status(ctx); states(got)["backup"] != "warning:stale" {
		t.Errorf("aged backup = %q", states(got)["backup"])
	}
}

// Production with S3 storage should name where media may come from; the item appears only when it does not.
func TestProductionIsToldToNameItsMediaOrigins(t *testing.T) {
	pool := testdb.New(t)
	app, _ := url.Parse("https://social.example.test")
	cfg := &config.Config{AppURL: app, Env: config.EnvProduction}
	cfg.Media = config.MediaConfig{Driver: "s3", Bucket: "media"}
	a := &setup.API{Cfg: cfg, Pool: pool}
	for origins, want := range map[string]string{"": "warning:media_origins_open", "*": "warning:media_origins_open",
		"https://media.example.test": "", "http://s3.localhost:9000, https://cdn.example.test": ""} {
		cfg.CSPMediaOrigins = origins
		got, err := a.Status(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		if states(got)["media_policy"] != want {
			t.Errorf("CSP_MEDIA_ORIGINS=%q: %q, want %q", origins, states(got)["media_policy"], want)
		}
	}
	cfg.Env, cfg.CSPMediaOrigins = config.EnvDevelopment, ""
	if got, err := a.Status(context.Background()); err != nil || states(got)["media_policy"] != "" {
		t.Errorf("development: %v %q", err, states(got)["media_policy"])
	}
}

func TestOnlyASignedInSuperAdminSeesIt(t *testing.T) {
	app, _ := url.Parse("https://social.example.test")
	a := &setup.API{Cfg: &config.Config{AppURL: app}, Pool: testdb.New(t)}
	r := chi.NewRouter()
	a.OperatorRoutes(r)
	for _, c := range []struct {
		name string
		who  *identity.Principal
		want int
	}{
		{"nobody", nil, http.StatusNotFound},
		{"an owner", &identity.Principal{Kind: identity.KindUser}, http.StatusNotFound},
		{"a super admin's API key", &identity.Principal{Kind: identity.KindAPIKey, IsSuperAdmin: true}, http.StatusNotFound},
		{"a super admin", &identity.Principal{Kind: identity.KindUser, IsSuperAdmin: true}, http.StatusOK},
	} {
		req := httptest.NewRequest(http.MethodGet, "/operator/setup", nil)
		if c.who != nil {
			req = req.WithContext(identity.WithPrincipal(req.Context(), c.who))
		}
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != c.want {
			t.Errorf("%s: %d, want %d", c.name, w.Code, c.want)
		}
	}
}
