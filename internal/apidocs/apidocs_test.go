package apidocs

import (
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/kittithon-p/dream-social/api"
	"github.com/kittithon-p/dream-social/internal/locales"
)

const snapshot = "../../api/stable.txt"

// What outsiders rely on cannot change by accident. After a deliberate, compatible change run
// UPDATE_API_SNAPSHOT=1 go test ./internal/apidocs; an incompatible one belongs in /api/v2 (docs/API_POLICY.md).
func TestTheStableAPIDoesNotBreak(t *testing.T) {
	spec, err := Parse(api.OpenAPI)
	if err != nil {
		t.Fatal(err)
	}
	now, err := spec.Contract()
	if err != nil {
		t.Fatal(err)
	}
	if os.Getenv("UPDATE_API_SNAPSHOT") != "" {
		if err := os.WriteFile(snapshot, []byte(strings.Join(now, "\n")+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	raw, err := os.ReadFile(snapshot)
	if err != nil {
		t.Fatal(err)
	}
	before := strings.Split(strings.TrimSpace(string(raw)), "\n")
	for _, line := range before {
		if !slices.Contains(now, line) {
			t.Errorf("gone or changed: %s", line)
		}
	}
	for _, line := range now {
		rest, ok := strings.CutPrefix(line, "require ")
		// A new required value breaks callers of an operation that already existed.
		if ok && !slices.Contains(before, line) && slices.Contains(before, "operation "+strings.Join(strings.Fields(rest)[:2], " ")) {
			t.Errorf("new required value: %s", line)
		}
	}
}

func TestEveryStableOperationIsDescribed(t *testing.T) {
	spec, err := Parse(api.OpenAPI)
	if err != nil {
		t.Fatal(err)
	}
	if len(spec.Operations) < 30 {
		t.Fatalf("only %d stable operations", len(spec.Operations))
	}
	for _, o := range spec.Operations {
		if o.ID == "" || o.Summary == "" || len(o.Responses) == 0 {
			t.Errorf("%s %s lacks an operationId, summary or responses", o.Method, o.Path)
		}
		for _, r := range o.Summary + spec.Description {
			if r >= 0x0E00 && r <= 0x0E7F {
				t.Errorf("%s %s: the reference is written in English", o.Method, o.Path)
				break
			}
		}
	}
}

func TestPageRunsNoScriptAndFollowsTheReader(t *testing.T) {
	for _, l := range locales.All() {
		words := frame(l.Code)
		if words.Heading == "" || words.Intro == "" || words.Scope == "" || words.Parameters == "" || words.Request == "" ||
			words.Responses == "" || words.Required == "" || words.Download == "" {
			t.Errorf("%s: %+v", l.Code, words)
		}
	}
	req := httptest.NewRequest(http.MethodGet, "/api/docs", nil)
	req.Header.Set("Accept-Language", "ar")
	rec := httptest.NewRecorder()
	Page(rec, req)
	body := rec.Body.String()
	if rec.Code != 200 || !strings.Contains(body, `dir="rtl"`) || !strings.Contains(body, "publish-now") {
		t.Fatal(rec.Code, body[:min(len(body), 400)])
	}
	if strings.Contains(body, "<script") || strings.Contains(body, "src=") || strings.Contains(body, `href="http`) {
		t.Error("the page loads or runs something")
	}
	if csp := rec.Header().Get("Content-Security-Policy"); !strings.HasPrefix(csp, "default-src 'none'") {
		t.Error(csp)
	}
}
