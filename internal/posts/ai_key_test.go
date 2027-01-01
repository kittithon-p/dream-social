package posts_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/kittithon-p/dream-social/internal/approval"
	"github.com/kittithon-p/dream-social/internal/posts/apitest"
)

// viaKey sets What the brand does with what a program sends with an ordinary API key.
func (pe *postEnv) viaKey(brand uuid.UUID, value string) {
	pe.T.Helper()
	if _, err := pe.Pool.Exec(context.Background(), "UPDATE brands SET approval_policy = approval_policy || jsonb_build_object('via_api_key', $2::text) WHERE id = $1", brand, value); err != nil {
		pe.T.Fatal(err)
	}
}

type aiCase struct {
	pe   *postEnv
	o    apitest.Owner
	body map[string]any
	// ai is a key of an AI agent, key an ordinary key that may do everything, writer one that may not publish.
	ai, key, writer *apitest.Client
}

func newAICase(t *testing.T, policy map[string]any) aiCase {
	pe := newPostEnv(t)
	o := pe.NewOwner("owner@example.com", policy)
	acct := pe.account(o.WS, o.BrandA, "mock", "Mock")
	draft := []string{"posts.read", "posts.draft", "posts.schedule"}
	all := append([]string{"posts.publish", "posts.approve"}, draft...)
	return aiCase{pe: pe, o: o, body: map[string]any{"brand_id": o.BrandA, "caption": "Open house", "targets": []map[string]any{{"social_account_id": acct}}},
		ai: pe.AsKey(o.WS, o.UserID, draft, true), key: pe.AsKey(o.WS, o.UserID, all, false), writer: pe.AsKey(o.WS, o.UserID, draft, false)}
}

func (a aiCase) write() createResp { return a.pe.create(a.ai, a.o.WS, a.body) }

func (a aiCase) path(p createResp, rest string) string { return postPath(a.o.WS, p.Post.ID, rest) }

func (a aiCase) submit(c *apitest.Client, p createResp) approval.SubmitResponse {
	a.pe.T.Helper()
	return a.send(c, p, named(p.Version.ID))
}

// send submits with the given request, which may name no version.
func (a aiCase) send(c *apitest.Client, p createResp, body any) approval.SubmitResponse {
	a.pe.T.Helper()
	return apitest.Data[approval.SubmitResponse](c.Do("POST", a.path(p, "/submit"), body).Expect(200))
}

func (a aiCase) wantStatus(p createResp, want string) {
	a.pe.T.Helper()
	if got, _ := a.pe.status(p.Post.ID); got != want {
		a.pe.T.Errorf("status = %s, want %s", got, want)
	}
}

func queued(version uuid.UUID) map[string]any {
	return map[string]any{"mode": "queue", "version_id": version}
}

func named(version uuid.UUID) map[string]any { return map[string]any{"version_id": version} }

func (a aiCase) bulk(c *apitest.Client, p createResp) (ok bool, code string) {
	a.pe.T.Helper()
	got := apitest.Data[struct {
		Results []struct {
			OK   bool   `json:"ok"`
			Code string `json:"code"`
		} `json:"results"`
	}](c.Do("POST", apitest.WS(a.o.WS, "/posts/bulk/schedule"), map[string]any{"post_ids": []uuid.UUID{p.Post.ID}, "mode": "queue",
		"versions": map[string]any{p.Post.ID.String(): p.Version.ID}}).Expect(200))
	return got.Results[0].OK, got.Results[0].Code
}

var policies = map[string]map[string]any{
	"manual":     {"mode": "manual", "levels": 2, "require_different_approver": true},
	"risk_based": {"mode": "risk_based", "levels": 1},
	"automatic":  {"mode": "automatic", "levels": 0},
}

// A brand where nobody has chosen approves at once: an ordinary key handles an AI's text like a person's, in every mode.
// What the key may not do it still may not, and the record goes on saying that an AI wrote the text.
func TestAITextThroughAnOrdinaryKeyGoesOutAtOnce(t *testing.T) {
	for name, policy := range policies {
		t.Run(name, func(t *testing.T) {
			a := newAICase(t, policy)
			p := a.write()
			a.key.Do("POST", a.path(p, "/publish-now"), named(p.Version.ID)).Expect(200)
			p = a.write()
			a.key.Do("POST", a.path(p, "/schedule"), queued(p.Version.ID)).Expect(200)
			if ok, code := a.bulk(a.key, a.write()); !ok {
				t.Errorf("bulk: %s", code)
			}
			p = a.write()
			if got := a.submit(a.key, p); !got.AutoApproved {
				t.Fatalf("submitted = %+v", got)
			}
			a.wantStatus(p, "APPROVED")
			hist := a.pe.approvals(a.o.C, a.o.WS, p.Post.ID).History
			if len(hist) != 2 || hist[0].ActorType != "api_key" || hist[1].Action != "auto_approved" || hist[1].ActorType != "system" || hist[1].ActorUserID != nil {
				t.Errorf("history = %+v", hist)
			}
			if a.pe.scan("SELECT count(*) FROM posts p JOIN api_keys k ON k.id = p.created_by_api_key_id WHERE p.id = $1 AND k.is_ai_agent", p.Post.ID) != 1 {
				t.Error("the post no longer says that an AI wrote it")
			}
			// Keys of AI agents keep their rules.
			p = a.write()
			a.ai.Do("POST", a.path(p, "/publish-now"), named(p.Version.ID)).ExpectErr(403, "forbidden")
			if got := a.submit(a.ai, p); got.AutoApproved {
				t.Error("an AI agent approved its own text")
			}
			// A key that may not publish follows the mode of the brand, like with a person's text.
			p = a.write()
			a.writer.Do("POST", a.path(p, "/publish-now"), named(p.Version.ID)).ExpectErr(403, "forbidden")
			own := a.pe.create(a.writer, a.o.WS, a.body)
			if ai, person := a.submit(a.writer, p), a.submit(a.writer, own); ai.AutoApproved != person.AutoApproved || ai.AutoApproved != (name != "manual") {
				t.Errorf("without posts.publish: AI's text approved = %v, own text = %v", ai.AutoApproved, person.AutoApproved)
			}
		})
	}
}

// Where the brand waits for a person, nothing an ordinary key does releases a post, whoever wrote its text: not
// publishing it directly, not submitting or approving it, not editing, copying or sending it again. Once a person has
// approved a version, the key handles that version as before.
func TestWhatAKeySendsWaitsForAPerson(t *testing.T) {
	writers := map[string]func(a aiCase) createResp{
		"an AI's text":    func(a aiCase) createResp { return a.write() },
		"the key's text":  func(a aiCase) createResp { return a.pe.create(a.key, a.o.WS, a.body) },
		"a person's text": func(a aiCase) createResp { return a.pe.create(a.o.C, a.o.WS, a.body) },
	}
	for name, policy := range policies {
		for who, write := range writers {
			t.Run(name+", "+who, func(t *testing.T) {
				a := newAICase(t, policy)
				a.pe.viaKey(a.o.BrandA, "wait")
				// Not even where the brand lets AI approve its own work.
				if _, err := a.pe.Pool.Exec(context.Background(), "UPDATE brands SET approval_policy = approval_policy || '{\"allow_ai_self_approval\": true}' WHERE id = $1", a.o.BrandA); err != nil {
					t.Fatal(err)
				}
				refused := func(p createResp) {
					t.Helper()
					a.key.Do("POST", a.path(p, "/publish-now"), named(p.Version.ID)).ExpectErr(409, "approval_required")
					a.key.Do("POST", a.path(p, "/schedule"), queued(p.Version.ID)).ExpectErr(409, "approval_required")
					a.key.Do("POST", a.path(p, "/schedule"), map[string]any{"mode": "at", "at": time.Now().Add(48 * time.Hour).Format(time.RFC3339), "version_id": p.Version.ID}).ExpectErr(409, "approval_required")
					if ok, code := a.bulk(a.key, p); ok || code != "approval_required" {
						t.Errorf("bulk: %v %s", ok, code)
					}
				}
				waits := func(c *apitest.Client, p createResp) {
					t.Helper()
					if got := a.submit(c, p); got.AutoApproved || got.Request.LevelsRequired < 1 {
						t.Fatalf("submitted = %+v", got)
					}
					a.wantStatus(p, "PENDING_REVIEW")
					a.key.Do("POST", a.path(p, "/approve"), nil).ExpectErr(403, "person_approval_required")
					a.wantStatus(p, "PENDING_REVIEW")
					refused(p)
				}
				p := write(a)
				refused(p)
				waits(a.key, p)
				waits(a.writer, write(a))

				// A person rejects, and the key sends it again.
				p = write(a)
				waits(a.key, p)
				a.o.C.Do("POST", a.path(p, "/reject"), map[string]any{"comment": "no"}).Expect(200)
				refused(p)
				waits(a.key, p)

				// A copy is held like its original.
				dup := apitest.Data[createResp](a.key.Do("POST", a.path(write(a), "/duplicate"), nil).Expect(201))
				refused(dup)
				waits(a.key, dup)

				// Approved by people: the key schedules that version, and what it edits then waits again.
				p = write(a)
				waits(a.key, p)
				// (The submission of a key counts as its owner's, who may not approve it where somebody else has to.)
				first, _ := a.pe.member(a.o, apitest.RoleReviewer)
				first.Do("POST", a.path(p, "/approve"), nil).Expect(200)
				if name == "manual" {
					a.key.Do("POST", a.path(p, "/approve"), nil).ExpectErr(403, "person_approval_required") // the second level of two
					second, _ := a.pe.member(a.o, apitest.RoleReviewer)
					second.Do("POST", a.path(p, "/approve"), nil).Expect(200)
				}
				a.wantStatus(p, "APPROVED")
				a.key.Do("POST", a.path(p, "/schedule"), queued(p.Version.ID)).Expect(200)
				up := apitest.Data[updateResp](a.key.Do("PATCH", a.path(p, ""), map[string]any{"caption": "Changed by the program"}).Expect(200))
				a.wantStatus(p, "PENDING_REVIEW")
				refused(up.createResp)

				// A person in the web app goes on as before.
				mine := a.pe.create(a.o.C, a.o.WS, a.body)
				a.o.C.Do("POST", a.path(mine, "/publish-now"), named(mine.Version.ID)).Expect(200)
				mine = a.pe.create(a.o.C, a.o.WS, a.body)
				if got := a.submit(a.o.C, mine); got.AutoApproved != (name != "manual") {
					t.Errorf("a person submits: %+v", got)
				}
				// A key does not approve what a person sent either.
				if name == "manual" {
					a.key.Do("POST", a.path(mine, "/approve"), nil).ExpectErr(403, "person_approval_required")
				}
			})
		}
	}
}

// Approving at once is the answer to a submit request that says what it submits, and to nothing else: not to a request that
// names neither version nor content, and not to the submission an edit sends by itself.
func TestOnlyASubmitThatNamesWhatItSendsIsApprovedAtOnce(t *testing.T) {
	for name, policy := range policies {
		t.Run(name, func(t *testing.T) {
			a := newAICase(t, policy)
			byMode := name != "manual" // a low risk needs nobody under risk_based either
			p := a.write()
			if got := a.send(a.key, p, nil); got.AutoApproved != byMode {
				t.Errorf("no version named: %+v", got)
			}
			p = a.write()
			if got := a.send(a.key, p, map[string]any{"content_hash": p.Version.ContentHash}); !got.AutoApproved {
				t.Errorf("content named: %+v", got)
			}
			// A person's text of the same key follows the mode.
			own := a.pe.create(a.key, a.o.WS, a.body)
			if got := a.submit(a.key, own); got.AutoApproved != byMode {
				t.Errorf("the key's own text: %+v", got)
			}
			if byMode {
				return
			}
			// A reviewer has it: an edit by the key does not take it away.
			p = a.write()
			a.submit(a.writer, p)
			up := apitest.Data[updateResp](a.key.Do("PATCH", a.path(p, ""), map[string]any{"caption": "Changed by the program"}).Expect(200))
			a.wantStatus(up.createResp, "PENDING_REVIEW")
		})
	}
}

// What counts is the choice the brand has when something is done, not the one it had when the approval was asked for.
func TestChangingWhatHappensToAITextThroughAKey(t *testing.T) {
	a := newAICase(t, map[string]any{"mode": "manual", "levels": 1})
	opened := a.write()
	a.submit(a.writer, opened) // while the brand approves at once
	own := a.pe.create(a.o.C, a.o.WS, a.body)
	a.submit(a.o.C, own)
	approved, scheduled := a.write(), a.write()
	a.submit(a.key, approved)
	a.key.Do("POST", a.path(scheduled, "/schedule"), queued(scheduled.Version.ID)).Expect(200)

	a.pe.viaKey(a.o.BrandA, "wait")
	a.key.Do("POST", a.path(opened, "/approve"), nil).ExpectErr(403, "person_approval_required")
	a.key.Do("POST", a.path(own, "/approve"), nil).ExpectErr(403, "person_approval_required")
	a.key.Do("POST", a.path(opened, "/publish-now"), named(opened.Version.ID)).ExpectErr(409, "approval_required")
	// What was approved or scheduled before stays.
	a.wantStatus(approved, "APPROVED")
	a.wantStatus(scheduled, "SCHEDULED")
	a.key.Do("POST", a.path(approved, "/schedule"), queued(approved.Version.ID)).Expect(200)
	waiting := a.write()
	a.submit(a.key, waiting)

	a.pe.viaKey(a.o.BrandA, "approve")
	a.wantStatus(waiting, "PENDING_REVIEW") // nothing is released by the switch itself
	a.key.Do("POST", a.path(waiting, "/approve"), nil).Expect(200)
	a.key.Do("POST", a.path(opened, "/approve"), nil).Expect(200)
	a.wantStatus(opened, "APPROVED")
	a.key.Do("POST", a.path(own, "/approve"), nil).Expect(200)
	a.wantStatus(own, "APPROVED")
}
