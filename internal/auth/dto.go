package auth

import (
	"time"

	"github.com/google/uuid"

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
	// RecoveryCodesAt is when the recovery codes that count now were made; older ones are void.
	RecoveryCodesAt *time.Time `json:"recovery_codes_at"`
	EmailVerified   bool       `json:"email_verified"`
	HasPassword     bool       `json:"has_password"`
	CreatedAt       time.Time  `json:"created_at"`
}

// ToUserDTO maps a user row.
func ToUserDTO(u store.User) UserDTO {
	return UserDTO{
		ID: u.ID, Email: u.Email, DisplayName: u.DisplayName, Locale: u.Locale, Timezone: u.Timezone, IsSuperAdmin: u.IsSuperAdmin,
		TOTPEnabled: u.TotpEnabledAt != nil, RecoveryCodesAt: u.RecoveryCodesAt, EmailVerified: u.EmailVerifiedAt != nil, HasPassword: u.PasswordHash != nil, CreatedAt: u.CreatedAt,
	}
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
