package ai

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/kittithon-p/dream-social/internal/identity"
	"github.com/kittithon-p/dream-social/internal/notify"
	"github.com/kittithon-p/dream-social/internal/plans"
	"github.com/kittithon-p/dream-social/internal/platform/db"
	"github.com/kittithon-p/dream-social/internal/platform/httpx"
	"github.com/kittithon-p/dream-social/internal/platform/safehttp"
	"github.com/kittithon-p/dream-social/internal/platform/security"
	"github.com/kittithon-p/dream-social/internal/rbac"
	"github.com/kittithon-p/dream-social/internal/store"
	"github.com/kittithon-p/dream-social/internal/workspace"
)

const (
	// callTimeout is the limit of one provider call; the generate handler extends its own write deadline to match.
	callTimeout      = 90 * time.Second
	defaultMaxTokens = 1500
	maxMaxTokens     = 8000
	maxSourceRunes   = 24_000
)

// ModelConfig is one model of a provider with the price the owner entered. Missing prices stay unknown.
type ModelConfig struct {
	Name             string   `json:"name"`
	InputUSDPerMTok  *float64 `json:"input_usd_per_mtok,omitempty"`
	OutputUSDPerMTok *float64 `json:"output_usd_per_mtok,omitempty"`
	USDTHB           *float64 `json:"usd_thb,omitempty"` // exchange rate used for the THB budget
}

// cost returns micro-USD (what the budget counts) and, when a display rate is given, micro-THB. nil = unknown.
func (m ModelConfig) cost(in, out int) (usd, thb *int64) {
	if m.InputUSDPerMTok == nil || m.OutputUSDPerMTok == nil || in < 0 || out < 0 {
		return nil, nil
	}
	v := float64(in)**m.InputUSDPerMTok + float64(out)**m.OutputUSDPerMTok // tokens × USD per million = micro-USD
	u := int64(math.Ceil(v))
	if m.USDTHB != nil {
		t := int64(math.Ceil(v * *m.USDTHB))
		thb = &t
	}
	return &u, thb
}

// MonthlyBudgetUSD reads the budget from a brand's ai_settings; absent means 0, which allows no paid calls.
func MonthlyBudgetUSD(aiSettings []byte) float64 {
	var s struct {
		V float64 `json:"monthly_budget_usd"`
	}
	_ = json.Unmarshal(aiSettings, &s)
	return s.V
}

// Service generates text within a brand's budget.
type Service struct {
	Pool     *pgxpool.Pool
	Keys     *security.Keyring
	Notifier *notify.Notifier // optional
	Now      func() time.Time
	// CallTimeout limits one provider call; 0 means 90 seconds.
	CallTimeout time.Duration
	// Plans holds the limits of a hosted installation; nil (the normal case) allows everything.
	Plans *plans.Guard

	public, local *http.Client
	// baseURLs overrides the official API addresses (tests).
	baseURLs map[string]string
	allowed  Allowlist // private model servers the deployment trusts
}

// New builds the service. public and local may be nil. local serves "openai_compatible" and "local" providers: to reach
// a server on a private network the deployment passes a client that allows its address.
func New(pool *pgxpool.Pool, keys *security.Keyring, notifier *notify.Notifier, public, local *safehttp.Client) *Service {
	client := func(c *safehttp.Client) *http.Client {
		if c == nil {
			c = safehttp.New(safehttp.Options{Timeout: callTimeout})
		}
		hc := *c.HTTPClient()
		// Redirects would carry the API key to another server.
		hc.Timeout = callTimeout
		hc.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
		return &hc
	}
	if local == nil {
		local = public
	}
	return &Service{Pool: pool, Keys: keys, Notifier: notifier, Now: time.Now, public: client(public), local: client(local), baseURLs: map[string]string{}}
}

// SetBaseURL points an official provider at another address (tests and API gateways set by the deployment).
func (s *Service) SetBaseURL(provider, url string) { s.baseURLs[provider] = url }

func (s *Service) callLimit() time.Duration {
	if s.CallTimeout > 0 {
		return s.CallTimeout
	}
	return callTimeout
}

func (s *Service) q() *store.Queries { return store.New(s.Pool) }

func keyAAD(id uuid.UUID) string { return "ai_provider:" + id.String() + ":api_key" }

func (s *Service) provider(p store.AiProvider) (Provider, error) {
	h := httpProvider{kind: p.Provider, client: s.public, base: officialBaseURL[p.Provider]}
	if h.base == "" {
		h.client = s.local
		if p.BaseUrl != nil {
			h.base = *p.BaseUrl
		}
	}
	if o := s.baseURLs[p.Provider]; o != "" {
		h.base = o
	}
	if h.base == "" {
		return nil, errNotConfigured
	}
	if p.ApiKeyEnc != nil {
		key, err := s.Keys.Decrypt(*p.ApiKeyEnc, keyAAD(p.ID))
		if err != nil {
			return nil, err
		}
		h.key = string(key)
	}
	return h, nil
}

var (
	errNotConfigured = httpx.Coded(http.StatusConflict, "ai_not_configured", nil)
	errBudget        = httpx.Coded(http.StatusConflict, "ai_budget_exceeded", nil)
	errPrice         = httpx.Coded(http.StatusConflict, "ai_price_unknown", nil)
)

// pick chooses the provider and model: the brand's model when it names one, else the default provider.
func pick(list []store.AiProvider, brandModel string) (store.AiProvider, ModelConfig, error) {
	for _, p := range list { // the default provider is listed first
		if !p.Enabled {
			continue
		}
		var models []ModelConfig
		if err := json.Unmarshal(p.Models, &models); err != nil {
			return p, ModelConfig{}, err
		}
		want := brandModel
		if want == "" {
			if !p.IsDefault {
				continue
			}
			want = p.DefaultModel
		}
		for _, m := range models {
			if m.Name == want {
				return p, m, nil
			}
		}
		if brandModel == "" && want != "" {
			return p, ModelConfig{Name: want}, nil
		}
	}
	return store.AiProvider{}, ModelConfig{}, errNotConfigured
}

// Request is one generation for a brand. Sources are the only facts the text may state.
type Request struct {
	WorkspaceID  uuid.UUID
	BrandID      uuid.UUID
	Task         string
	Text         string // text to work on, if any
	Instructions string
	Platform     string
	Sources      []string
	// TrustInput counts Text and Instructions as facts. Set it only when a signed-in person typed them; otherwise an AI
	// caller could smuggle an invented date past the check.
	TrustInput bool
	ActorType  string // "automation" when no person asked; otherwise taken from the principal
}

// Result is generated text with its cost and what the facts do not support.
type Result struct {
	Text        string    `json:"text"`
	Issues      []Issue   `json:"issues"`
	NeedsReview bool      `json:"needs_review"` // states dates, numbers or links, or has issues
	AIGenerated bool      `json:"ai_generated"`
	Provider    string    `json:"provider"`
	Model       string    `json:"model"`
	Truncated   bool      `json:"truncated"`
	CostUSD     *float64  `json:"cost_usd"` // null = unknown
	CostTHB     *float64  `json:"cost_thb"` // display only; null without an exchange rate
	UsageID     uuid.UUID `json:"usage_id"`
}

func monthOf(t time.Time, tz string) pgtype.Date {
	loc, err := time.LoadLocation(tz)
	if err != nil {
		loc = time.UTC
	}
	l := t.In(loc)
	return pgtype.Date{Time: time.Date(l.Year(), l.Month(), 1, 0, 0, 0, 0, time.UTC), Valid: true}
}

// Generate reserves the worst-case cost against the brand budget, calls the provider and settles the real usage.
func (s *Service) Generate(ctx context.Context, req Request) (Result, error) {
	res := Result{AIGenerated: true, Issues: []Issue{}}
	task, ok := tasks[req.Task]
	if !ok {
		return res, httpx.Validation{"task": "unknown task"}.Err()
	}
	var (
		prov        Provider
		row         store.AiProvider
		model       ModelConfig
		prompt      Prompt
		budget      float64
		settings    workspace.AISettings
		reserved    int64
		reservedTHB *int64
		denied      error
	)
	actorType, actorUser := actor(ctx, req.ActorType)
	err := db.InTx(ctx, s.Pool, func(q *store.Queries) error {
		// The brand row lock serialises budget checks, so two calls cannot both use the last of the budget.
		brand, err := q.AILockBrand(ctx, store.AILockBrandParams{WorkspaceID: req.WorkspaceID, ID: req.BrandID})
		if db.IsNotFound(err) {
			return httpx.NotFound("brand not found")
		}
		if err != nil {
			return err
		}
		if brand.Status != "active" {
			return httpx.Coded(http.StatusConflict, "brand_inactive", nil)
		}
		if err := json.Unmarshal(brand.AiSettings, &settings); err != nil {
			return err
		}
		if err := s.Plans.Feature(ctx, q, req.WorkspaceID, plans.FeatureAI); err != nil {
			return err
		}
		budget = MonthlyBudgetUSD(brand.AiSettings)
		list, err := q.AIListProviders(ctx, req.WorkspaceID)
		if err != nil {
			return err
		}
		if row, model, err = pick(list, settings.Model); err != nil {
			return err
		}
		if prov, err = s.provider(row); err != nil {
			return err
		}
		if hashtagTasks[req.Task] {
			sets, err := q.ListHashtagSets(ctx, store.ListHashtagSetsParams{WorkspaceID: req.WorkspaceID, BrandID: req.BrandID})
			if err != nil {
				return err
			}
			settings.HashtagRules = withSavedSets(settings.HashtagRules, sets)
		}
		prompt = buildPrompt(settings, task, req)
		prompt.Model = model.Name
		month := monthOf(s.Now(), brand.Timezone)
		// Upper bound: a token is at least one byte of input, and output is capped by the request.
		usd, thb := model.cost(len(prompt.System)+len(prompt.User)+200, prompt.MaxOutputTokens)
		usage := store.AIInsertUsageParams{WorkspaceID: req.WorkspaceID, BrandID: &req.BrandID, AiProviderID: &row.ID, Provider: row.Provider, Model: model.Name,
			Task: req.Task, ActorType: actorType, ActorUserID: actorUser, FxUsdThb: model.USDTHB, UsageMonth: month}
		if usd == nil {
			denied, usage.Status = errPrice, "blocked_policy"
		} else {
			spent, err := q.AISpentThisMonth(ctx, store.AISpentThisMonthParams{BrandID: &req.BrandID, UsageMonth: month})
			if err != nil {
				return err
			}
			// The plan limits all brands of the workspace together; the brand budget still applies.
			if err := s.Plans.Check(ctx, q, req.WorkspaceID, plans.AIUSD, float64(*usd)/1e6); err != nil {
				return err
			}
			if spent.SpentUsdMicros+*usd > int64(math.Round(budget*1e6)) {
				denied, usage.Status = errBudget, "blocked_budget"
				if err := s.alertBudget(ctx, q, req, brand.Name, month); err != nil {
					return err
				}
			} else {
				reserved, reservedTHB, usage.Status, usage.CostUsdMicros, usage.CostThbMicros = *usd, thb, "reserved", usd, thb
				if float64(spent.SpentUsdMicros+*usd) >= 0.8*budget*1e6 {
					if err := s.warnBudget(ctx, q, req, brand.Name, month); err != nil {
						return err
					}
				}
			}
		}
		res.UsageID, err = q.AIInsertUsage(ctx, usage)
		return err
	})
	if err != nil {
		return res, err
	}
	if denied != nil {
		return res, denied
	}
	callCtx, cancel := context.WithTimeout(ctx, s.callLimit())
	defer cancel()
	out, callErr := prov.Generate(callCtx, prompt)
	settle := store.AISettleUsageParams{ID: res.UsageID, Model: model.Name, Status: "succeeded"}
	if callErr != nil {
		settle.Status = "failed"
	}
	if callErr == nil || !errors.Is(callErr, errNotBilled) {
		settle.InputTokens, settle.OutputTokens = tokens(out.InputTokens), tokens(out.OutputTokens)
		settle.CostUsdMicros, settle.CostThbMicros = model.cost(out.InputTokens, out.OutputTokens)
		if settle.CostUsdMicros == nil || (callErr != nil && out.InputTokens+out.OutputTokens <= 0) {
			// No usage reported: the worst case that was reserved stays as the cost, so it keeps counting against the budget.
			settle.CostUsdMicros, settle.CostThbMicros = &reserved, reservedTHB
		}
	}
	// The result is recorded even if the request was cancelled meanwhile.
	if err := s.q().AISettleUsage(context.WithoutCancel(ctx), settle); err != nil {
		return res, err
	}
	if callErr != nil {
		return res, &httpx.Error{Status: http.StatusBadGateway, Code: "ai_provider_error", Message: callErr.Error()}
	}
	res.Text, res.Provider, res.Model, res.Truncated = strings.TrimSpace(out.Text), row.Provider, model.Name, out.Truncated
	res.CostUSD, res.CostTHB = money(settle.CostUsdMicros), money(settle.CostThbMicros)
	sources := slices.Clone(req.Sources)
	if req.TrustInput {
		sources = append(sources, req.Text, req.Instructions)
	}
	if task.checkFacts {
		res.Issues = append(res.Issues, CheckFacts(res.Text, sources)...)
	}
	res.Issues = append(res.Issues, CheckForbidden(res.Text, settings.ForbiddenWords)...)
	res.NeedsReview = len(res.Issues) > 0 || HasFacts(res.Text)
	return res, nil
}

func money(micros *int64) *float64 {
	if micros == nil {
		return nil
	}
	v := float64(*micros) / 1e6
	return &v
}

func tokens(n int) int32 {
	return int32(max(0, min(n, math.MaxInt32))) //nolint:gosec // G115: clamped
}

func actor(ctx context.Context, override string) (string, *uuid.UUID) {
	p := identity.PrincipalFrom(ctx)
	switch {
	case override != "":
		return override, nil
	case p == nil:
		return "system", nil
	case p.IsMCP():
		u := p.UserID
		return "mcp_oauth", &u
	case p.IsAPIKey():
		u := p.UserID
		return "api_key", &u
	}
	u := p.UserID
	return "user", &u
}

func (s *Service) alertBudget(ctx context.Context, q *store.Queries, req Request, brandName string, month pgtype.Date) error {
	if s.Notifier == nil {
		return nil
	}
	told, err := q.AIBudgetAlreadyBlocked(ctx, store.AIBudgetAlreadyBlockedParams{BrandID: req.BrandID, UsageMonth: month})
	if err != nil || told {
		return err
	}
	users, err := notify.Members(ctx, q, req.WorkspaceID, req.BrandID, rbac.PermBrandsManage)
	if err != nil {
		return err
	}
	brand := req.BrandID
	_, err = s.Notifier.Send(ctx, q, notify.Message{WorkspaceID: req.WorkspaceID, BrandID: &brand, Type: "ai_budget", Severity: notify.SeverityWarning,
		Code: "ai_budget", Params: map[string]any{"brand": brandName, "task": fmt.Sprint(req.Task)}, LinkPath: "/settings/ai",
		Data: map[string]any{"brand_id": req.BrandID}}, users)
	return err
}

// warnBudget tells the brand managers, once a month, that most of the AI budget is used.
func (s *Service) warnBudget(ctx context.Context, q *store.Queries, req Request, brandName string, month pgtype.Date) error {
	if s.Notifier == nil {
		return nil
	}
	first, err := q.PlanNotice(ctx, store.PlanNoticeParams{WorkspaceID: req.WorkspaceID, LimitKey: "ai80:" + req.BrandID.String(), Month: month})
	if err != nil || first == 0 {
		return err
	}
	users, err := notify.Members(ctx, q, req.WorkspaceID, req.BrandID, rbac.PermBrandsManage)
	if err != nil {
		return err
	}
	brand := req.BrandID
	_, err = s.Notifier.Send(ctx, q, notify.Message{WorkspaceID: req.WorkspaceID, BrandID: &brand, Type: "ai_budget", Severity: notify.SeverityWarning,
		Code: "ai_budget_80", Params: map[string]any{"brand": brandName}, LinkPath: "/settings/ai", Data: map[string]any{"brand_id": req.BrandID}}, users)
	return err
}

// IsBudgetError reports that a generation was refused to protect the budget.
func IsBudgetError(err error) bool { return errors.Is(err, errBudget) || errors.Is(err, errPrice) }
