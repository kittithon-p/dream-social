package security

import (
	"context"
	"encoding/base32"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestPasswordHashRoundTrip(t *testing.T) {
	h, err := HashPassword(context.Background(), "correct horse battery staple")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(h, "$argon2id$v=19$m=19456,t=2,p=1$") {
		t.Fatalf("unexpected hash format %s", h)
	}
	if ok, rehash, err := VerifyPassword(context.Background(), h, "correct horse battery staple"); !ok || rehash || err != nil {
		t.Fatalf("verify failed ok=%v rehash=%v err=%v", ok, rehash, err)
	}
	if ok, _, _ := VerifyPassword(context.Background(), h, "wrong"); ok {
		t.Fatal("wrong password accepted")
	}
	if _, _, err := VerifyPassword(context.Background(), "$2a$10$bcrypt", "x"); !errors.Is(err, ErrInvalidHash) {
		t.Fatalf("want ErrInvalidHash, got %v", err)
	}
}

func TestValidatePassword(t *testing.T) {
	if ValidatePassword("short", "") == "" || ValidatePassword("user@example.com", "USER@example.com") == "" {
		t.Fatal("weak password accepted")
	}
	if r := ValidatePassword("รหัสผ่านภาษาไทยยาวพอ", "a@b.co"); r != "" {
		t.Fatalf("thai passphrase rejected: %s", r)
	}
}

func TestKeyringRotationAndAAD(t *testing.T) {
	k1 := make([]byte, 32)
	k2 := make([]byte, 32)
	k2[0] = 1
	old, _ := NewKeyring(map[string][]byte{"v1": k1}, "v1")
	ct, err := old.Encrypt([]byte("EAAB-token"), "social:42")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(ct, "EAAB") || !strings.HasPrefix(ct, "v1:") {
		t.Fatalf("bad ciphertext %s", ct)
	}
	rotated, _ := NewKeyring(map[string][]byte{"v1": k1, "v2": k2}, "v2")
	pt, err := rotated.Decrypt(ct, "social:42")
	if err != nil || string(pt) != "EAAB-token" {
		t.Fatalf("decrypt after rotation: %q %v", pt, err)
	}
	if !rotated.NeedsRotation(ct) {
		t.Fatal("old ciphertext should need rotation")
	}
	if _, err := rotated.Decrypt(ct, "social:43"); !errors.Is(err, ErrDecrypt) {
		t.Fatal("ciphertext moved to another owner must not decrypt")
	}
	tampered := ct[:len(ct)-2] + "AA"
	if _, err := rotated.Decrypt(tampered, "social:42"); !errors.Is(err, ErrDecrypt) {
		t.Fatal("tampered ciphertext must not decrypt")
	}
}

// RFC 6238 Appendix B test vectors (SHA-1, 8 digits) truncated to our 6-digit codes.
func TestTOTPRFC6238Vectors(t *testing.T) {
	secret := base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString([]byte("12345678901234567890"))
	vectors := map[int64]string{59: "287082", 1111111109: "081804", 1111111111: "050471", 1234567890: "005924", 2000000000: "279037"}
	for unix, want := range vectors {
		got, err := TOTPCode(secret, TOTPStep(time.Unix(unix, 0)))
		if err != nil || got != want {
			t.Errorf("t=%d got %s want %s (err %v)", unix, got, want, err)
		}
	}
}

func TestVerifyTOTPSkewAndStep(t *testing.T) {
	secret := NewTOTPSecret()
	now := time.Unix(1_800_000_000, 0)
	prev, _ := TOTPCode(secret, TOTPStep(now)-1)
	step, ok := VerifyTOTP(secret, prev, now)
	if !ok || step != TOTPStep(now)-1 {
		t.Fatalf("previous-step code rejected: ok=%v step=%d", ok, step)
	}
	old, _ := TOTPCode(secret, TOTPStep(now)-3)
	if _, ok := VerifyTOTP(secret, old, now); ok {
		t.Fatal("code from 90s ago accepted")
	}
}

func TestRecoveryCodes(t *testing.T) {
	codes := NewRecoveryCodes(10)
	seen := map[string]bool{}
	for _, c := range codes {
		if len(c) != 9 || c[4] != '-' || seen[c] {
			t.Fatalf("bad code %q", c)
		}
		seen[c] = true
		if NormalizeRecoveryCode(strings.ToLower(strings.ReplaceAll(c, "-", " "))) != c {
			t.Fatalf("normalize failed for %q", c)
		}
	}
}
