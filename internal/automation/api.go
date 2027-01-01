package automation

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/kittithon-p/dream-social/internal/approval"
	"github.com/kittithon-p/dream-social/internal/audit"
	"github.com/kittithon-p/dream-social/internal/identity"
	"github.com/kittithon-p/dream-social/internal/outbox"
	"github.com/kittithon-p/dream-social/internal/plans"
	"github.com/kittithon-p/dream-social/internal/platform/db"
	"github.com/kittithon-p/dream-social/internal/platform/httpx"
	"github.com/kittithon-p/dream-social/internal/platform/idempotency"
	"github.com/kittithon-p/dream-social/internal/platform/safehttp"
	"github.com/kittithon-p/dream-social/internal/platform/security"
	"github.com/kittithon-p/dream-social/internal/rbac"
	"github.com/kittithon-p/dream-social/internal/store"
	"github.com/kittithon-p/dream-social/internal/workspace"
)

// Routes mounts the workspace-scoped routes.
func (s *Service) Routes(r chi.Router) {
	read := workspace.Require(rbac.PermAutomationRead)
	manage := workspace.Require(rbac.PermAutomationManage)
	r.With(read).Get("/automations", httpx.Handle(s.handleList))
	r.With(manage).Post("/automations", httpx.Handle(s.handleCreate))
	r.With(read).Get("/automations/{automationID}", httpx.Handle(s.handleGet))
	r.With(manage).Put("/automations/{automationID}", httpx.Handle(s.handleReplace))
	r.With(manage).Delete("/automations/{automationID}", httpx.Handle(s.handleDelete))
	r.With(manage).Post("/automations/{automationID}/pause", httpx.Handle(s.handleStatus("paused")))
	r.With(manage).Post("/automations/{automationID}/resume", httpx.Handle(s.handleStatus("active")))
	r.With(manage).Post("/automations/{automationID}/webhook-secret", httpx.Handle(s.handleRotateSecret))
	r.With(manage).Post("/automations/{automationID}/dry-run", httpx.Handle(s.handleDryRun))
	r.With(read).Get("/automations/{automationID}/runs", httpx.Handle(s.handleRuns))
	r.With(manage).Post("/automations/{automationID}/runs/{runID}/retry", httpx.Handle(s.handleRetry))
	r.With(manage).Get("/automation-webhooks", httpx.Handle(s.handleListWebhooks))
	r.With(manage).Post("/automation-webhooks", httpx.Handle(s.handleCreateWebhook))
	r.With(manage).Delete("/automation-webhooks/{webhookID}", httpx.Handle(s.handleDeleteWebhook))
	s.sender().Routes(r) // event webhooks share the delivery code
}

// Rule is the definition of an automation.
type Rule struct {
	BrandID        uuid.UUID     `json:"brand_id"`
	Name           string        `json:"name"`
	Description    string        `json:"description"`
	TriggerType    string        `json:"trigger_type"`
	TriggerConfig  TriggerConfig `json:"trigger_config"`
	Conditions     []Condition   `json:"conditions"`
	Actions        []Action      `json:"actions"`
	MaxRunsPerHour int           `json:"max_runs_per_hour"`
	Paused         bool          `json:"paused"` // only used on create
}

// DTO is one automation.
type DTO struct {
	ID             uuid.UUID       `json:"id"`
	BrandID        uuid.UUID       `json:"brand_id"`
	Name           string          `json:"name"`
	Description    string          `json:"description"`
	TriggerType    string          `json:"trigger_type"`
	TriggerConfig  json.RawMessage `json:"trigger_config"`
	Conditions     json.RawMessage `json:"conditions"`
	Actions        json.RawMessage `json:"actions"`
	Status         string          `json:"status"`
	MaxRunsPerHour int32           `json:"max_runs_per_hour"`
	Version        int32           `json:"version"`
	LastRunAt      *time.Time      `json:"last_run_at"`
	WebhookPath    string          `json:"webhook_path,omitempty"`
	WebhookSecret  string          `json:"webhook_secret,omitempty"` // only when it is issued
}

func toDTO(a store.Automation) DTO {
	d := DTO{ID: a.ID, BrandID: a.BrandID, Name: a.Name, Description: a.Description, TriggerType: a.TriggerType, TriggerConfig: a.TriggerConfig,
		Conditions: a.Conditions, Actions: a.Actions, Status: a.Status, MaxRunsPerHour: a.MaxRunsPerHour, Version: a.Version, LastRunAt: a.LastRunAt}
	if a.TriggerType == TriggerWebhook && a.WebhookSecretEnc != nil {
		d.WebhookPath = "/webhooks/automations/" + a.ID.String()
	}
	return d
}

// permission each action needs from the person who writes the rule: nobody automates what they may not do.
var actionPermission = map[string]string{
	ActionCreateDraft:     rbac.PermPostsDraft,
	ActionRequestApproval: rbac.PermPostsDraft,
	ActionSchedulePost:    rbac.PermPostsSchedule,
	ActionNotify:          rbac.PermAutomationManage,
	ActionCancelPosts:     rbac.PermPostsSchedule,
	ActionWebhook:         rbac.PermAutomationManage,
	ActionUpdatePost:      rbac.PermPostsDraft,
	ActionReminder:        rbac.PermPostsSchedule,
}

func (s *Service) validate(ctx context.Context, q *store.Queries, rule *Rule) error {
	a := identity.AccessFrom(ctx)
	v := httpx.Validation{}
	rule.Name = strings.TrimSpace(rule.Name)
	n := len([]rune(rule.Name))
	v.Check(n >= 1 && n <= 120, "name", "required, at most 120 characters")
	v.Check(len([]rune(rule.Description)) <= 2000, "description", "at most 2000 characters")
	v.Check(slices.Contains(triggers, rule.TriggerType), "trigger_type", "one of "+strings.Join(triggers, ", "))
	c := rule.TriggerConfig
	if rule.TriggerType == TriggerScheduled {
		_, err := time.Parse("15:04", c.Time)
		v.Check(err == nil, "trigger_config.time", "HH:MM is required")
		for _, d := range c.Weekdays {
			v.Check(d >= 0 && d <= 6, "trigger_config.weekdays", "0 (Sunday) to 6")
		}
	}
	v.Check(c.DaysBefore >= 0 && c.DaysBefore <= 60, "trigger_config.days_before", "0-60")
	if rule.TriggerType == TriggerEngagement {
		v.Check(slices.Contains(thresholdMetrics, c.Metric), "trigger_config.metric", "one of "+strings.Join(thresholdMetrics, ", "))
		v.Check(c.AtLeast > 0, "trigger_config.at_least", "must be more than 0")
		v.Check(c.WindowDays >= 0 && c.WindowDays <= 90, "trigger_config.window_days", "0-90")
	}
	if rule.MaxRunsPerHour == 0 {
		rule.MaxRunsPerHour = 60
	}
	v.Check(rule.MaxRunsPerHour >= 1 && rule.MaxRunsPerHour <= 10000, "max_runs_per_hour", "1-10000")
	if rule.Conditions == nil {
		rule.Conditions = []Condition{}
	}
	v.Check(len(rule.Conditions) <= 20, "conditions", "at most 20")
	for _, cond := range rule.Conditions {
		if err := validateCondition(cond, 0); err != nil {
			v.Add("conditions", err.Error())
		}
	}
	v.Check(len(rule.Actions) >= 1 && len(rule.Actions) <= 10, "actions", "between 1 and 10")
	drafts, reminders, schedules := 0, 0, 0
	for i, act := range rule.Actions {
		field := fmt.Sprintf("actions[%d]", i)
		perm, ok := actionPermission[act.Type]
		if !ok {
			v.Add(field, "unknown or unavailable action")
			continue
		}
		if !a.Has(perm) {
			return httpx.Forbidden("permission_denied", "you need the permission "+perm+" to automate "+act.Type)
		}
		v.Check(len([]rune(act.Template)) <= 2000 && len([]rune(act.Message)) <= 500, field, "text too long")
		switch act.Type {
		case ActionSchedulePost:
			schedules++
		case ActionReminder:
			reminders++
			v.Check(act.DaysBefore >= 0 && act.DaysBefore <= 60 && !act.UseAI, field, "days_before 0-60; reminders use the template")
			for _, id := range act.AccountIDs {
				acct, err := q.GetSocialAccount(ctx, store.GetSocialAccountParams{WorkspaceID: a.WorkspaceID, ID: id})
				if db.IsNotFound(err) || (err == nil && acct.BrandID != rule.BrandID) {
					v.Add(field, "account_ids must be accounts of this brand")
				} else if err != nil {
					return err
				}
			}
		case ActionCreateDraft:
			drafts++
			for _, id := range act.AccountIDs {
				acct, err := q.GetSocialAccount(ctx, store.GetSocialAccountParams{WorkspaceID: a.WorkspaceID, ID: id})
				if db.IsNotFound(err) || (err == nil && acct.BrandID != rule.BrandID) {
					v.Add(field, "account_ids must be accounts of this brand")
				} else if err != nil {
					return err
				}
			}
		case ActionUpdatePost:
			v.Check(strings.TrimSpace(act.Template) != "" && !act.UseAI, field, "template is required; AI rewriting is not available")
		case ActionNotify:
			v.Check(act.Message != "", field, "message is required")
		case ActionWebhook:
			if act.WebhookID == nil {
				v.Add(field, "webhook_id is required")
				continue
			}
			hook, err := q.IntgGetWebhook(ctx, store.IntgGetWebhookParams{WorkspaceID: a.WorkspaceID, ID: *act.WebhookID})
			if db.IsNotFound(err) || (err == nil && (hook.BrandID == nil || *hook.BrandID != rule.BrandID)) {
				v.Add(field, "webhook not found for this brand")
			} else if err != nil {
				return err
			}
		}
	}
	// A run tracks one post: a second reminder offset needs its own rule.
	v.Check(drafts+reminders <= 1, "actions", "at most one of create_draft or create_reminder per rule")
	v.Check(reminders == 0 || schedules == 0, "actions", "a reminder schedules itself; remove schedule_post")
	return v.Err()
}

func (s *Service) load(r *http.Request, q *store.Queries, lock bool) (store.Automation, error) {
	ctx := r.Context()
	a := identity.AccessFrom(ctx)
	var x store.Automation
	id, err := uuid.Parse(chi.URLParam(r, "automationID"))
	if err != nil {
		return x, httpx.NotFound("automation not found")
	}
	if lock {
		x, err = q.AutoGetForUpdate(ctx, store.AutoGetForUpdateParams{WorkspaceID: a.WorkspaceID, ID: id})
	} else {
		x, err = q.AutoGet(ctx, store.AutoGetParams{WorkspaceID: a.WorkspaceID, ID: id})
	}
	if db.IsNotFound(err) || (err == nil && !a.CanAccessBrand(x.BrandID)) {
		return x, httpx.NotFound("automation not found")
	}
	return x, err
}

func record(ctx context.Context, q *store.Queries, r *http.Request, a store.Automation, action string) error {
	return audit.Record(ctx, q, r.UserAgent(), audit.Entry{WorkspaceID: &a.WorkspaceID, BrandID: &a.BrandID, Action: action, TargetType: "automation",
		TargetID: a.ID.String(), Metadata: map[string]any{"name": a.Name, "version": a.Version}})
}

func (s *Service) handleList(w http.ResponseWriter, r *http.Request) error {
	a := identity.AccessFrom(r.Context())
	rows, err := s.q().AutoList(r.Context(), store.AutoListParams{WorkspaceID: a.WorkspaceID, BrandIds: a.BrandFilter()})
	if err != nil {
		return err
	}
	out := []DTO{}
	for _, x := range rows {
		out = append(out, toDTO(x))
	}
	httpx.Data(w, http.StatusOK, out)
	return nil
}

func (s *Service) handleGet(w http.ResponseWriter, r *http.Request) error {
	x, err := s.load(r, s.q(), false)
	if err != nil {
		return err
	}
	httpx.Data(w, http.StatusOK, toDTO(x))
	return nil
}

func marshalRule(rule Rule) (cfg, conds, actions []byte) {
	cfg, _ = json.Marshal(rule.TriggerConfig)
	conds, _ = json.Marshal(rule.Conditions)
	actions, _ = json.Marshal(rule.Actions)
	return cfg, conds, actions
}

func (s *Service) handleCreate(w http.ResponseWriter, r *http.Request) error {
	var rule Rule
	if err := httpx.DecodeJSON(w, r, &rule); err != nil {
		return err
	}
	ctx := r.Context()
	a := identity.AccessFrom(ctx)
	if !a.CanAccessBrand(rule.BrandID) {
		return httpx.NotFound("brand not found")
	}
	p := identity.PrincipalFrom(ctx)
	var out store.Automation
	secret := ""
	err := db.InTx(ctx, s.Pool, func(q *store.Queries) (err error) {
		if _, err := q.GetBrand(ctx, store.GetBrandParams{WorkspaceID: a.WorkspaceID, ID: rule.BrandID}); db.IsNotFound(err) {
			return httpx.NotFound("brand not found")
		} else if err != nil {
			return err
		}
		if err := s.Plans.Feature(ctx, q, a.WorkspaceID, plans.FeatureAutomation); err != nil {
			return err
		}
		if err := s.validate(ctx, q, &rule); err != nil {
			return err
		}
		creator := "user"
		switch {
		case p.IsMCP():
			creator = "mcp_oauth"
		case p.IsAPIKey():
			creator = "api_key"
		}
		status := "active"
		if rule.Paused {
			status = "paused"
		}
		cfg, conds, actions := marshalRule(rule)
		uid := p.UserID
		if out, err = q.AutoCreate(ctx, store.AutoCreateParams{WorkspaceID: a.WorkspaceID, BrandID: rule.BrandID, Name: rule.Name, Description: rule.Description,
			TriggerType: rule.TriggerType, TriggerConfig: cfg, Conditions: conds, Actions: actions, Status: status, MaxRunsPerHour: int32(rule.MaxRunsPerHour), //nolint:gosec // G115: validated
			CreatedByType: creator, CreatedByUserID: &uid}); err != nil {
			return err
		}
		if out, err = q.AutoSetAuthor(ctx, store.AutoSetAuthorParams{UserID: &uid, AiAuthored: approval.ActorFrom(ctx).IsAI, ByApiKey: approval.ByOrdinaryKey(identity.PrincipalFrom(ctx)), ID: out.ID}); err != nil {
			return err
		}
		if secret, err = s.ensureSecret(ctx, q, &out); err != nil {
			return err
		}
		return record(ctx, q, r, out, "automation.create")
	})
	if err != nil {
		return err
	}
	dto := toDTO(out)
	if secret != "" {
		idempotency.MarkSensitive(w)
		dto.WebhookSecret = secret
	}
	httpx.Data(w, http.StatusCreated, dto)
	return nil
}

func (s *Service) handleReplace(w http.ResponseWriter, r *http.Request) error {
	var rule Rule
	if err := httpx.DecodeJSON(w, r, &rule); err != nil {
		return err
	}
	ctx := r.Context()
	var out store.Automation
	secret := ""
	err := db.InTx(ctx, s.Pool, func(q *store.Queries) error {
		x, err := s.load(r, q, true)
		if err != nil {
			return err
		}
		rule.BrandID = x.BrandID // a rule never moves to another brand
		if err := s.validate(ctx, q, &rule); err != nil {
			return err
		}
		cfg, conds, actions := marshalRule(rule)
		if out, err = q.AutoUpdate(ctx, store.AutoUpdateParams{Name: rule.Name, Description: rule.Description, TriggerType: rule.TriggerType, TriggerConfig: cfg,
			Conditions: conds, Actions: actions, MaxRunsPerHour: int32(rule.MaxRunsPerHour), WorkspaceID: x.WorkspaceID, ID: x.ID}); err != nil { //nolint:gosec // G115: validated
			return err
		}
		uid := identity.PrincipalFrom(ctx).UserID
		if out, err = q.AutoSetAuthor(ctx, store.AutoSetAuthorParams{UserID: &uid, AiAuthored: approval.ActorFrom(ctx).IsAI, ByApiKey: approval.ByOrdinaryKey(identity.PrincipalFrom(ctx)), ID: out.ID}); err != nil {
			return err
		}
		if secret, err = s.ensureSecret(ctx, q, &out); err != nil {
			return err
		}
		return record(ctx, q, r, out, "automation.update")
	})
	if err != nil {
		return err
	}
	dto := toDTO(out)
	if secret != "" {
		idempotency.MarkSensitive(w)
		dto.WebhookSecret = secret
	}
	httpx.Data(w, http.StatusOK, dto)
	return nil
}

func (s *Service) handleStatus(status string) httpx.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		ctx := r.Context()
		var out store.Automation
		err := db.InTx(ctx, s.Pool, func(q *store.Queries) error {
			x, err := s.load(r, q, true)
			if err != nil {
				return err
			}
			// Resuming needs the same permissions as writing the rule.
			if status == "active" {
				var actions []Action
				if err := json.Unmarshal(x.Actions, &actions); err != nil {
					return err
				}
				for _, act := range actions {
					if !identity.AccessFrom(ctx).Has(actionPermission[act.Type]) {
						return httpx.Forbidden("permission_denied", "you may not run "+act.Type)
					}
				}
			}
			if out, err = q.AutoSetStatus(ctx, store.AutoSetStatusParams{Status: status, WorkspaceID: x.WorkspaceID, ID: x.ID}); err != nil {
				return err
			}
			return record(ctx, q, r, out, "automation."+status)
		})
		if err != nil {
			return err
		}
		httpx.Data(w, http.StatusOK, toDTO(out))
		return nil
	}
}

func (s *Service) handleDelete(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	err := db.InTx(ctx, s.Pool, func(q *store.Queries) error {
		x, err := s.load(r, q, true)
		if err != nil {
			return err
		}
		if _, err := q.AutoSoftDelete(ctx, store.AutoSoftDeleteParams{WorkspaceID: x.WorkspaceID, ID: x.ID}); err != nil {
			return err
		}
		return record(ctx, q, r, x, "automation.delete")
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// DryRunResult shows what a rule would do without doing it: no posts, messages or AI calls.
type DryRunResult struct {
	WouldRun bool    `json:"would_run"`
	Reason   string  `json:"reason,omitempty"`
	Checks   []Check `json:"checks"`
	Steps    []Step  `json:"steps"`
}

func (s *Service) handleDryRun(w http.ResponseWriter, r *http.Request) error {
	var body struct {
		ArticleID *uuid.UUID `json:"article_id"`
		PostID    *uuid.UUID `json:"post_id"`
	}
	if err := httpx.DecodeJSON(w, r, &body); err != nil {
		return err
	}
	ctx := r.Context()
	q := s.q()
	x, err := s.load(r, q, false)
	if err != nil {
		return err
	}
	ev := Event{WorkspaceID: x.WorkspaceID, BrandID: x.BrandID, Trigger: x.TriggerType, ArticleID: body.ArticleID, PostID: body.PostID}
	sit, err := s.situationOf(ctx, q, x, ev)
	if err != nil {
		return httpx.NotFound("sample article or post not found in this brand")
	}
	ok, checks, err := evaluate(x.Conditions, sit.facts)
	if err != nil {
		return err
	}
	res := DryRunResult{Checks: checks, Steps: []Step{}, Reason: skipReason(ev, sit)}
	res.WouldRun = ok && res.Reason == ""
	var actions []Action
	if err := json.Unmarshal(x.Actions, &actions); err != nil {
		return err
	}
	for _, act := range actions {
		step := Step{Type: act.Type, Status: "planned"}
		if act.Type == ActionCreateDraft {
			var names []string
			for _, acct := range targetsOf(act, sit) {
				names = append(names, acct.DisplayName)
			}
			step.Detail = "accounts: " + strings.Join(names, ", ") + "; text: " + clip(expand(act.Template, sit), 300)
			if act.UseAI {
				step.Detail += " (AI writes the captions)"
			}
		}
		res.Steps = append(res.Steps, step)
	}
	httpx.Data(w, http.StatusOK, res)
	return nil
}

// RunDTO is one entry of the history.
type RunDTO struct {
	ID         uuid.UUID       `json:"id"`
	Trigger    string          `json:"trigger"`
	Status     string          `json:"status"`
	Version    int32           `json:"automation_version"`
	Output     json.RawMessage `json:"output"`
	Error      *string         `json:"error"`
	StartedAt  time.Time       `json:"started_at"`
	FinishedAt *time.Time      `json:"finished_at"`
}

func (s *Service) handleRuns(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	x, err := s.load(r, s.q(), false)
	if err != nil {
		return err
	}
	arg := store.AutoListRunsParams{WorkspaceID: x.WorkspaceID, AutomationID: x.ID, RowLimit: 50}
	if v := r.URL.Query().Get("cursor"); v != "" {
		id, err := uuid.Parse(v)
		if err != nil {
			return httpx.Validation{"cursor": "must be a uuid"}.Err()
		}
		arg.CursorID = &id
	}
	limit := int(arg.RowLimit)
	arg.RowLimit++ // one more tells whether there is a next page
	rows, err := s.q().AutoListRuns(ctx, arg)
	if err != nil {
		return err
	}
	var next *uuid.UUID
	if len(rows) > limit {
		rows = rows[:limit]
		next = &rows[limit-1].ID
	}
	out := []RunDTO{}
	for _, x := range rows {
		out = append(out, RunDTO{ID: x.ID, Trigger: x.TriggerEvent, Status: x.Status, Version: x.AutomationVersion, Output: x.Output, Error: x.Error,
			StartedAt: x.StartedAt, FinishedAt: x.FinishedAt})
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"data": out, "next_cursor": next})
	return nil
}

// handleRetry runs a failed run again. A failed run left no database changes behind.
func (s *Service) handleRetry(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	q := s.q()
	x, err := s.load(r, q, false)
	if err != nil {
		return err
	}
	if x.Status != "active" {
		return httpx.Conflict("automation_paused", "resume the automation first")
	}
	id, err := uuid.Parse(chi.URLParam(r, "runID"))
	if err != nil {
		return httpx.NotFound("run not found")
	}
	old, err := q.AutoGetRun(ctx, store.AutoGetRunParams{WorkspaceID: x.WorkspaceID, ID: id})
	if db.IsNotFound(err) || (err == nil && old.AutomationID != x.ID) {
		return httpx.NotFound("run not found")
	}
	if err != nil {
		return err
	}
	// The run is executed by the worker: AI calls do not fit in a request. Restarting and queueing commit together,
	// so a run can never be left "running" with nobody to execute it.
	err = db.InTx(ctx, s.Pool, func(q *store.Queries) error {
		run, err := q.AutoRestartRun(ctx, old.ID)
		if db.IsNotFound(err) {
			return httpx.Conflict("not_failed", "only a failed run can be retried")
		}
		if err != nil {
			return err
		}
		if _, err := outbox.Enqueue(ctx, q, &x.WorkspaceID, TopicRun, runTask{WorkspaceID: x.WorkspaceID, RunID: run.ID}, time.Time{}); err != nil {
			return err
		}
		return record(ctx, q, r, x, "automation.retry")
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusAccepted)
	return nil
}

// WebhookDTO is an outgoing webhook target.
type WebhookDTO struct {
	ID           uuid.UUID  `json:"id"`
	BrandID      *uuid.UUID `json:"brand_id"`
	Name         string     `json:"name"`
	URL          string     `json:"url"`
	FailureCount int32      `json:"failure_count"`
	Secret       string     `json:"secret,omitempty"` // only in the create response
}

func (s *Service) handleListWebhooks(w http.ResponseWriter, r *http.Request) error {
	a := identity.AccessFrom(r.Context())
	rows, err := s.q().IntgListWebhooks(r.Context(), store.IntgListWebhooksParams{WorkspaceID: a.WorkspaceID, BrandIds: a.BrandFilter()})
	if err != nil {
		return err
	}
	out := []WebhookDTO{}
	for _, h := range rows {
		out = append(out, WebhookDTO{ID: h.ID, BrandID: h.BrandID, Name: h.Name, URL: h.Url, FailureCount: h.FailureCount})
	}
	httpx.Data(w, http.StatusOK, out)
	return nil
}

func (s *Service) handleCreateWebhook(w http.ResponseWriter, r *http.Request) error {
	var body struct {
		BrandID uuid.UUID `json:"brand_id"`
		Name    string    `json:"name"`
		URL     string    `json:"url"`
	}
	if err := httpx.DecodeJSON(w, r, &body); err != nil {
		return err
	}
	ctx := r.Context()
	a := identity.AccessFrom(ctx)
	if !a.CanAccessBrand(body.BrandID) {
		return httpx.NotFound("brand not found")
	}
	v := httpx.Validation{}
	name := strings.TrimSpace(body.Name)
	v.Check(name != "" && len([]rune(name)) <= 120, "name", "required, at most 120 characters")
	u, err := safehttp.ValidateURL(body.URL)
	v.Check(err == nil && u.Scheme == "https", "url", "must be an https URL")
	if err := v.Err(); err != nil {
		return err
	}
	id := uuid.Must(uuid.NewV7())
	secret := security.RandomToken(32)
	enc, err := s.Keys.Encrypt([]byte(secret), webhookAAD(id))
	if err != nil {
		return err
	}
	uid := identity.PrincipalFrom(ctx).UserID
	var h store.Webhook
	err = db.InTx(ctx, s.Pool, func(q *store.Queries) (err error) {
		if _, err := q.GetBrand(ctx, store.GetBrandParams{WorkspaceID: a.WorkspaceID, ID: body.BrandID}); db.IsNotFound(err) {
			return httpx.NotFound("brand not found")
		} else if err != nil {
			return err
		}
		if h, err = q.IntgCreateWebhook(ctx, store.IntgCreateWebhookParams{ID: id, WorkspaceID: a.WorkspaceID, BrandID: &body.BrandID, Name: name,
			Url: u.String(), Events: []string{"automation"}, SecretEnc: enc, CreatedBy: &uid}); err != nil {
			return err
		}
		return audit.Record(ctx, q, r.UserAgent(), audit.Entry{WorkspaceID: &a.WorkspaceID, BrandID: &body.BrandID, Action: "webhook.create",
			TargetType: "webhook", TargetID: id.String()})
	})
	if err != nil {
		return err
	}
	idempotency.MarkSensitive(w)
	httpx.Data(w, http.StatusCreated, WebhookDTO{ID: h.ID, BrandID: h.BrandID, Name: h.Name, URL: h.Url, Secret: secret})
	return nil
}

func (s *Service) handleDeleteWebhook(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	a := identity.AccessFrom(ctx)
	id, err := uuid.Parse(chi.URLParam(r, "webhookID"))
	if err != nil {
		return httpx.NotFound("webhook not found")
	}
	err = db.InTx(ctx, s.Pool, func(q *store.Queries) error {
		h, err := q.IntgGetWebhook(ctx, store.IntgGetWebhookParams{WorkspaceID: a.WorkspaceID, ID: id})
		if db.IsNotFound(err) || (err == nil && h.BrandID != nil && !a.CanAccessBrand(*h.BrandID)) {
			return httpx.NotFound("webhook not found")
		}
		if err != nil {
			return err
		}
		if _, err := q.IntgSoftDeleteWebhook(ctx, store.IntgSoftDeleteWebhookParams{WorkspaceID: a.WorkspaceID, ID: id}); err != nil {
			return err
		}
		return audit.Record(ctx, q, r.UserAgent(), audit.Entry{WorkspaceID: &a.WorkspaceID, BrandID: h.BrandID, Action: "webhook.delete",
			TargetType: "webhook", TargetID: id.String()})
	})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
