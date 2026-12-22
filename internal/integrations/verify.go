package integrations

// Inbound webhook signatures. See docs/SECURITY.md section 14.

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strconv"
	"strings"
	"time"
)

const signatureTolerance = 5 * time.Minute

var (
	errBadSignature   = errors.New("integrations: bad webhook signature")
	errStaleSignature = errors.New("integrations: webhook timestamp outside the allowed window")
)

func fresh(now, ts time.Time) bool {
	d := now.Sub(ts)
	return d <= signatureTolerance && d >= -signatureTolerance
}

func matches(secret []byte, sig string, parts ...[]byte) bool {
	mac := hmac.New(sha256.New, secret)
	for _, p := range parts {
		mac.Write(p)
	}
	got, err := hex.DecodeString(sig)
	return err == nil && hmac.Equal(mac.Sum(nil), got)
}

// headerValues are all values of a key: during a change of secret a sender gives one signature per secret.
func headerValues(header, key string) []string {
	var out []string
	for _, part := range strings.Split(header, ",") {
		if k, v, _ := strings.Cut(strings.TrimSpace(part), "="); k == key {
			out = append(out, v)
		}
	}
	return out
}

func headerParts(header string) map[string]string {
	m := map[string]string{}
	for _, part := range strings.Split(header, ",") {
		k, v, _ := strings.Cut(strings.TrimSpace(part), "=")
		m[k] = v
	}
	return m
}

// verifyGhost checks "X-Ghost-Signature: sha256=<hex>, t=<ms>" where the HMAC covers body followed by t.
func verifyGhost(header string, body []byte, secrets [][]byte, now time.Time) error {
	p := headerParts(header)
	ms, err := strconv.ParseInt(p["t"], 10, 64)
	if err != nil || p["sha256"] == "" {
		return errBadSignature
	}
	for _, s := range secrets {
		if len(s) > 0 && matches(s, p["sha256"], body, []byte(p["t"])) {
			if !fresh(now, time.UnixMilli(ms)) {
				return errStaleSignature
			}
			return nil
		}
	}
	return errBadSignature
}

// verifyGeneric checks "X-DS-Signature: t=<seconds>,v1=<hex>" where the HMAC covers t + "." + body.
func verifyGeneric(header string, body []byte, secrets [][]byte, now time.Time) (string, error) {
	p := headerParts(header)
	sec, err := strconv.ParseInt(p["t"], 10, 64)
	signatures := headerValues(header, "v1")
	if err != nil || len(signatures) == 0 || len(signatures) > 4 {
		return "", errBadSignature
	}
	for _, s := range secrets {
		for _, signature := range signatures {
			if len(s) > 0 && matches(s, signature, []byte(p["t"]+"."), body) {
				if !fresh(now, time.Unix(sec, 0)) {
					return "", errStaleSignature
				}
				return p["t"], nil
			}
		}
	}
	return "", errBadSignature
}

// VerifySignature checks an inbound "X-DS-Signature: t=<seconds>,v1=<hex>" header for other modules that receive signed
// webhooks. It returns the signed timestamp, which together with the body identifies the delivery.
func VerifySignature(header string, body, secret []byte, now time.Time) (string, error) {
	return verifyGeneric(header, body, [][]byte{secret}, now)
}
