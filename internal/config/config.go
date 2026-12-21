// Package config loads and validates process configuration from environment variables.
package config

import (
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// Environment names accepted in APP_ENV.
const (
	EnvDevelopment = "development"
	EnvTest        = "test"
	EnvProduction  = "production"
)

// Config is the full runtime configuration shared by api, worker and scheduler.
type Config struct {
	Env            string
	HTTPAddr       string
	WorkerAddr     string
	SchedulerAddr  string
	AppURL         *url.URL
	DatabaseURL    string
	RedisURL       string
	LogLevel       slog.Level
	LogFormat      string
	CookieSecure   bool
	SessionTTL     time.Duration
	SessionIdleTTL time.Duration
	AllowSignup    bool
	TrustedProxies []netip.Prefix
	MetricsToken   string

	EncryptionKeys      map[string][]byte
	EncryptionActiveKey string

	AuditRetention    time.Duration
	WorkerConcurrency int

	Mail   MailConfig
	Google GoogleConfig
}

// MailConfig configures outgoing e-mail. Driver "smtp" sends real mail, "memory" keeps messages in process (tests only).
type MailConfig struct {
	Driver   string
	From     string
	Host     string
	Port     int
	Username string
	Password string
	TLSMode  string // none | starttls | tls
}

// GoogleConfig configures Google OAuth sign-in. Enabled only when both ClientID and ClientSecret are set.
type GoogleConfig struct {
	ClientID       string
	ClientSecret   string
	AllowedDomains []string
}

// Enabled reports whether Google sign-in is configured.
func (g GoogleConfig) Enabled() bool { return g.ClientID != "" && g.ClientSecret != "" }

// IsProduction reports whether APP_ENV=production.
func (c *Config) IsProduction() bool { return c.Env == EnvProduction }

// Origin returns the scheme://host of AppURL, used for Origin checks and links.
func (c *Config) Origin() string { return c.AppURL.Scheme + "://" + c.AppURL.Host }

// Load reads the configuration from getenv (os.Getenv in production) and validates it.
func Load(getenv func(string) string) (*Config, error) {
	r := reader{getenv: getenv}
	c := &Config{
		Env:               r.str("APP_ENV", EnvDevelopment),
		HTTPAddr:          r.str("HTTP_ADDR", ":8080"),
		WorkerAddr:        r.str("WORKER_HTTP_ADDR", ":8081"),
		SchedulerAddr:     r.str("SCHEDULER_HTTP_ADDR", ":8082"),
		DatabaseURL:       r.str("DATABASE_URL", ""),
		RedisURL:          r.str("REDIS_URL", "redis://localhost:6379/0"),
		LogFormat:         r.str("LOG_FORMAT", "json"),
		CookieSecure:      r.boolean("COOKIE_SECURE", true),
		SessionTTL:        r.duration("SESSION_TTL", 30*24*time.Hour),
		SessionIdleTTL:    r.duration("SESSION_IDLE_TTL", 7*24*time.Hour),
		AllowSignup:       r.boolean("ALLOW_SIGNUP", false),
		MetricsToken:      r.str("METRICS_TOKEN", ""),
		AuditRetention:    r.duration("AUDIT_RETENTION", 365*24*time.Hour),
		WorkerConcurrency: r.integer("WORKER_CONCURRENCY", 10),
		Mail: MailConfig{
			Driver:   r.str("MAIL_DRIVER", "smtp"),
			From:     r.str("MAIL_FROM", "Dream Social <no-reply@sunnybooks.com>"),
			Host:     r.str("SMTP_HOST", "localhost"),
			Port:     r.integer("SMTP_PORT", 1025),
			Username: r.str("SMTP_USERNAME", ""),
			Password: r.str("SMTP_PASSWORD", ""),
			TLSMode:  r.str("SMTP_TLS", "none"),
		},
		Google: GoogleConfig{
			ClientID:       r.str("GOOGLE_CLIENT_ID", ""),
			ClientSecret:   r.str("GOOGLE_CLIENT_SECRET", ""),
			AllowedDomains: r.list("GOOGLE_ALLOWED_DOMAINS"),
		},
	}
	c.LogLevel = r.level("LOG_LEVEL", slog.LevelInfo)
	c.AppURL = r.url("APP_URL", "http://localhost:3000")
	c.TrustedProxies = r.prefixes("TRUSTED_PROXIES")
	c.EncryptionKeys, c.EncryptionActiveKey = r.keyring("ENCRYPTION_KEYS", "ENCRYPTION_ACTIVE_KEY")
	if err := errors.Join(r.errs...); err != nil {
		return nil, err
	}
	return c, c.validate()
}

func (c *Config) validate() error {
	var errs []error
	switch c.Env {
	case EnvDevelopment, EnvTest, EnvProduction:
	default:
		errs = append(errs, fmt.Errorf("APP_ENV must be development, test or production, got %q", c.Env))
	}
	if c.DatabaseURL == "" {
		errs = append(errs, errors.New("DATABASE_URL is required"))
	}
	if len(c.EncryptionKeys) == 0 {
		errs = append(errs, errors.New("ENCRYPTION_KEYS is required (format: v1:<base64 32 bytes>[,v2:...])"))
	}
	if c.LogFormat != "json" && c.LogFormat != "text" {
		errs = append(errs, errors.New("LOG_FORMAT must be json or text"))
	}
	switch c.Mail.Driver {
	case "smtp", "memory":
	default:
		errs = append(errs, errors.New("MAIL_DRIVER must be smtp or memory"))
	}
	switch c.Mail.TLSMode {
	case "none", "starttls", "tls":
	default:
		errs = append(errs, errors.New("SMTP_TLS must be none, starttls or tls"))
	}
	if c.SessionIdleTTL <= 0 || c.SessionTTL < c.SessionIdleTTL {
		errs = append(errs, errors.New("SESSION_TTL must be >= SESSION_IDLE_TTL > 0"))
	}
	if c.WorkerConcurrency < 1 {
		errs = append(errs, errors.New("WORKER_CONCURRENCY must be >= 1"))
	}
	if c.IsProduction() {
		if !c.CookieSecure {
			errs = append(errs, errors.New("COOKIE_SECURE must be true in production"))
		}
		if c.AppURL.Scheme != "https" {
			errs = append(errs, errors.New("APP_URL must use https in production"))
		}
		if c.Mail.Driver == "memory" {
			errs = append(errs, errors.New("MAIL_DRIVER=memory is not allowed in production"))
		}
	}
	return errors.Join(errs...)
}

type reader struct {
	getenv func(string) string
	errs   []error
}

func (r *reader) str(key, def string) string {
	if v := strings.TrimSpace(r.getenv(key)); v != "" {
		return v
	}
	return def
}

func (r *reader) boolean(key string, def bool) bool {
	v := r.str(key, "")
	if v == "" {
		return def
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		r.errs = append(r.errs, fmt.Errorf("%s: invalid boolean %q", key, v))
	}
	return b
}

func (r *reader) integer(key string, def int) int {
	v := r.str(key, "")
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		r.errs = append(r.errs, fmt.Errorf("%s: invalid integer %q", key, v))
	}
	return n
}

func (r *reader) duration(key string, def time.Duration) time.Duration {
	v := r.str(key, "")
	if v == "" {
		return def
	}
	d, err := time.ParseDuration(v)
	if err != nil {
		r.errs = append(r.errs, fmt.Errorf("%s: invalid duration %q", key, v))
	}
	return d
}

func (r *reader) list(key string) []string {
	var out []string
	for _, p := range strings.Split(r.str(key, ""), ",") {
		if p = strings.ToLower(strings.TrimSpace(p)); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func (r *reader) level(key string, def slog.Level) slog.Level {
	v := r.str(key, "")
	if v == "" {
		return def
	}
	var l slog.Level
	if err := l.UnmarshalText([]byte(v)); err != nil {
		r.errs = append(r.errs, fmt.Errorf("%s: invalid level %q", key, v))
	}
	return l
}

func (r *reader) url(key, def string) *url.URL {
	v := strings.TrimRight(r.str(key, def), "/")
	u, err := url.Parse(v)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		r.errs = append(r.errs, fmt.Errorf("%s: must be an absolute http(s) URL, got %q", key, v))
		return &url.URL{Scheme: "http", Host: "invalid"}
	}
	return u
}

func (r *reader) prefixes(key string) []netip.Prefix {
	var out []netip.Prefix
	for _, p := range r.list(key) {
		if !strings.Contains(p, "/") {
			if a, err := netip.ParseAddr(p); err == nil {
				out = append(out, netip.PrefixFrom(a, a.BitLen()))
				continue
			}
		}
		pfx, err := netip.ParsePrefix(p)
		if err != nil {
			r.errs = append(r.errs, fmt.Errorf("%s: invalid CIDR %q", key, p))
			continue
		}
		out = append(out, pfx.Masked())
	}
	return out
}

// keyring parses "v1:<base64>,v2:<base64>". Every key must decode to exactly 32 bytes (AES-256).
func (r *reader) keyring(keysVar, activeVar string) (map[string][]byte, string) {
	keys := map[string][]byte{}
	var last string
	for _, part := range strings.Split(r.str(keysVar, ""), ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		id, b64, ok := strings.Cut(part, ":")
		if !ok || id == "" || strings.ContainsAny(id, " :") {
			r.errs = append(r.errs, fmt.Errorf("%s: entry must be <id>:<base64>", keysVar))
			continue
		}
		key, err := base64.StdEncoding.DecodeString(b64)
		if err != nil || len(key) != 32 {
			r.errs = append(r.errs, fmt.Errorf("%s: key %q must be base64 of exactly 32 bytes", keysVar, id))
			continue
		}
		keys[id] = key
		last = id
	}
	active := r.str(activeVar, last)
	if len(keys) > 0 {
		if _, ok := keys[active]; !ok {
			r.errs = append(r.errs, fmt.Errorf("%s: %q is not present in %s", activeVar, active, keysVar))
		}
	}
	return keys, active
}
