package httpx

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
)

func TestClientIPFrom(t *testing.T) {
	trusted := []netip.Prefix{netip.MustParsePrefix("10.0.0.0/8")}
	cases := []struct {
		name, remote, xff, want string
		trusted                 []netip.Prefix
	}{
		{"untrusted peer ignores header", "203.0.113.9:5000", "1.1.1.1", "203.0.113.9", trusted},
		{"no trusted config ignores header", "10.0.0.2:5000", "1.1.1.1", "10.0.0.2", nil},
		{"trusted peer uses rightmost untrusted", "10.0.0.2:5000", "6.6.6.6, 198.51.100.7, 10.0.0.3", "198.51.100.7", trusted},
		{"garbage header falls back to peer", "10.0.0.2:5000", "not-an-ip", "10.0.0.2", trusted},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodGet, "/", nil)
			r.RemoteAddr = c.remote
			r.Header.Set("X-Forwarded-For", c.xff)
			if got := ClientIPFrom(r, c.trusted).String(); got != c.want {
				t.Fatalf("got %s want %s", got, c.want)
			}
		})
	}
}

func TestDecodeJSONRejectsUnknownFieldsAndTrailingData(t *testing.T) {
	var dst struct {
		Name string `json:"name"`
	}
	for body, code := range map[string]string{`{"name":"a","x":1}`: "invalid_json", `{"name":"a"}{}`: "invalid_json", ``: "invalid_json"} {
		r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
		err := DecodeJSON(httptest.NewRecorder(), r, &dst)
		var apiErr *Error
		if !errors.As(err, &apiErr) || apiErr.Code != code {
			t.Fatalf("body %q: got %v", body, err)
		}
	}
}

func TestWriteErrorHidesInternalErrors(t *testing.T) {
	rec := httptest.NewRecorder()
	WriteError(rec, httptest.NewRequest(http.MethodGet, "/", nil), errSecret{})
	if rec.Code != 500 || strings.Contains(rec.Body.String(), "db password") {
		t.Fatalf("got %d %s", rec.Code, rec.Body.String())
	}
	var body struct{ Error Error }
	_ = json.Unmarshal(rec.Body.Bytes(), &body)
	if body.Error.Code != "internal_error" {
		t.Fatalf("code = %s", body.Error.Code)
	}
}

type errSecret struct{}

func (errSecret) Error() string { return "db password=xyz" }
