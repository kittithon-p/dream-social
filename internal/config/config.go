// Package config loads and validates process configuration from environment variables.
package config

import (
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"net/netip"
	"net/url"
	"slices"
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
	// PlatformAppsWorkspace lets workspaces connect through platform apps of their own.
	PlatformAppsWorkspace bool
	EnableTCAS            bool // optional module: Thai university admission deadlines
	// AIAllowedPrivateHosts lists model servers on a private network that AI may call; others there stay blocked.
	AIAllowedPrivateHosts []string
	// CSPMediaOrigins is CSP_MEDIA_ORIGINS, which the web app reads; the API only reports when production leaves it open.
	CSPMediaOrigins string
	TrustedProxies  []netip.Prefix
	MetricsToken    string
	// APIKeyRateLimit is how many requests one API key may make each minute (API_KEY_RATE_LIMIT).
	APIKeyRateLimit int

	EncryptionKeys      map[string][]byte
	EncryptionActiveKey string

	AuditRetention time.Duration
	// PauseAlertAfter is how long a queue may stay paused before its controllers are told; 0 never tells.
	PauseAlertAfter   time.Duration
	WorkerConcurrency int
	// WorkerQueues are the Asynq queues this worker consumes, with their weights (WORKER_QUEUES).
	WorkerQueues map[string]int
	// Plans is off on a normal installation.
	Plans PlansConfig
	// Billing is off unless BILLING_PROVIDER is set.
	Billing BillingConfig

	Mail       MailConfig
	Google     GoogleConfig
	Media      MediaConfig
	Publishing PublishingConfig
	Analytics  AnalyticsConfig
	// Providers holds raw per-platform app settings (e.g. "META_APP_ID"), read lazily by the provider registry.
	Providers map[string]string
}

// MediaConfig configures media storage. Driver "local" stores files on disk (development); "s3" uses any
// S3-compatible service (AWS S3, Cloudflare R2, MinIO).
type MediaConfig struct {
	Driver         string
	LocalDir       string
	Bucket         string
	Region         string
	Endpoint       string
	AccessKeyID    string
	SecretKey      string
	ForcePathStyle bool
	URLTTL         time.Duration
	MaxImageBytes  int64
	MaxVideoBytes  int64
	// DeletedRetention is how long the files of deleted media are kept before they are removed for good.
	DeletedRetention time.Duration
	Transcoding      bool // queue videos for the transcoder (needs a worker that consumes the "media" queue)
}

// PlansConfig switches plans and quotas on for installations run for others (off by default).
type PlansConfig struct {
	Enabled bool
	Default string // plan of workspaces the operator said nothing about; "" leaves them unlimited
}

// BillingConfig connects plans to a payment provider. The secrets come from the environment only.
type BillingConfig struct {
	Provider      string // "" (off) or "stripe"
	FallbackPlan  string // plan of a subscription that ended
	GraceDays     int    // days a failed payment keeps the plan
	SecretKey     string
	WebhookSecret string
}

// AnalyticsConfig controls metric collection. Collectors call real platforms, so every switch is off by default.
type AnalyticsConfig struct {
	Collect         bool // free reads
	PaidReads       bool // platforms that charge per read (X)
	Pinterest       bool // Pinterest restricts storing API data; the operator decides that their use is covered
	YouTubeApproved bool // YouTube allows derived metrics only to developers it has approved
	RetentionDays   int
	FontDir         string // fonts for PDF export in scripts the built-in font lacks
}

// PublishingConfig guards real publishing. Real (non-mock) providers are only called when AllowRealPublishing is
// true AND the account's publish_mode is "live".
type PublishingConfig struct {
	AllowRealPublishing bool
	AllowMockProvider   bool
	Timeout             time.Duration
	VideoTimeout        time.Duration
	MaxAttempts         int
	LogRetention        time.Duration
	OverdueAfter        time.Duration // how late a post may still go out by itself
	PriceOverrides      string        // API call prices, see internal/social/pricing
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
		Env:                   r.str("APP_ENV", EnvDevelopment),
		HTTPAddr:              r.str("HTTP_ADDR", ":8080"),
		WorkerAddr:            r.str("WORKER_HTTP_ADDR", ":8081"),
		SchedulerAddr:         r.str("SCHEDULER_HTTP_ADDR", ":8082"),
		DatabaseURL:           r.str("DATABASE_URL", ""),
		RedisURL:              r.str("REDIS_URL", "redis://localhost:6379/0"),
		LogFormat:             r.str("LOG_FORMAT", "json"),
		CookieSecure:          r.boolean("COOKIE_SECURE", true),
		SessionTTL:            r.duration("SESSION_TTL", 30*24*time.Hour),
		SessionIdleTTL:        r.duration("SESSION_IDLE_TTL", 7*24*time.Hour),
		AllowSignup:           r.boolean("ALLOW_SIGNUP", false),
		PlatformAppsWorkspace: r.boolean("PLATFORM_APPS_WORKSPACE", true),
		EnableTCAS:            r.boolean("ENABLE_TCAS", false),
		MetricsToken:          r.str("METRICS_TOKEN", ""),
		APIKeyRateLimit:       r.integer("API_KEY_RATE_LIMIT", 600),
		AuditRetention:        r.duration("AUDIT_RETENTION", 365*24*time.Hour),
		PauseAlertAfter:       r.duration("QUEUE_PAUSE_ALERT_AFTER", 24*time.Hour),
		WorkerConcurrency:     r.integer("WORKER_CONCURRENCY", 10),
		Mail: MailConfig{
			Driver:   r.str("MAIL_DRIVER", "smtp"),
			From:     r.str("MAIL_FROM", "no-reply@example.com"),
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
	c.Media = MediaConfig{
		Driver:           r.str("MEDIA_DRIVER", "local"),
		LocalDir:         r.str("MEDIA_LOCAL_DIR", "./var/media"),
		Bucket:           r.str("S3_BUCKET", "dream-social-media"),
		Region:           r.str("S3_REGION", "ap-southeast-1"),
		Endpoint:         r.str("S3_ENDPOINT", ""),
		AccessKeyID:      r.str("S3_ACCESS_KEY_ID", ""),
		SecretKey:        r.str("S3_SECRET_ACCESS_KEY", ""),
		ForcePathStyle:   r.boolean("S3_FORCE_PATH_STYLE", false),
		URLTTL:           r.duration("MEDIA_URL_TTL", 6*time.Hour),
		DeletedRetention: r.duration("MEDIA_DELETED_RETENTION", 168*time.Hour),
		MaxImageBytes:    int64(r.integer("MEDIA_MAX_IMAGE_MB", 20)) << 20,
		MaxVideoBytes:    int64(r.integer("MEDIA_MAX_VIDEO_MB", 1024)) << 20,
		Transcoding:      r.boolean("VIDEO_TRANSCODING", false),
	}
	c.WorkerQueues = r.queues("WORKER_QUEUES")
	c.Plans = PlansConfig{
		Enabled: r.boolean("PLANS_ENABLED", false), Default: r.str("PLAN_DEFAULT", ""),
	}
	c.Billing = BillingConfig{
		Provider: r.str("BILLING_PROVIDER", ""), FallbackPlan: r.str("BILLING_FALLBACK_PLAN", ""), GraceDays: r.integer("BILLING_GRACE_DAYS", 14),
		SecretKey: r.str("STRIPE_SECRET_KEY", ""), WebhookSecret: r.str("STRIPE_WEBHOOK_SECRET", ""),
	}
	c.Publishing = PublishingConfig{
		AllowRealPublishing: r.boolean("ALLOW_REAL_PUBLISHING", false),
		AllowMockProvider:   r.boolean("ALLOW_MOCK_PROVIDER", c.Env != EnvProduction),
		Timeout:             r.duration("PUBLISH_TIMEOUT", 2*time.Minute),
		VideoTimeout:        r.duration("PUBLISH_VIDEO_TIMEOUT", 10*time.Minute),
		MaxAttempts:         r.integer("PUBLISH_MAX_ATTEMPTS", 6),
		OverdueAfter:        r.duration("PUBLISH_OVERDUE_AFTER", 24*time.Hour),
		LogRetention:        r.duration("PUBLISHING_LOG_RETENTION", 90*24*time.Hour),
		PriceOverrides:      r.str("API_PRICE_OVERRIDES", ""),
	}
	c.Analytics = AnalyticsConfig{Collect: r.boolean("ANALYTICS_COLLECT_ENABLED", false), PaidReads: r.boolean("ANALYTICS_COLLECT_X", false),
		Pinterest: r.boolean("ANALYTICS_COLLECT_PINTEREST", false), YouTubeApproved: r.boolean("ANALYTICS_YOUTUBE_APPROVED", false),
		RetentionDays: r.integer("ANALYTICS_RETENTION_DAYS", 730), FontDir: r.str("ANALYTICS_FONT_DIR", "")}
	if c.Analytics.RetentionDays < 30 {
		r.errs = append(r.errs, fmt.Errorf("ANALYTICS_RETENTION_DAYS: must be at least 30, got %d", c.Analytics.RetentionDays))
	}
	c.Providers = map[string]string{}
	for _, k := range providerEnvKeys {
		if v := r.str(k, ""); v != "" {
			c.Providers[k] = v
		}
	}
	c.LogLevel = r.level("LOG_LEVEL", slog.LevelInfo)
	c.AppURL = r.url("APP_URL", "http://localhost:3000")
	c.TrustedProxies = r.prefixes("TRUSTED_PROXIES")
	c.AIAllowedPrivateHosts = r.list("AI_ALLOWED_PRIVATE_HOSTS")
	c.CSPMediaOrigins = r.str("CSP_MEDIA_ORIGINS", "")
	c.EncryptionKeys, c.EncryptionActiveKey = r.keyring("ENCRYPTION_KEYS", "ENCRYPTION_ACTIVE_KEY")
	if c.APIKeyRateLimit < 1 {
		r.errs = append(r.errs, errors.New("API_KEY_RATE_LIMIT must be at least 1: a key is always limited"))
	}
	if c.IsProduction() {
		r.errs = append(r.errs, placeholders(getenv)...)
	}
	if err := errors.Join(r.errs...); err != nil {
		return nil, err
	}
	return c, c.validate()
}

func (c *Config) validate() error {
	var errs []error
	switch b := c.Billing; {
	case b.Provider == "":
	case b.Provider != "stripe":
		errs = append(errs, fmt.Errorf("BILLING_PROVIDER must be empty or stripe, got %q", b.Provider))
	default:
		// Without a default and a fallback plan, not paying would mean unlimited.
		if !c.Plans.Enabled || c.Plans.Default == "" || b.FallbackPlan == "" {
			errs = append(errs, errors.New("BILLING_PROVIDER needs PLANS_ENABLED=true, PLAN_DEFAULT and BILLING_FALLBACK_PLAN"))
		}
		if b.SecretKey == "" || b.WebhookSecret == "" {
			errs = append(errs, errors.New("BILLING_PROVIDER=stripe needs STRIPE_SECRET_KEY and STRIPE_WEBHOOK_SECRET"))
		}
		if b.GraceDays < 0 || b.GraceDays > 90 {
			errs = append(errs, errors.New("BILLING_GRACE_DAYS must be 0-90"))
		}
	}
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
	switch c.Media.Driver {
	case "local", "s3":
	default:
		errs = append(errs, errors.New("MEDIA_DRIVER must be local or s3"))
	}
	if c.Media.Driver == "s3" && c.Media.Bucket == "" {
		errs = append(errs, errors.New("S3_BUCKET is required when MEDIA_DRIVER=s3"))
	}
	if c.Media.URLTTL < time.Minute || c.Media.URLTTL > 7*24*time.Hour {
		errs = append(errs, errors.New("MEDIA_URL_TTL must be between 1m and 168h (S3 presign limit)"))
	}
	if c.Media.DeletedRetention < time.Hour {
		errs = append(errs, errors.New("MEDIA_DELETED_RETENTION must be at least 1h"))
	}
	if c.Publishing.MaxAttempts < 1 || c.Publishing.MaxAttempts > 20 {
		errs = append(errs, errors.New("PUBLISH_MAX_ATTEMPTS must be 1-20"))
	}
	if c.Publishing.OverdueAfter < time.Hour {
		errs = append(errs, errors.New("PUBLISH_OVERDUE_AFTER must be at least 1h"))
	}
	if c.IsProduction() {
		if c.Publishing.AllowMockProvider {
			errs = append(errs, errors.New("ALLOW_MOCK_PROVIDER must be false in production"))
		}
		if c.Media.Driver == "local" {
			errs = append(errs, errors.New("MEDIA_DRIVER=local is for development only; use s3 in production"))
		}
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

// secretKeys hold passwords and keys, alone or inside a URL.
var secretKeys = []string{
	"POSTGRES_PASSWORD", "DATABASE_URL", "REDIS_PASSWORD", "REDIS_URL", "ENCRYPTION_KEYS", "METRICS_TOKEN", "SMTP_PASSWORD",
	"S3_ACCESS_KEY_ID", "S3_SECRET_ACCESS_KEY", "STRIPE_SECRET_KEY", "STRIPE_WEBHOOK_SECRET", "GOOGLE_CLIENT_SECRET", "BOOTSTRAP_PASSWORD",
}

// placeholderMarks are parts of the example values in .env.example and in common how-tos.
var placeholderMarks = []string{"change-me", "changeme", "change_me", "replace_with", "replace-with", "replaceme", "devsecret", "your-password", "your_password"}

// placeholders refuses example values: a public installation using one is open to anyone who has read this repository.
func placeholders(getenv func(string) string) []error {
	var errs []error
	for _, key := range append(slices.Clone(secretKeys), providerEnvKeys...) {
		v := strings.ToLower(getenv(key))
		if slices.ContainsFunc(placeholderMarks, func(m string) bool { return strings.Contains(v, m) }) {
			errs = append(errs, fmt.Errorf("%s still holds a placeholder value; set a real one", key)) // never print the value
		}
	}
	return errs
}

// providerEnvKeys are the per-platform app settings the provider registry understands (see
// internal/social/providers/README.md). Values are secrets: never log Config.Providers.
var providerEnvKeys = []string{
	"META_APP_ID", "META_APP_SECRET", "META_GRAPH_VERSION",
	"THREADS_APP_ID", "THREADS_APP_SECRET",
	"X_CLIENT_ID", "X_CLIENT_SECRET",
	"TIKTOK_CLIENT_KEY", "TIKTOK_CLIENT_SECRET",
	"YOUTUBE_CLIENT_ID", "YOUTUBE_CLIENT_SECRET",
	"LINKEDIN_CLIENT_ID", "LINKEDIN_CLIENT_SECRET", "LINKEDIN_VERSION",
	"PINTEREST_APP_ID", "PINTEREST_APP_SECRET",
	"GBP_CLIENT_ID", "GBP_CLIENT_SECRET",
	"MASTODON_DEFAULT_INSTANCE",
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

// queueWeights are the Asynq queues and how often each is served. "media" holds video conversions and "webhooks" deliveries to servers
// chosen by users.
var queueWeights = map[string]int{"critical": 6, "default": 3, "low": 1, "webhooks": 1, "media": 1}

// queues reads a comma separated list of queue names; empty means every queue.
func (r *reader) queues(key string) map[string]int {
	names := r.list(key)
	if len(names) == 0 {
		return maps.Clone(queueWeights)
	}
	out := map[string]int{}
	for _, n := range names {
		weight, ok := queueWeights[n]
		if !ok {
			r.errs = append(r.errs, fmt.Errorf("%s: unknown queue %q (known: %s)", key, n, strings.Join(slices.Sorted(maps.Keys(queueWeights)), ", ")))
			continue
		}
		out[n] = weight
	}
	return out
}
