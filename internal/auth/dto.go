package auth

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/kittithon-p/dream-social/internal/store"
)

// UserDTO is the public view of a user; it never exposes hashes or secrets.
type UserDTO struct {
	ID           uuid.UUID `json:"id"`
	Email        string    `json:"email"`
	DisplayName  string    `json:"display_name"`
	Locale       string    `json:"locale"`
	Timezone     string    `json:"timezone"`
	IsSuperAdmin bool      `json:"is_super_admin"`
	TOTPEnabled  bool      `json:"totp_enabled"`
	// RecoveryCodesAt is when the recovery codes that count now were made; older ones are void. Null when none is left.
	RecoveryCodesAt *time.Time `json:"recovery_codes_at"`
	EmailVerified   bool       `json:"email_verified"`
	HasPassword     bool       `json:"has_password"`
	CreatedAt       time.Time  `json:"created_at"`
}

// userDTO maps a user row and says which recovery codes count.
func userDTO(ctx context.Context, q *store.Queries, u store.User) (UserDTO, error) {
	out := UserDTO{
		ID: u.ID, Email: u.Email, DisplayName: u.DisplayName, Locale: u.Locale, Timezone: u.Timezone, IsSuperAdmin: u.IsSuperAdmin,
		TOTPEnabled: u.TotpEnabledAt != nil, EmailVerified: u.EmailVerifiedAt != nil, HasPassword: u.PasswordHash != nil, CreatedAt: u.CreatedAt,
	}
	if !out.TOTPEnabled {
		return out, nil
	}
	var err error
	out.RecoveryCodesAt, err = recoveryCodesAt(ctx, q, u.ID)
	return out, err
}

func recoveryCodesAt(ctx context.Context, q *store.Queries, userID uuid.UUID) (*time.Time, error) {
	at, err := q.RecoveryCodesMadeAt(ctx, userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &at, nil
}

// SessionDTO describes one active device session.
type SessionDTO struct {
	ID         uuid.UUID `json:"id"`
	AuthMethod string    `json:"auth_method"`
	UserAgent  string    `json:"user_agent"`
	IP         string    `json:"ip"`
	CreatedAt  time.Time `json:"created_at"`
	LastSeenAt time.Time `json:"last_seen_at"`
	ExpiresAt  time.Time `json:"expires_at"`
	Current    bool      `json:"current"`
}

func toSessionDTO(s store.Session, current uuid.UUID) SessionDTO {
	ip := ""
	if s.Ip != nil {
		ip = s.Ip.String()
	}
	return SessionDTO{ID: s.ID, AuthMethod: s.AuthMethod, UserAgent: s.UserAgent, IP: ip, CreatedAt: s.CreatedAt, LastSeenAt: s.LastSeenAt, ExpiresAt: s.ExpiresAt, Current: s.ID == current}
}
