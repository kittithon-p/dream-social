package rotate_test

import (
	"bytes"
	"context"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/kittithon-p/dream-social/internal/outbox"
	"github.com/kittithon-p/dream-social/internal/platform/mail"
	"github.com/kittithon-p/dream-social/internal/platform/rotate"
	"github.com/kittithon-p/dream-social/internal/platform/security"
	"github.com/kittithon-p/dream-social/internal/publishing"
	"github.com/kittithon-p/dream-social/internal/store"
	"github.com/kittithon-p/dream-social/internal/testutil/testdb"
)

func ring(t *testing.T, active string, ids ...string) *security.Keyring {
	t.Helper()
	m := map[string][]byte{}
	for _, id := range ids {
		m[id] = bytes.Repeat([]byte(id[1:]), 32)
	}
	k, err := security.NewKeyring(m, active)
	if err != nil {
		t.Fatal(err)
	}
	return k
}

// A column whose name ends in _enc and is not in the list would keep the old key alive without anyone noticing.
func TestEveryEncryptedColumnIsRotated(t *testing.T) {
	pool := testdb.New(t)
	rows, err := pool.Query(context.Background(), "SELECT table_name || '.' || column_name FROM information_schema.columns WHERE table_schema = 'public' AND column_name LIKE '%\\_enc'")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var listed []string
	for _, c := range rotate.Columns {
		listed = append(listed, c.Table+"."+c.Name)
	}
	found := 0
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatal(err)
		}
		found++
		if !slices.Contains(listed, name) {
			t.Errorf("%s is not rotated", name)
		}
	}
	if found != len(listed) {
		t.Errorf("%d encrypted columns in the database, %d listed", found, len(listed))
	}
}

// Encrypted values outside *_enc columns cannot be found in the schema, so every file that encrypts is listed here with
// where its ciphertext ends up. A new one must be looked at.
func TestEveryCallThatEncryptsIsKnown(t *testing.T) {
	known := map[string]string{
		"outbox/outbox.go": "outbox_events payload", "publishing/credentials.go": "social_credentials", "socialaccounts/credentials.go": "social_credentials",
		"socialaccounts/oauth.go": "cookie and short-lived token, not stored", "auth/google.go": "cookie, not stored", "auth/resetkeys.go": "short-lived token, not stored", "auth/handlers_me.go": "users.totp_secret_enc",
		"integrations/api.go": "integrations", "ai/api.go": "ai_providers", "platformapps/appsapi/api.go": "platform_apps", "automation/api.go": "webhooks", "events/api.go": "webhooks", "automation/inbound.go": "automations",
		"mcpserver/call.go": "short-lived confirmation token, not stored", "platform/rotate/rotate.go": "this package", "notify/digest.go": "links in sent e-mails, not stored",
	}
	err := filepath.WalkDir("../..", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
			return err
		}
		f, err := parser.ParseFile(token.NewFileSet(), p, nil, 0)
		if err != nil {
			return err
		}
		ast.Inspect(f, func(n ast.Node) bool {
			if call, ok := n.(*ast.CallExpr); ok {
				if sel, ok := call.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "Encrypt" {
					if name := strings.TrimPrefix(filepath.ToSlash(p), "../../"); known[name] == "" {
						t.Errorf("%s encrypts something: add where it is stored to rotate.Columns and to this list", name)
					}
				}
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestRotate(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	q := store.New(pool)
	old, both := ring(t, "v1", "v1"), ring(t, "v2", "v1", "v2")

	// Written by the real code: a queued e-mail, a TOTP secret, a social credential.
	if err := outbox.EnqueueEmail(ctx, q, old, nil, mail.Message{To: "a@example.com", Subject: "s", Body: "b"}); err != nil {
		t.Fatal(err)
	}
	u, err := q.CreateUser(ctx, store.CreateUserParams{Email: "a@example.com", DisplayName: "A", Locale: "en", Timezone: "UTC"})
	if err != nil {
		t.Fatal(err)
	}
	totp, _ := old.Encrypt([]byte("JBSWY3DPEHPK3PXP"), "user:"+u.ID.String()+":totp")
	if err := q.SetUserTOTPSecret(ctx, store.SetUserTOTPSecretParams{ID: u.ID, TotpSecretEnc: &totp}); err != nil {
		t.Fatal(err)
	}
	account := uuid.New()
	sealed, _ := old.Encrypt([]byte("access"), publishing.CredentialAAD(account))
	if _, err := pool.Exec(ctx, "SET session_replication_role = replica; INSERT INTO social_credentials (workspace_id, social_account_id, auth_type, access_token_enc) VALUES (uuidv7(), '"+account.String()+"', 'oauth2', '"+sealed+"'); SET session_replication_role = origin"); err != nil {
		t.Fatal(err)
	}

	total := func(results []rotate.Result) (rotated, left int) {
		for _, r := range results {
			rotated, left = rotated+r.Rotated, left+r.Left
		}
		return rotated, left
	}
	// Without the old key nothing is touched, and everything is reported.
	res, err := rotate.Run(ctx, pool, ring(t, "v2", "v2"))
	if err != nil {
		t.Fatal(err)
	}
	if rotated, left := total(res); rotated != 0 || left != 3 {
		t.Fatalf("without v1: rotated %d, left %d", rotated, left)
	}
	for i, want := range []int{3, 0} { // the second run has nothing to do
		res, err = rotate.Run(ctx, pool, both)
		if err != nil {
			t.Fatal(err)
		}
		if rotated, left := total(res); rotated != want || left != 0 {
			t.Fatalf("run %d: rotated %d, left %d", i+1, rotated, left)
		}
	}
	// The new key alone reads everything.
	only := ring(t, "v2", "v2")
	var payload []byte
	if err := pool.QueryRow(ctx, "SELECT payload FROM outbox_events WHERE topic = $1", outbox.TopicEmailSend).Scan(&payload); err != nil {
		t.Fatal(err)
	}
	if m, err := outbox.DecodeEmail(only, payload); err != nil || m.To != "a@example.com" {
		t.Fatalf("queued e-mail: %v", err)
	}
	stored, err := q.GetUserByID(ctx, u.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := only.Decrypt(*stored.TotpSecretEnc, "user:"+u.ID.String()+":totp"); err != nil {
		t.Fatal(err)
	}
}
