package workspace

import (
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	"github.com/google/uuid"

	"github.com/kittithon-p/dream-social/internal/identity"
	"github.com/kittithon-p/dream-social/internal/platform/httpx"
	"github.com/kittithon-p/dream-social/internal/store"
)

// AuditLogDTO is the API view of one activity entry.
type AuditLogDTO struct {
	ID           uuid.UUID       `json:"id"`
	Action       string          `json:"action"`
	ActorType    string          `json:"actor_type"`
	ActorEmail   *string         `json:"actor_email"`
	ActorName    *string         `json:"actor_name"`
	ActorKeyName *string         `json:"actor_key_name"`
	BrandID      *uuid.UUID      `json:"brand_id"`
	TargetType   string          `json:"target_type"`
	TargetID     string          `json:"target_id"`
	IP           string          `json:"ip"`
	Metadata     json.RawMessage `json:"metadata"`
	CreatedAt    time.Time       `json:"created_at"`
}

// handleListAuditLogs pages with a UUIDv7 cursor (ids are time-ordered, so id < cursor means older).
func (s *Service) handleListAuditLogs(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	a := identity.AccessFrom(ctx)
	q := r.URL.Query()
	limit := 50
	if v := q.Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > 200 {
			return httpx.Validation{"limit": "must be 1-200"}.Err()
		}
		limit = n
	}
	arg := store.ListAuditLogsParams{WorkspaceID: &a.WorkspaceID, RowLimit: int32(limit + 1)}
	if v := q.Get("action"); v != "" {
		if len(v) > 64 {
			return httpx.Validation{"action": "max 64 characters"}.Err()
		}
		arg.ActionPrefix = &v
	}
	if v := q.Get("cursor"); v != "" {
		id, err := uuid.Parse(v)
		if err != nil {
			return httpx.Validation{"cursor": "invalid cursor"}.Err()
		}
		arg.CursorID = &id
	}
	if v := q.Get("actor_user_id"); v != "" {
		id, err := uuid.Parse(v)
		if err != nil {
			return httpx.Validation{"actor_user_id": "invalid id"}.Err()
		}
		arg.ActorUserID = &id
	}
	rows, err := s.q().ListAuditLogs(ctx, arg)
	if err != nil {
		return err
	}
	var next *string
	if len(rows) > limit {
		rows = rows[:limit]
		c := rows[len(rows)-1].ID.String()
		next = &c
	}
	out := make([]AuditLogDTO, 0, len(rows))
	for _, row := range rows {
		if !a.AllBrands && row.BrandID != nil && !a.CanAccessBrand(*row.BrandID) {
			continue // brand-restricted members do not see activity of other brands
		}
		ip := ""
		if row.Ip != nil {
			ip = row.Ip.String()
		}
		out = append(out, AuditLogDTO{ID: row.ID, Action: row.Action, ActorType: row.ActorType, ActorEmail: row.ActorEmail, ActorName: row.ActorName, ActorKeyName: row.ActorKeyName,
			BrandID: row.BrandID, TargetType: row.TargetType, TargetID: row.TargetID, IP: ip, Metadata: row.Metadata, CreatedAt: row.CreatedAt})
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"data": out, "next_cursor": next})
	return nil
}
