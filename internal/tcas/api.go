package tcas

import (
	"context"
	"encoding/hex"
	"io"
	"mime"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/kittithon-p/dream-social/internal/approval"
	"github.com/kittithon-p/dream-social/internal/audit"
	"github.com/kittithon-p/dream-social/internal/identity"
	"github.com/kittithon-p/dream-social/internal/platform/db"
	"github.com/kittithon-p/dream-social/internal/platform/httpx"
	"github.com/kittithon-p/dream-social/internal/rbac"
	"github.com/kittithon-p/dream-social/internal/store"
	"github.com/kittithon-p/dream-social/internal/workspace"
)

// Routes mounts the workspace-scoped routes.
func (s *Service) Routes(r chi.Router) {
	read := workspace.Require(rbac.PermPostsRead)
	decide := workspace.Require(rbac.PermPostsApprove)
	r.With(read).Get("/tcas/programs", httpx.Handle(s.handleList))
	r.With(read).Get("/tcas/programs/{programID}", httpx.Handle(s.handleGet))
	r.With(workspace.Require(rbac.PermPostsDraft)).Post("/tcas/import", httpx.Handle(s.handleImport))
	r.With(decide).Post("/tcas/programs/{programID}/verify", httpx.Handle(s.handleVerify))
	r.With(decide).Post("/tcas/programs/{programID}/cancel", httpx.Handle(s.handleCancel))
}

// ProgramDTO is one admission record.
type ProgramDTO struct {
	ID                 uuid.UUID     `json:"id"`
	BrandID            uuid.UUID     `json:"brand_id"`
	University         string        `json:"university"`
	Faculty            string        `json:"faculty"`
	Program            string        `json:"program"`
	TcasYear           int16         `json:"tcas_year"`
	TcasRound          string        `json:"tcas_round"`
	AnnouncementURL    string        `json:"announcement_url"`
	ArticleURL         *string       `json:"article_url"`
	VerificationStatus string        `json:"verification_status"`
	SourceUpdatedAt    *time.Time    `json:"source_updated_at"`
	Notes              string        `json:"notes"`
	DataVersion        string        `json:"data_version,omitempty"` // send back with /verify
	StartDate          *string       `json:"application_start_date,omitempty"`
	EndDate            string        `json:"application_end_date,omitempty"`
	EndTime            *string       `json:"application_end_time,omitempty"` // null = unknown
	Reminders          []ReminderDTO `json:"reminders,omitempty"`
}

// ReminderDTO is one planned reminder.
type ReminderDTO struct {
	Offset          string     `json:"offset"`
	SocialAccountID uuid.UUID  `json:"social_account_id"`
	PlannedAt       *time.Time `json:"planned_at"`
	Status          string     `json:"status"`
	Reason          *string    `json:"reason"`
	PostID          *uuid.UUID `json:"post_id"`
}

func toDTO(p store.TcasProgram) ProgramDTO {
	return ProgramDTO{ID: p.ID, BrandID: p.BrandID, University: p.University, Faculty: p.Faculty, Program: p.Program, TcasYear: p.TcasYear, TcasRound: p.TcasRound,
		AnnouncementURL: p.AnnouncementUrl, ArticleURL: p.ArticleUrl, VerificationStatus: p.VerificationStatus, SourceUpdatedAt: p.SourceUpdatedAt, Notes: p.Notes}
}

func (s *Service) detail(ctx context.Context, q *store.Queries, p store.TcasProgram) (ProgramDTO, error) {
	out := toDTO(p)
	d, err := q.TcasGetDeadline(ctx, store.TcasGetDeadlineParams{TcasProgramID: p.ID, Kind: kindApplication})
	if err != nil && !db.IsNotFound(err) {
		return out, err
	}
	if err == nil {
		out.DataVersion = dataVersion(p, d)
		out.EndDate = d.EndsOn.Time.Format(time.DateOnly)
		if d.StartsOn.Valid {
			v := d.StartsOn.Time.Format(time.DateOnly)
			out.StartDate = &v
		}
		if d.EndTime.Valid {
			v := time.Time{}.Add(time.Duration(d.EndTime.Microseconds) * time.Microsecond).Format("15:04")
			out.EndTime = &v
		}
	}
	rows, err := q.TcasListReminders(ctx, p.ID)
	for _, x := range rows {
		out.Reminders = append(out.Reminders, ReminderDTO{Offset: x.OffsetKind, SocialAccountID: x.SocialAccountID, PlannedAt: x.PlannedAt, Status: x.Status,
			Reason: x.Reason, PostID: x.PostID})
	}
	return out, err
}

func (s *Service) load(r *http.Request, q *store.Queries, lock bool) (store.TcasProgram, error) {
	ctx := r.Context()
	a := identity.AccessFrom(ctx)
	var p store.TcasProgram
	id, err := uuid.Parse(chi.URLParam(r, "programID"))
	if err != nil {
		return p, httpx.NotFound("program not found")
	}
	if lock {
		p, err = q.TcasGetProgramForUpdate(ctx, store.TcasGetProgramForUpdateParams{WorkspaceID: a.WorkspaceID, ID: id})
	} else {
		p, err = q.TcasGetProgram(ctx, store.TcasGetProgramParams{WorkspaceID: a.WorkspaceID, ID: id})
	}
	if db.IsNotFound(err) || (err == nil && !a.CanAccessBrand(p.BrandID)) {
		return p, httpx.NotFound("program not found")
	}
	return p, err
}

func (s *Service) handleList(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	a := identity.AccessFrom(ctx)
	arg := store.TcasListProgramsParams{WorkspaceID: a.WorkspaceID, BrandIds: a.BrandFilter(), RowLimit: 100}
	query := r.URL.Query()
	v := httpx.Validation{}
	parse := func(name string) *uuid.UUID {
		if query.Get(name) == "" {
			return nil
		}
		id, err := uuid.Parse(query.Get(name))
		v.Check(err == nil, name, "must be a uuid")
		return &id
	}
	arg.BrandID, arg.CursorID = parse("brand_id"), parse("cursor")
	if st := query.Get("status"); st != "" {
		arg.Status = &st
	}
	if err := v.Err(); err != nil {
		return err
	}
	limit := int(arg.RowLimit)
	arg.RowLimit++ // one more tells whether there is a next page
	rows, err := s.q().TcasListPrograms(ctx, arg)
	if err != nil {
		return err
	}
	var next *uuid.UUID
	if len(rows) > limit {
		rows = rows[:limit]
		next = &rows[limit-1].ID
	}
	out := []ProgramDTO{}
	for _, p := range rows {
		out = append(out, toDTO(p))
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"data": out, "next_cursor": next})
	return nil
}

func (s *Service) handleGet(w http.ResponseWriter, r *http.Request) error {
	p, err := s.load(r, s.q(), false)
	if err != nil {
		return err
	}
	out, err := s.detail(r.Context(), s.q(), p)
	if err != nil {
		return err
	}
	httpx.Data(w, http.StatusOK, out)
	return nil
}

// handleImport accepts {"brand_id", "records": [...]} as JSON, or a CSV body with ?brand_id=.
func (s *Service) handleImport(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	a := identity.AccessFrom(ctx)
	var req struct {
		BrandID uuid.UUID `json:"brand_id"`
		Records []Record  `json:"records"`
	}
	mt, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if mt == "text/csv" {
		id, err := uuid.Parse(r.URL.Query().Get("brand_id"))
		if err != nil {
			return httpx.Validation{"brand_id": "required query parameter"}.Err()
		}
		req.BrandID = id
		if req.Records, err = ParseCSV(io.LimitReader(http.MaxBytesReader(w, r.Body, httpx.MaxBodyBytes), httpx.MaxBodyBytes)); err != nil {
			return httpx.Unprocessable("invalid_csv", err.Error())
		}
	} else if err := httpx.DecodeJSON(w, r, &req); err != nil {
		return err
	}
	if len(req.Records) == 0 || len(req.Records) > maxRecords {
		return httpx.Validation{"records": "between 1 and 500 records"}.Err()
	}
	if !a.CanAccessBrand(req.BrandID) {
		return httpx.NotFound("brand not found")
	}
	if _, err := s.q().GetBrand(ctx, store.GetBrandParams{WorkspaceID: a.WorkspaceID, ID: req.BrandID}); err != nil {
		if db.IsNotFound(err) {
			return httpx.NotFound("brand not found")
		}
		return err
	}
	out, err := s.Import(ctx, r.UserAgent(), a.WorkspaceID, req.BrandID, req.Records)
	if err != nil {
		return err
	}
	httpx.Data(w, http.StatusOK, out)
	return nil
}

// decide runs a person's decision about a program and applies it at once.
func (s *Service) decide(w http.ResponseWriter, r *http.Request, action string, apply func(ctx context.Context, q *store.Queries, p store.TcasProgram) error) error {
	ctx := r.Context()
	if approval.ActorFrom(ctx).IsAI {
		return httpx.Coded(http.StatusForbidden, "ai_agent_cannot_approve", nil)
	}
	var prog store.TcasProgram
	err := db.InTx(ctx, s.Pool, func(q *store.Queries) (err error) {
		if prog, err = s.load(r, q, true); err != nil {
			return err
		}
		if err := apply(ctx, q, prog); err != nil {
			return err
		}
		return audit.Record(ctx, q, r.UserAgent(), audit.Entry{WorkspaceID: &prog.WorkspaceID, BrandID: &prog.BrandID, Action: action,
			TargetType: "tcas_program", TargetID: prog.ID.String()})
	})
	if err != nil {
		return err
	}
	// The decision is stored; a reminder being published right now is handled by the periodic job.
	if err := s.Reconcile(ctx, prog.WorkspaceID, prog.ID); err != nil && !isConflict(err) {
		return err
	}
	if prog, err = s.q().TcasGetProgram(ctx, store.TcasGetProgramParams{WorkspaceID: prog.WorkspaceID, ID: prog.ID}); err != nil {
		return err
	}
	out, err := s.detail(ctx, s.q(), prog)
	if err != nil {
		return err
	}
	httpx.Data(w, http.StatusOK, out)
	return nil
}

func (s *Service) setStatus(ctx context.Context, q *store.Queries, p store.TcasProgram, status string) error {
	uid := identity.PrincipalFrom(ctx).UserID
	now := s.Now().UTC()
	_, err := q.TcasSetVerification(ctx, store.TcasSetVerificationParams{VerificationStatus: status, VerifiedBy: &uid, VerifiedAt: &now, WorkspaceID: p.WorkspaceID, ID: p.ID})
	return err
}

// dataVersion identifies the facts a person looked at.
func dataVersion(p store.TcasProgram, d store.TcasDeadline) string {
	return hex.EncodeToString(p.SourceHash) + "-" + strconv.Itoa(int(d.Revision))
}

// handleVerify marks a record verified. Only a signed-in person may do it, and only for the data they saw. They may
// fill in the closing time read in the announcement, or clear it with an empty string.
func (s *Service) handleVerify(w http.ResponseWriter, r *http.Request) error {
	var req struct {
		DataVersion string  `json:"data_version"`
		EndTime     *string `json:"application_end_time"`
	}
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		return err
	}
	if p := identity.PrincipalFrom(r.Context()); p == nil || !p.IsSessionUser() {
		return httpx.Coded(http.StatusForbidden, "person_required", nil)
	}
	var clock pgtype.Time
	if req.EndTime != nil {
		var ok bool
		if clock, ok = parseClock(*req.EndTime); !ok {
			return httpx.Validation{"application_end_time": "HH:MM or empty"}.Err()
		}
	}
	return s.decide(w, r, "tcas.verify", func(ctx context.Context, q *store.Queries, p store.TcasProgram) error {
		d, err := q.TcasGetDeadline(ctx, store.TcasGetDeadlineParams{TcasProgramID: p.ID, Kind: kindApplication})
		if err != nil {
			return err
		}
		if req.DataVersion != dataVersion(p, d) {
			return httpx.Coded(http.StatusConflict, "data_changed", nil)
		}
		if req.EndTime != nil {
			if err := setEndTime(ctx, q, p.ID, clock); err != nil {
				return err
			}
		}
		return s.setStatus(ctx, q, p, statusVerified)
	})
}

func setEndTime(ctx context.Context, q *store.Queries, programID uuid.UUID, clock pgtype.Time) error {
	d, err := q.TcasGetDeadline(ctx, store.TcasGetDeadlineParams{TcasProgramID: programID, Kind: kindApplication})
	if err != nil || d.EndTime == clock {
		return err
	}
	_, err = q.TcasUpdateDeadline(ctx, store.TcasUpdateDeadlineParams{StartsOn: d.StartsOn, StartTime: d.StartTime, EndsOn: d.EndsOn, EndTime: clock,
		Timezone: d.Timezone, EndsAt: endsAt(d.EndsOn, clock), ID: d.ID})
	return err
}

func (s *Service) handleCancel(w http.ResponseWriter, r *http.Request) error {
	return s.decide(w, r, "tcas.cancel", func(ctx context.Context, q *store.Queries, p store.TcasProgram) error {
		if err := q.TcasWithdrawReminderApprovals(ctx, p.ID); err != nil {
			return err
		}
		return s.setStatus(ctx, q, p, statusCancelled)
	})
}
