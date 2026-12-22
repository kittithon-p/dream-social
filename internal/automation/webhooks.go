package automation

// Outgoing webhooks: HTTPS only, signed like the inbound generic format, sent from the outbox.

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/google/uuid"

	"github.com/kittithon-p/dream-social/internal/outbox"
	"github.com/kittithon-p/dream-social/internal/platform/db"
	"github.com/kittithon-p/dream-social/internal/store"
)

// TopicWebhook delivers one outgoing webhook call.
const TopicWebhook = "automation.webhook"

type webhookCall struct {
	WorkspaceID uuid.UUID       `json:"workspace_id"`
	WebhookID   uuid.UUID       `json:"webhook_id"`
	Key         string          `json:"key"` // run id and step: the receiver's idempotency key
	Body        json.RawMessage `json:"body"`
}

func webhookAAD(id uuid.UUID) string { return "webhook:" + id.String() + ":secret" }

// RegisterHandlers adds the outbox handlers of this module.
func (s *Service) RegisterHandlers(m map[string]outbox.Handler) {
	m[TopicWebhook] = s.deliver
	m[TopicRun] = s.handleRun
	m[TopicCancel] = s.handleCancel
	m[TopicFire] = s.handleFire
	m[TopicUpdate] = s.handleUpdatePost
}

func (s *Service) queueWebhook(ctx context.Context, q *store.Queries, a store.Automation, runID uuid.UUID, step int, webhookID uuid.UUID, ev Event, postID *uuid.UUID) error {
	hook, err := q.IntgGetWebhook(ctx, store.IntgGetWebhookParams{WorkspaceID: a.WorkspaceID, ID: webhookID})
	if db.IsNotFound(err) || (err == nil && (!hook.Active || (hook.BrandID != nil && *hook.BrandID != a.BrandID))) {
		return fmt.Errorf("the webhook of this action is not available")
	}
	if err != nil {
		return err
	}
	body, err := json.Marshal(map[string]any{"event": "automation." + ev.Trigger, "automation_id": a.ID, "run_id": runID, "brand_id": a.BrandID,
		"article_id": ev.ArticleID, "post_id": postID})
	if err != nil {
		return err
	}
	_, err = outbox.Enqueue(ctx, q, &a.WorkspaceID, TopicWebhook, webhookCall{WorkspaceID: a.WorkspaceID, WebhookID: hook.ID,
		Key: runID.String() + ":" + strconv.Itoa(step), Body: body}, time.Time{})
	return err
}

func (s *Service) deliver(ctx context.Context, ev store.OutboxEvent) error {
	var call webhookCall
	if err := json.Unmarshal(ev.Payload, &call); err != nil {
		return err
	}
	q := s.q()
	hook, err := q.IntgGetWebhook(ctx, store.IntgGetWebhookParams{WorkspaceID: call.WorkspaceID, ID: call.WebhookID})
	if db.IsNotFound(err) || (err == nil && !hook.Active) {
		return nil
	}
	if err != nil {
		return err
	}
	status, err := q.IntgGetOutboundDeliveryStatus(ctx, store.IntgGetOutboundDeliveryStatusParams{WebhookID: &hook.ID, DedupeKey: call.Key})
	if err == nil && status == "delivered" {
		return nil
	}
	if err != nil && !db.IsNotFound(err) {
		return err
	}
	secret, err := s.Keys.Decrypt(hook.SecretEnc, webhookAAD(hook.ID))
	if err != nil {
		return err
	}
	ts := strconv.FormatInt(s.Now().Unix(), 10)
	mac := hmac.New(sha256.New, secret)
	mac.Write([]byte(ts + "."))
	mac.Write(call.Body)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, hook.Url, bytes.NewReader(call.Body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-DS-Signature", "t="+ts+",v1="+hex.EncodeToString(mac.Sum(nil)))
	req.Header.Set("X-DS-Delivery", call.Key)
	var code *int32
	var failure error
	resp, err := s.Webhooks.Do(req)
	if err != nil {
		failure = fmt.Errorf("automation: webhook not reachable")
	} else {
		_ = resp.Body.Close()
		c := int32(resp.StatusCode) //nolint:gosec // G115: HTTP status
		code = &c
		if resp.StatusCode < 200 || resp.StatusCode > 299 {
			failure = fmt.Errorf("automation: webhook answered HTTP %d", resp.StatusCode)
		}
	}
	state, msg := "delivered", (*string)(nil)
	if failure != nil {
		state = "failed"
		m := failure.Error()
		msg = &m
	}
	sum := sha256.Sum256(call.Body)
	if _, err := q.IntgInsertOutboundDelivery(ctx, store.IntgInsertOutboundDeliveryParams{WorkspaceID: call.WorkspaceID, WebhookID: &hook.ID, Event: "automation",
		DedupeKey: call.Key, PayloadHash: sum[:], Status: state, ResponseStatus: code, Error: msg}); err != nil {
		return err
	}
	if err := q.IntgRecordWebhookResult(ctx, store.IntgRecordWebhookResultParams{Ok: failure == nil, ID: hook.ID}); err != nil {
		return err
	}
	return failure // the outbox retries with backoff
}
