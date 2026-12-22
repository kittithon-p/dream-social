package tcas

// Reconcile: makes the reminders and their posts match the stored (and verified) data. Running it again changes
// nothing, so imports, verification and the periodic job all use it.

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/kittithon-p/dream-social/internal/approval"
	"github.com/kittithon-p/dream-social/internal/audit"
	"github.com/kittithon-p/dream-social/internal/locales"
	"github.com/kittithon-p/dream-social/internal/notify"
	"github.com/kittithon-p/dream-social/internal/platform/db"
	"github.com/kittithon-p/dream-social/internal/platform/httpx"
	"github.com/kittithon-p/dream-social/internal/posts"
	"github.com/kittithon-p/dream-social/internal/posts/compose"
	"github.com/kittithon-p/dream-social/internal/publishing"
	"github.com/kittithon-p/dream-social/internal/rbac"
	"github.com/kittithon-p/dream-social/internal/scheduling"
	"github.com/kittithon-p/dream-social/internal/social"
	"github.com/kittithon-p/dream-social/internal/store"
)

// Engine is the part of *publishing.Engine the reminders need.
type Engine interface {
	Schedule(ctx context.Context, q *store.Queries, in publishing.ScheduleInput) ([]publishing.TargetSchedule, error)
	CancelTargets(ctx context.Context, q *store.Queries, workspaceID uuid.UUID, targetIDs []uuid.UUID, reason string) error
	Scheduling() *scheduling.Service
}

// Service holds the TCAS dependencies.
type Service struct {
	Pool     *pgxpool.Pool
	Engine   Engine
	Approval *approval.Service
	Notifier *notify.Notifier // optional
	// Now is the clock (tests override it).
	Now func() time.Time
}

// New builds the service.
func New(pool *pgxpool.Pool, engine Engine, approvalSvc *approval.Service, notifier *notify.Notifier) *Service {
	return &Service{Pool: pool, Engine: engine, Approval: approvalSvc, Notifier: notifier, Now: time.Now}
}

func (s *Service) q() *store.Queries { return store.New(s.Pool) }

// Reasons stored on reminders.
const (
	reasonCancelled  = "announcement_cancelled"
	reasonDeadline   = "deadline_changed"
	reasonUnverified = "awaiting_verification"
	reasonMissed     = "missed"
	reasonMedia      = "platform_needs_media"
	reasonPublished  = "already_published" // never touched or revived again
)

// Status reasons shown on the targets that are stopped.
const (
	stopCancelled = "tcas_cancelled"
	stopChanged   = "tcas_changed"
)

func isConflict(err error) bool {
	var he *httpx.Error
	return errors.As(err, &he) && he.Status == http.StatusConflict
}

func windowOf(d store.TcasDeadline) Window {
	day := func(x pgtype.Date) time.Time {
		return time.Date(x.Time.Year(), x.Time.Month(), x.Time.Day(), 0, 0, 0, 0, Bangkok)
	}
	clock := func(t pgtype.Time) *time.Duration {
		if !t.Valid {
			return nil
		}
		v := time.Duration(t.Microseconds) * time.Microsecond
		return &v
	}
	w := Window{EndsOn: day(d.EndsOn), EndTime: clock(d.EndTime), StartTime: clock(d.StartTime)}
	if d.StartsOn.Valid {
		v := day(d.StartsOn)
		w.StartsOn = &v
	}
	return w
}

type run struct {
	s      *Service
	q      *store.Queries
	prog   store.TcasProgram
	dl     store.TcasDeadline
	window Window
	now    time.Time
	// outcome of stopping each post, so rows that share a post are handled once.
	stopped map[uuid.UUID]stopResult
	notes   []string
}

type stopResult struct{ publishing, live bool }

// Reconcile brings the reminders of one program in line with its data, then schedules what is approved. A post that
// is being published right now is left for the next run.
func (s *Service) Reconcile(ctx context.Context, wsID, programID uuid.UUID) error {
	err := db.InTx(ctx, s.Pool, func(q *store.Queries) error {
		// The program lock serialises planners, so two runs never create the same reminder.
		prog, err := q.TcasGetProgramForUpdate(ctx, store.TcasGetProgramForUpdateParams{WorkspaceID: wsID, ID: programID})
		if err != nil {
			return err
		}
		dl, err := q.TcasGetDeadline(ctx, store.TcasGetDeadlineParams{TcasProgramID: prog.ID, Kind: kindApplication})
		if db.IsNotFound(err) {
			return nil
		}
		if err != nil {
			return err
		}
		r := &run{s: s, q: q, prog: prog, dl: dl, window: windowOf(dl), now: s.Now(), stopped: map[uuid.UUID]stopResult{}}
		switch prog.VerificationStatus {
		case statusCancelled:
			err = r.cancelAll(ctx)
		case statusVerified:
			err = r.plan(ctx)
		default:
			err = r.hold(ctx)
		}
		if err != nil {
			return err
		}
		return r.notify(ctx)
	})
	if err != nil {
		return err
	}
	return s.scheduleApproved(ctx, wsID, programID)
}

func (r *run) brandActive(ctx context.Context) (bool, error) {
	b, err := r.q.GetBrand(ctx, store.GetBrandParams{WorkspaceID: r.prog.WorkspaceID, ID: r.prog.BrandID})
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	return err == nil && b.Status == "active", err
}

func (r *run) rows(ctx context.Context) ([]store.TcasReminder, error) {
	return r.q.TcasListReminders(ctx, r.prog.ID)
}

func (r *run) save(ctx context.Context, row store.TcasReminder, status, reason string, at *time.Time) error {
	var rs *string
	if reason != "" {
		rs = &reason
	}
	return r.q.TcasUpdateReminder(ctx, store.TcasUpdateReminderParams{DeadlineRevision: r.dl.Revision, PlannedAt: at, Status: status, Reason: rs, PostID: row.PostID, ID: row.ID})
}

// stop takes the post of a reminder off the schedule and withdraws its approval.
func (r *run) stop(ctx context.Context, row store.TcasReminder, why string) (stopResult, error) {
	var res stopResult
	if row.PostID == nil {
		return res, nil
	}
	if done, ok := r.stopped[*row.PostID]; ok {
		return done, nil
	}
	post, err := r.q.GetPostByIDForUpdate(ctx, *row.PostID)
	if err != nil {
		return res, err
	}
	states, err := r.q.IntgListPostTargetStates(ctx, post.ID)
	if err != nil {
		return res, err
	}
	var ids []uuid.UUID
	for _, t := range states {
		switch {
		case t.Status == "PROCESSING" || (t.Status == "UNKNOWN" && t.HasOpenJob):
			res.publishing = true
		case t.Status == "PUBLISHED" || t.Status == "UNKNOWN":
			res.live = true
		case t.Status != "CANCELLED" && t.Status != "EXPIRED":
			ids = append(ids, t.ID)
		}
	}
	if len(ids) > 0 {
		if err := r.s.Engine.CancelTargets(ctx, r.q, post.WorkspaceID, ids, why); err != nil {
			return res, err
		}
	}
	if post, err = r.q.GetPostByIDForUpdate(ctx, post.ID); err != nil {
		return res, err
	}
	if err := r.s.Approval.WithdrawApproval(ctx, r.q, post, why); err != nil {
		return res, err
	}
	status := post.Status
	if !res.live && !res.publishing {
		status = "CANCELLED"
	}
	if err := r.q.SetPostStatus(ctx, store.SetPostStatusParams{Status: status, ClearApproval: true, ID: post.ID}); err != nil {
		return res, err
	}
	r.stopped[post.ID] = res
	return res, nil
}

// settlePublished closes the reminder of a post that is already out and asks a person to correct what it said.
func (r *run) settlePublished(ctx context.Context, row store.TcasReminder) error {
	r.addNote("published_old_data")
	return r.save(ctx, row, statusCancelled, reasonPublished, row.PlannedAt)
}

func (r *run) addNote(n string) {
	if !slices.Contains(r.notes, n) {
		r.notes = append(r.notes, n)
	}
}

// cancelAll stops everything of a cancelled announcement.
func (r *run) cancelAll(ctx context.Context) error {
	rows, err := r.rows(ctx)
	if err != nil {
		return err
	}
	changed, live := 0, 0
	for _, row := range rows {
		if row.Status == statusCancelled && row.Reason != nil && (*row.Reason == reasonCancelled || *row.Reason == reasonPublished) {
			continue
		}
		res, err := r.stop(ctx, row, stopCancelled)
		if err != nil {
			return err
		}
		if res.publishing {
			continue // retried by the periodic job
		}
		changed++
		reason := reasonCancelled
		if res.live {
			live++
			reason = reasonPublished
		}
		if err := r.save(ctx, row, statusCancelled, reason, row.PlannedAt); err != nil {
			return err
		}
	}
	if changed > 0 {
		r.addNote("cancelled")
		if live > 0 {
			r.addNote("cancelled_published")
		}
	}
	return nil
}

// hold stops everything while changed data waits for a person.
func (r *run) hold(ctx context.Context) error {
	rows, err := r.rows(ctx)
	if err != nil {
		return err
	}
	held := 0
	for _, row := range rows {
		if row.Status != "planned" && row.Status != "needs_review" {
			continue
		}
		res, err := r.stop(ctx, row, stopChanged)
		if err != nil {
			return err
		}
		if res.publishing {
			continue
		}
		if res.live {
			if err := r.settlePublished(ctx, row); err != nil {
				return err
			}
			continue
		}
		held++
		if err := r.save(ctx, row, "paused", reasonUnverified, row.PlannedAt); err != nil {
			return err
		}
	}
	if held > 0 {
		r.addNote("changed_held")
	}
	return nil
}

func sameInstant(a, b *time.Time) bool {
	if a == nil || b == nil {
		return a == b
	}
	return a.Equal(*b)
}

// plan applies the verified data: updates existing reminders, adds missing ones and creates their posts.
func (r *run) plan(ctx context.Context) error {
	rows, err := r.rows(ctx)
	if err != nil {
		return err
	}
	slots := map[string]Slot{}
	var order []string
	for _, sl := range Plan(r.window, r.prog.ArticlePublishedAt) {
		slots[sl.Offset] = sl
		order = append(order, sl.Offset)
	}
	closed := r.window.Closed(r.now)
	seen := map[string]bool{}
	stale := map[uuid.UUID][]store.TcasReminder{} // posts that need new text, by post id
	for _, row := range rows {
		seen[row.OffsetKind+"/"+row.SocialAccountID.String()] = true
		sl, wanted := slots[row.OffsetKind]
		at := sl.At
		if row.OffsetKind == OffsetArticle && at != nil && row.PlannedAt != nil && row.Status != "paused" {
			at = row.PlannedAt // fixed once: publication does not move with the deadline
		}
		reason := ""
		if row.Reason != nil {
			reason = *row.Reason
		}
		if reason == reasonPublished {
			continue
		}
		revived := row.Status == statusCancelled && reason == reasonCancelled
		if row.DeadlineRevision == r.dl.Revision && row.Status != "paused" && !revived && (sameInstant(row.PlannedAt, at) || reason == reasonMedia) {
			continue // already reflects the data; a time that has simply arrived is not a change
		}
		switch {
		case wanted && at == nil:
			res, err := r.stop(ctx, row, stopChanged)
			if err != nil {
				return err
			}
			if res.publishing {
				continue
			}
			if res.live {
				if err := r.settlePublished(ctx, row); err != nil {
					return err
				}
				continue
			}
			if err := r.save(ctx, row, "needs_review", sl.Reason, nil); err != nil {
				return err
			}
		case !wanted || !possible(r.window, *at, r.now):
			res, err := r.stop(ctx, row, stopChanged)
			if err != nil {
				return err
			}
			if res.publishing {
				continue
			}
			if res.live {
				if err := r.settlePublished(ctx, row); err != nil {
					return err
				}
				continue
			}
			if err := r.save(ctx, row, statusCancelled, reasonDeadline, at); err != nil {
				return err
			}
		case row.PostID == nil:
			if err := r.save(ctx, row, "planned", "", at); err != nil {
				return err
			}
		default:
			res, err := r.stop(ctx, row, stopChanged)
			if err != nil {
				return err
			}
			if res.publishing {
				continue
			}
			if res.live {
				if err := r.settlePublished(ctx, row); err != nil {
					return err
				}
				continue
			}
			if err := r.save(ctx, row, "planned", "", at); err != nil {
				return err
			}
			row.PlannedAt = at
			stale[*row.PostID] = append(stale[*row.PostID], row)
		}
	}
	for postID, group := range stale {
		if err := r.revise(ctx, postID, group); err != nil {
			return err
		}
	}
	if !closed {
		if err := r.insertMissing(ctx, order, slots, seen); err != nil {
			return err
		}
	}
	return r.createPosts(ctx, order)
}

func (r *run) insertMissing(ctx context.Context, order []string, slots map[string]Slot, seen map[string]bool) error {
	accounts, err := r.q.TcasListActiveAccountIDs(ctx, store.TcasListActiveAccountIDsParams{WorkspaceID: r.prog.WorkspaceID, BrandID: r.prog.BrandID})
	if err != nil {
		return err
	}
	review := false
	for _, offset := range order {
		sl := slots[offset]
		if sl.At != nil && !possible(r.window, *sl.At, r.now) {
			continue
		}
		for _, acct := range accounts {
			if seen[offset+"/"+acct.String()] {
				continue
			}
			arg := store.TcasInsertReminderParams{WorkspaceID: r.prog.WorkspaceID, BrandID: r.prog.BrandID, TcasProgramID: r.prog.ID, OffsetKind: offset,
				SocialAccountID: acct, DedupeKey: "tcas:" + r.prog.ID.String() + ":" + offset + ":" + acct.String(), DeadlineRevision: r.dl.Revision,
				PlannedAt: sl.At, Status: "planned"}
			if sl.At == nil {
				arg.Status, arg.Reason = "needs_review", &sl.Reason
				review = true
			}
			if _, err := r.q.TcasInsertReminder(ctx, arg); err != nil && !db.IsNotFound(err) {
				return err
			}
		}
	}
	if review {
		r.addNote("unknown_deadline")
	}
	return nil
}

// draft builds the content of one reminder for the given accounts, using the brand override template if there is one.
func (r *run) draft(ctx context.Context, offset string, planned time.Time, accounts []uuid.UUID) (posts.Draft, []uuid.UUID, error) {
	tmpl := defaultTemplates[offset] + linkLines
	list, err := r.q.ListTemplates(ctx, store.ListTemplatesParams{WorkspaceID: r.prog.WorkspaceID, BrandIds: []uuid.UUID{r.prog.BrandID}})
	if err != nil {
		return posts.Draft{}, nil, err
	}
	for _, t := range list {
		if t.Name == "tcas:"+offset && (t.BrandID == nil || *t.BrandID == r.prog.BrandID) {
			tmpl = t.Body
			if t.BrandID != nil {
				break // the brand template wins over the workspace one
			}
		}
	}
	c := compose.Content{Caption: render(tmpl, r.prog, r.window), ContentKind: "feed"}
	if r.prog.ArticleUrl != nil {
		c.LinkURL = *r.prog.ArticleUrl
	} else {
		c.LinkURL = r.prog.AnnouncementUrl
	}
	var rejected []uuid.UUID
	for _, id := range accounts {
		acct, err := r.q.GetSocialAccountByID(ctx, id)
		if err != nil {
			return posts.Draft{}, nil, err
		}
		format := social.FormatFeed
		switch acct.Provider {
		case social.LineOA:
			format = "broadcast"
		case "pinterest":
			format = "pin"
		}
		t := compose.Target{SocialAccountID: id, Provider: acct.Provider, Format: format, Options: map[string]any{}}
		probe := c
		probe.Targets = []compose.Target{t}
		if _, issues := compose.Check(probe, "", true); compose.HasErrors(issues) {
			rejected = append(rejected, id) // e.g. platforms that cannot post without media
			continue
		}
		c.Targets = append(c.Targets, t)
	}
	deadline, _ := r.window.Deadline()
	// Words like "7 days left" or "today" are only true on the planned day, so the post expires with that day however
	// it gets delayed (queue pause, retries, manual reschedule).
	if offset != OffsetArticle {
		p := planned.In(Bangkok)
		if end := time.Date(p.Year(), p.Month(), p.Day()+1, 0, 0, 0, 0, Bangkok); end.Before(deadline) {
			deadline = end
		}
	}
	title := strings.TrimSpace("TCAS " + r.prog.University + " " + r.prog.Program + " " + offset)
	return posts.Draft{WorkspaceID: r.prog.WorkspaceID, BrandID: r.prog.BrandID, Title: title, Author: posts.AuthorSystem, Content: c,
		ExpiresAt: &deadline, StrictExpiry: true, Note: "tcas reminder " + offset}, rejected, nil
}

// submit sends a generated post into the brand approval policy.
func (r *run) submit(ctx context.Context, post store.Post, v store.PostVersion, opts ...approval.SubmitOption) error {
	c, err := compose.LoadVersion(ctx, r.q, post, v)
	if err != nil {
		return err
	}
	_, err = r.s.Approval.SubmitVersion(ctx, r.q, post, v, c, approval.Actor{Type: "system", Via: "automation"}, "TCAS reminder", opts...)
	return err
}

// revise writes new text for a post whose data changed; it needs a person again whatever the policy says.
func (r *run) revise(ctx context.Context, postID uuid.UUID, group []store.TcasReminder) error {
	if ok, err := r.brandActive(ctx); err != nil || !ok {
		return err
	}
	post, err := r.q.GetPostByIDForUpdate(ctx, postID)
	if err != nil {
		return err
	}
	accounts := make([]uuid.UUID, 0, len(group))
	for _, row := range group {
		accounts = append(accounts, row.SocialAccountID)
	}
	d, _, err := r.draft(ctx, group[0].OffsetKind, *group[0].PlannedAt, accounts)
	if err != nil || len(d.Content.Targets) == 0 {
		return err
	}
	post, v, err := posts.ReviseDraft(ctx, r.q, post, d)
	if err != nil {
		return err
	}
	return r.submit(ctx, post, v, approval.ForceReview())
}

// createPosts makes one draft per offset and time for the reminders that have none yet.
func (r *run) createPosts(ctx context.Context, order []string) error {
	// Nothing is written for an archived brand; its reminders wait.
	if ok, err := r.brandActive(ctx); err != nil || !ok {
		return err
	}
	rows, err := r.rows(ctx)
	if err != nil {
		return err
	}
	for _, offset := range order {
		var group []store.TcasReminder
		for _, row := range rows {
			if row.OffsetKind == offset && row.Status == "planned" && row.PostID == nil && row.PlannedAt != nil && row.PlannedAt.After(r.now) {
				group = append(group, row)
			}
		}
		if len(group) == 0 {
			continue
		}
		accounts := make([]uuid.UUID, 0, len(group))
		for _, row := range group {
			accounts = append(accounts, row.SocialAccountID)
		}
		d, rejected, err := r.draft(ctx, offset, *group[0].PlannedAt, accounts)
		if err != nil {
			return err
		}
		var post store.Post
		if len(d.Content.Targets) > 0 {
			var v store.PostVersion
			if post, v, err = posts.CreateDraft(ctx, r.q, d); err != nil {
				return err
			}
			if err := r.submit(ctx, post, v); err != nil {
				return err
			}
		}
		for _, row := range group {
			if slices.Contains(rejected, row.SocialAccountID) {
				if err := r.save(ctx, row, "needs_review", reasonMedia, row.PlannedAt); err != nil {
					return err
				}
				continue
			}
			row.PostID = &post.ID
			if err := r.save(ctx, row, "planned", "", row.PlannedAt); err != nil {
				return err
			}
		}
	}
	return nil
}

func (r *run) notify(ctx context.Context) error {
	if len(r.notes) == 0 {
		return nil
	}
	if err := audit.Record(ctx, r.q, "", audit.Entry{WorkspaceID: &r.prog.WorkspaceID, BrandID: &r.prog.BrandID, Action: "tcas.reconcile",
		TargetType: "tcas_program", TargetID: r.prog.ID.String(), Metadata: map[string]any{"status": r.prog.VerificationStatus}}); err != nil {
		return err
	}
	if r.s.Notifier == nil {
		return nil
	}
	users, err := notify.Members(ctx, r.q, r.prog.WorkspaceID, r.prog.BrandID, rbac.PermPostsApprove)
	if err != nil {
		return err
	}
	brand := r.prog.BrandID
	_, err = r.s.Notifier.Send(ctx, r.q, notify.Message{WorkspaceID: r.prog.WorkspaceID, BrandID: &brand, Type: notify.TypeApprovalRequested,
		Severity: notify.SeverityWarning, Code: "tcas_update", Params: map[string]any{"university": r.prog.University, "notes": r.notes}, LinkPath: "/tcas/" + r.prog.ID.String(),
		Data: map[string]any{"tcas_program_id": r.prog.ID}}, users)
	return err
}

// scheduleApproved puts approved reminder posts on the calendar at their planned time, one transaction per post.
func (s *Service) scheduleApproved(ctx context.Context, wsID, programID uuid.UUID) error {
	prog, err := s.q().TcasGetProgram(ctx, store.TcasGetProgramParams{WorkspaceID: wsID, ID: programID})
	if err != nil || prog.VerificationStatus != statusVerified {
		return err
	}
	rows, err := s.q().TcasListReminders(ctx, programID)
	if err != nil {
		return err
	}
	done := map[uuid.UUID]bool{}
	var errs []error
	for _, row := range rows {
		if row.Status != "planned" || row.PostID == nil || row.PlannedAt == nil || done[*row.PostID] {
			continue
		}
		done[*row.PostID] = true
		if err := s.schedule(ctx, row); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

func dateOf(t time.Time) string { return t.In(Bangkok).Format(time.DateOnly) }

func (s *Service) schedule(ctx context.Context, row store.TcasReminder) error {
	return db.InTx(ctx, s.Pool, func(q *store.Queries) error {
		post, err := q.GetPostByIDForUpdate(ctx, *row.PostID)
		if err != nil {
			return err
		}
		// Only posts approved and not yet scheduled. A person who scheduled or cancelled it keeps their choice.
		if post.DeletedAt != nil || post.Status != "APPROVED" || post.ApprovedVersionID == nil || post.CurrentVersionID == nil ||
			*post.ApprovedVersionID != *post.CurrentVersionID {
			return nil
		}
		// An archived brand: the reminder waits; it is missed only if its day passes.
		if b, err := q.GetBrand(ctx, store.GetBrandParams{WorkspaceID: post.WorkspaceID, ID: post.BrandID}); err == nil && b.Status != "active" {
			return nil
		}
		now := s.Now()
		planned := *row.PlannedAt
		at := planned
		if earliest := now.Add(2 * time.Minute); at.Before(earliest) {
			at = earliest
		}
		// "7 days left" is only true on its own day: a reminder never moves to another date.
		missed := func(why string) error {
			return s.giveUp(ctx, q, post, statusCancelled, reasonMissed+": "+why, why)
		}
		if dateOf(at) != dateOf(planned) || (post.ExpiresAt != nil && !at.Before(*post.ExpiresAt)) {
			return missed("approved_late")
		}
		in := publishing.ScheduleInput{WorkspaceID: post.WorkspaceID, BrandID: post.BrandID, PostID: post.ID, VersionID: *post.CurrentVersionID,
			Mode: publishing.ModeAt, At: &at, ActorType: "system"}
		_, err = s.Engine.Schedule(ctx, q, in)
		var he *httpx.Error
		if errors.As(err, &he) && he.Code == publishing.ErrCodeRuleViolation {
			// Move to the nearest time the posting rules allow, still on the planned date.
			version, verr := q.GetPostVersion(ctx, *post.CurrentVersionID)
			if verr != nil {
				return verr
			}
			targets, terr := q.ListTargetsForVersion(ctx, version.ID)
			if terr != nil {
				return terr
			}
			next, nerr := s.commonTime(ctx, q, post, version, targets, at)
			if nerr != nil || dateOf(next) != dateOf(planned) {
				return missed("no_allowed_time")
			}
			in.At = &next
			_, err = s.Engine.Schedule(ctx, q, in)
		}
		if errors.As(err, &he) {
			return missed(he.Message)
		}
		return err
	})
}

// commonTime finds the first time from after that the posting rules allow for every target of the post.
func (s *Service) commonTime(ctx context.Context, q *store.Queries, post store.Post, v store.PostVersion, targets []store.ListTargetsForVersionRow, after time.Time) (time.Time, error) {
	at := after
	for range 20 {
		moved := false
		for _, t := range targets {
			next, err := s.Engine.Scheduling().NextCompliantTime(ctx, q, scheduling.Target{WorkspaceID: post.WorkspaceID, BrandID: post.BrandID,
				AccountID: t.SocialAccountID, PostID: post.ID, Format: t.ContentFormat, ContentKind: post.ContentKind, ContentHash: v.ContentHash,
				ExpiresAt: post.ExpiresAt, StrictExpiry: post.StrictExpiry}, at)
			if err != nil {
				return at, err
			}
			if next.After(at) {
				at, moved = next, true
			}
		}
		if !moved {
			return at, nil
		}
	}
	return at, scheduling.ErrNoSlot
}

// giveUp closes every reminder of a post that will not be scheduled and tells the approvers; nothing is dropped
// silently.
func (s *Service) giveUp(ctx context.Context, q *store.Queries, post store.Post, status, reason, why string) error {
	rows, err := q.TcasRemindersByPost(ctx, &post.ID)
	if err != nil {
		return err
	}
	for _, row := range rows {
		if row.Status == status && row.Reason != nil && *row.Reason == reason {
			return nil
		}
		if err := q.TcasUpdateReminder(ctx, store.TcasUpdateReminderParams{DeadlineRevision: row.DeadlineRevision, PlannedAt: row.PlannedAt, Status: status,
			Reason: &reason, PostID: row.PostID, ID: row.ID}); err != nil {
			return err
		}
	}
	if s.Notifier == nil {
		return nil
	}
	users, err := notify.Members(ctx, q, post.WorkspaceID, post.BrandID, rbac.PermPostsApprove)
	if err != nil {
		return err
	}
	params := map[string]any{"title": post.Title, "detail": locales.ReasonText(why)}
	if locales.Has("statusReasons", why) {
		params["detail_code"] = why
	}
	brand := post.BrandID
	_, err = s.Notifier.Send(ctx, q, notify.Message{WorkspaceID: post.WorkspaceID, BrandID: &brand, Type: notify.TypeApprovalRequested,
		Severity: notify.SeverityWarning, Code: "tcas_missed", Params: params, LinkPath: "/posts/" + post.ID.String(),
		Data: map[string]any{"post_id": post.ID}}, users)
	return err
}

// Tick reconciles every program whose window is not over. Run it every minute as a scheduler job.
func (s *Service) Tick(ctx context.Context) error {
	from := s.Now().In(Bangkok).AddDate(0, 0, -1)
	list, err := s.q().TcasListProgramsToSync(ctx, store.TcasListProgramsToSyncParams{
		FromDate: pgtype.Date{Time: time.Date(from.Year(), from.Month(), from.Day(), 0, 0, 0, 0, time.UTC), Valid: true}, RowLimit: 2000})
	if err != nil {
		return err
	}
	var errs []error
	for _, p := range list {
		if err := s.Reconcile(ctx, p.WorkspaceID, p.ID); err != nil && !isConflict(err) {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}
