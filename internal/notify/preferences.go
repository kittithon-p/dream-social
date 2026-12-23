package notify

import (
	"context"
	"net/http"
	"slices"

	"github.com/google/uuid"

	"github.com/kittithon-p/dream-social/internal/audit"
	"github.com/kittithon-p/dream-social/internal/identity"
	"github.com/kittithon-p/dream-social/internal/locales"
	"github.com/kittithon-p/dream-social/internal/platform/db"
	"github.com/kittithon-p/dream-social/internal/platform/httpx"
	"github.com/kittithon-p/dream-social/internal/store"
)

// DefaultDigestHour is the local hour of the daily digest until a person chooses another.
const DefaultDigestHour = 8

// preference is what one person wants for a kind and whether that is their own choice. Locked kinds ignore choices.
func preference(ctx context.Context, q *store.Queries, workspaceID, userID uuid.UUID, kind string) (Preference, bool, error) {
	info, ok := kindByName(kind)
	if !ok {
		info, _ = kindByName(KindAutomation)
	}
	if info.locked {
		return info.def, false, nil
	}
	row, err := q.PrefGet(ctx, store.PrefGetParams{WorkspaceID: workspaceID, UserID: userID, Kind: kind})
	if db.IsNotFound(err) {
		return info.def, false, nil
	}
	return Preference{InApp: row.InApp, Email: row.Email}, err == nil, err
}

// channels are stored with each notification: where it is shown.
func (p Preference) channels() []string {
	out := []string{}
	if p.InApp {
		out = append(out, "in_app")
	}
	if p.Email == EmailDigest {
		out = append(out, "digest")
	}
	return out
}

type kindDTO struct {
	Kind string `json:"kind"`
	Preference
	Locked  bool       `json:"locked"`
	Default Preference `json:"default"`
}

type digestDTO struct {
	Enabled  bool   `json:"enabled"`
	Hour     int    `json:"hour"`
	Timezone string `json:"timezone"`
	Locale   string `json:"locale"`
}

type preferencesDTO struct {
	EmailEnabled bool      `json:"email_enabled"`
	Kinds        []kindDTO `json:"kinds"`
	Digest       digestDTO `json:"digest"`
}

func (n *Notifier) preferences(ctx context.Context, q *store.Queries, workspaceID uuid.UUID) (preferencesDTO, error) {
	p := identity.PrincipalFrom(ctx)
	out := preferencesDTO{EmailEnabled: n.EmailCritical && n.Keys != nil, Digest: digestDTO{Enabled: true, Hour: DefaultDigestHour, Timezone: p.Timezone, Locale: locales.Normalize(p.Locale)}}
	rows, err := q.PrefList(ctx, store.PrefListParams{WorkspaceID: workspaceID, UserID: p.UserID})
	if err != nil {
		return out, err
	}
	own := map[string]Preference{}
	for _, r := range rows {
		own[r.Kind] = Preference{r.InApp, r.Email}
	}
	for _, k := range kinds {
		d := kindDTO{Kind: k.name, Preference: k.def, Locked: k.locked, Default: k.def}
		if v, ok := own[k.name]; ok && !k.locked {
			d.Preference = v
		}
		out.Kinds = append(out.Kinds, d)
	}
	s, err := q.DigestSettingsGet(ctx, store.DigestSettingsGetParams{WorkspaceID: workspaceID, UserID: p.UserID})
	if db.IsNotFound(err) {
		return out, nil
	}
	out.Digest.Enabled, out.Digest.Hour = s.Enabled, int(s.Hour)
	return out, err
}

func (n *Notifier) handlePreferences(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	out, err := n.preferences(ctx, store.New(n.Pool), identity.AccessFrom(ctx).WorkspaceID)
	if err != nil {
		return err
	}
	httpx.Data(w, http.StatusOK, out)
	return nil
}

type preferencesRequest struct {
	Kinds []struct {
		Kind  string `json:"kind"`
		InApp bool   `json:"in_app"`
		Email string `json:"email"`
	} `json:"kinds"`
	Digest *struct {
		Enabled *bool `json:"enabled"`
		Hour    *int  `json:"hour"`
	} `json:"digest"`
}

func (n *Notifier) handleSetPreferences(w http.ResponseWriter, r *http.Request) error {
	var req preferencesRequest
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		return err
	}
	v := httpx.Validation{}
	locked := false
	for _, k := range req.Kinds {
		info, ok := kindByName(k.Kind)
		v.Check(ok, "kinds", "unknown kind "+k.Kind)
		v.Check(slices.Contains([]string{EmailNow, EmailDigest, EmailOff}, k.Email), "kinds", "email must be now, digest or off")
		locked = locked || (info.locked && (!k.InApp || k.Email != EmailNow))
	}
	if d := req.Digest; d != nil && d.Hour != nil {
		v.Check(*d.Hour >= 0 && *d.Hour <= 23, "digest.hour", "must be 0-23")
	}
	if err := v.Err(); err != nil {
		return err
	}
	if locked {
		return httpx.Coded(http.StatusUnprocessableEntity, "preference_locked", nil)
	}
	ctx := r.Context()
	a := identity.AccessFrom(ctx)
	p := identity.PrincipalFrom(ctx)
	var out preferencesDTO
	err := db.InTx(ctx, n.Pool, func(q *store.Queries) error {
		for _, k := range req.Kinds {
			if info, _ := kindByName(k.Kind); info.locked {
				continue
			}
			if err := q.PrefSet(ctx, store.PrefSetParams{WorkspaceID: a.WorkspaceID, UserID: p.UserID, Kind: k.Kind, InApp: k.InApp, Email: k.Email}); err != nil {
				return err
			}
		}
		if d := req.Digest; d != nil {
			cur, err := n.preferences(ctx, q, a.WorkspaceID)
			if err != nil {
				return err
			}
			if d.Enabled != nil {
				cur.Digest.Enabled = *d.Enabled
			}
			if d.Hour != nil {
				cur.Digest.Hour = *d.Hour
			}
			if err := q.DigestSettingsSet(ctx, store.DigestSettingsSetParams{WorkspaceID: a.WorkspaceID, UserID: p.UserID, Enabled: cur.Digest.Enabled, Hour: int16(cur.Digest.Hour)}); err != nil { //nolint:gosec // G115: validated 0-23
				return err
			}
		}
		var err error
		if out, err = n.preferences(ctx, q, a.WorkspaceID); err != nil {
			return err
		}
		return audit.Record(ctx, q, r.UserAgent(), audit.Entry{WorkspaceID: &a.WorkspaceID, Action: "notification.preferences", TargetType: "user", TargetID: p.UserID.String()})
	})
	if err != nil {
		return err
	}
	httpx.Data(w, http.StatusOK, out)
	return nil
}
