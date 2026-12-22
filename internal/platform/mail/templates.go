package mail

import (
	"log/slog"
	"strings"
	"time"

	"github.com/kittithon-p/dream-social/internal/branding"
	"github.com/kittithon-p/dream-social/internal/locales"
)

// render writes one e-mail from the catalogues in the recipient's language. Line breaks are removed from the values
// used in the subject, which is a header.
func render(locale, subjectKey, bodyKey string, params map[string]any, zone string) (subject, body string) {
	clean := make(map[string]any, len(params))
	for k, v := range params {
		if s, ok := v.(string); ok {
			v = strings.NewReplacer("\r", " ", "\n", " ").Replace(s)
		}
		clean[k] = v
	}
	subject, ok := locales.T(locale, subjectKey, clean, zone)
	if !ok || subject == "" {
		slog.Error("mail: subject does not render", "key", subjectKey)
		subject = branding.Name()
	}
	// Links and names are kept as they are in the body.
	body, ok = locales.T(locale, bodyKey, params, zone)
	if !ok || body == "" {
		slog.Error("mail: body does not render", "key", bodyKey)
		body = subject
		if link, has := params["link"].(string); has {
			body += "\n\n" + link // an e-mail without its link would be useless
		}
	}
	return subject, body
}

// PasswordReset renders the password-reset e-mail in the user's language.
func PasswordReset(locale, name, link string, ttl time.Duration) (subject, body string) {
	return render(locale, "mail.password_reset.subject", "mail.password_reset.body",
		map[string]any{"name": plainName(name), "link": link, "minutes": int(ttl.Minutes())}, "")
}

// Invitation renders a workspace invitation.
// Signup renders the confirmation link of a self-service sign-up. It holds nothing the person asking typed.
func Signup(locale, link string, ttl time.Duration) (subject, body string) {
	return render(locale, "mail.signup.subject", "mail.signup.body", map[string]any{"link": link, "hours": int(ttl.Hours())}, "")
}

// SignupExists tells the owner of an address that someone signed up with it although it already has an account.
func SignupExists(locale, loginLink, resetLink string) (subject, body string) {
	return render(locale, "mail.signup_exists.subject", "mail.signup_exists.body", map[string]any{"link": loginLink, "reset": resetLink}, "")
}

// Invitation renders a workspace invitation.
func Invitation(locale, inviter, workspace, role, link string, ttl time.Duration) (subject, body string) {
	// The names are chosen by the sender of the invitation and reach an address of their choosing.
	inviter, workspace, role = plainName(inviter), plainName(workspace), plainName(role)
	return render(locale, "mail.invitation.subject", "mail.invitation.body",
		map[string]any{"inviter": inviter, "workspace": workspace, "role": role, "link": link, "days": int(ttl.Hours() / 24)}, "")
}

// SecurityNotice renders a short security notification; event is a catalogue key suffix such as "password_changed".
func SecurityNotice(locale, name, event string, at time.Time, tz *time.Location) (subject, body string) {
	what, ok := locales.T(locale, "security."+event, nil, "")
	if !ok {
		slog.Error("mail: unknown security event", "event", event)
		what = event
	}
	return render(locale, "mail.security.subject", "mail.security.body", map[string]any{"name": plainName(name), "event": what, "at": at}, tz.String())
}
