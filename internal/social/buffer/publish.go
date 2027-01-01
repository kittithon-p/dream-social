package buffer

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/kittithon-p/dream-social/internal/social"
	"github.com/kittithon-p/dream-social/internal/social/adapterkit"
)

// Provider state of an attempt. create_sent_at is the key shared with the other adapters.
const (
	keyPostID       = "post_id"         // Buffer's id of the post
	keyAssetIDs     = "asset_ids"       // one uploaded file per medium, in order; they also identify the post
	keyOrganization = "organization_id" // of the channel
)

// minCreateTime is the least time that has to be left to start createPost: an answer cut off by our own deadline
// leaves a post for a person to check. lookupMargin is kept free after the last lookup.
const (
	minCreateTime = 30 * time.Second
	lookupMargin  = 15 * time.Second
)

// waits between the lookups after createPost. They are few: Buffer's free plan allows 600 requests a day.
var waits = []time.Duration{5 * time.Second, 10 * time.Second, 20 * time.Second, 40 * time.Second, 60 * time.Second}

// Publish implements social.Provider. It looks for the post of an earlier attempt before anything else: createPost is
// never sent again without the decision of a person.
func (p *Provider) Publish(ctx context.Context, cred social.Credential, req social.PublishRequest) (social.PublishResult, error) {
	var none social.PublishResult
	key := cred.AccessToken
	st := adapterkit.NewState(req)
	if id := ownPost(st); id != "" {
		post, found, err := p.post(ctx, key, id)
		if err != nil {
			return none, unknown(err)
		}
		again := st.ResendRequested()
		switch {
		case found && (!again || post.Status != "error"):
			return p.outcome(post)
		case !found && !again:
			return none, adapterkit.Unknown(CodePostMissing, "the post is no longer at Buffer: check Instagram before sending it again")
		}
		// A person sends it again: the post failed at Buffer or was removed there. Its files are not used twice.
		if err := st.ForgetCreate(ctx, keyPostID, keyAssetIDs); err != nil {
			return none, err
		}
	} else if sent, ok := st.CreateSent(); ok {
		matches, err := p.findSent(ctx, key, req, st, sent)
		again := st.ResendRequested()
		switch {
		case err != nil:
			return none, needsPerson("could not look for the post at Buffer: check there before sending it again", err)
		// The id of a searched post is not saved: every later look searches again, and the engine decides each time.
		case len(matches) == 1 && (!again || matches[0].Status != "error"):
			res, err := p.outcome(matches[0])
			res.Searched = true
			return res, err
		case len(matches) > 1 || !again:
			return none, needsPerson("an earlier request may have created the post: check Buffer before sending it again", nil)
		}
		if err := st.ForgetCreate(ctx, keyPostID, keyAssetIDs); err != nil {
			return none, err
		}
	}
	return p.create(ctx, key, st, req)
}

// create checks the channel, uploads the files and asks Buffer to publish now. Nothing before createPost can post
// anything, so a lost answer there is simply tried again.
func (p *Provider) create(ctx context.Context, key string, st *adapterkit.State, req social.PublishRequest) (social.PublishResult, error) {
	var none social.PublishResult
	capability := adapterkit.Capability(req)
	if err := adapterkit.Require(p.key, capability, "image", "video", "carousel", "reels_short", "stories"); err != nil {
		return none, err
	}
	org, err := p.precheck(ctx, key, req.Account.ExternalAccountID)
	if err != nil {
		return none, retryable(err)
	}
	assets, err := p.assets(ctx, key, org, st, req.Media)
	if err != nil {
		return none, retryable(err)
	}
	if deadline, ok := ctx.Deadline(); ok && time.Until(deadline) < minCreateTime {
		return none, adapterkit.Retryable("deadline_near", "not enough time left to publish in this attempt")
	}
	text, _ := createInput(req, capability, assets)["text"].(string)
	search := searchKey(req.Account.ExternalAccountID, assets, text)
	if err := st.Save(ctx, map[string]any{keyOrganization: org, social.StateSearchKey: search}); err != nil {
		return none, err
	}
	if err := st.Creating(ctx, p.cfg.Clock()); err != nil {
		return none, err
	}
	id, err := p.createPost(ctx, key, req, capability, assets)
	if err != nil {
		return none, st.CreateFailed(ctx, err)
	}
	// From here on the post exists at Buffer: whatever goes wrong, the outcome is unknown, never a failure to repeat.
	_ = st.Save(ctx, map[string]any{keyPostID: id}) // on failure the id in hand is used; create_sent_at is saved
	return p.follow(ctx, key, id)
}

// precheck refuses a channel that cannot publish now and returns its organization.
func (p *Provider) precheck(ctx context.Context, key, channelID string) (string, error) {
	var out struct {
		Channel channel `json:"channel"`
		Limits  []struct {
			AtLimit bool `json:"isAtLimit"`
		} `json:"dailyPostingLimits"`
	}
	err := p.query(ctx, key, `query($channel: ChannelInput!, $limits: DailyPostingLimitsInput!) {
		channel(input: $channel) { `+channelFields+` } dailyPostingLimits(input: $limits) { isAtLimit } }`,
		map[string]any{"channel": map[string]any{"id": channelID}, "limits": map[string]any{"channelIds": []string{channelID}}}, &out)
	if err != nil && social.AsError(err).Code == codeNotFound {
		return "", p.usable(channel{})
	}
	if err != nil {
		return "", err
	}
	c := out.Channel
	if e := p.usable(c); e != nil {
		return "", e
	}
	switch {
	case c.personal():
		return "", adapterkit.Permanent(CodeNotAutomatic, "Buffer cannot publish to this channel by itself", nil)
	case c.QueuePaused:
		// The documents do not say whether shareNow ignores the pause; a post that leaves days later is worse.
		return "", adapterkit.Permanent(CodeQueuePaused, "the queue of this channel is paused at Buffer", nil)
	}
	for _, l := range out.Limits {
		if l.AtLimit {
			return "", adapterkit.Permanent(CodeDailyLimit, "the daily posting limit of this channel is used up", nil)
		}
	}
	return c.OrganizationID, nil
}

// createPost sends the one request that publishes. An error other than Unknown proves that nothing was created.
func (p *Provider) createPost(ctx context.Context, key string, req social.PublishRequest, capability string, assets []string) (string, error) {
	res, body, err := p.send(ctx, p.single, key, `mutation($input: CreatePostInput!) { createPost(input: $input) {
		__typename ... on PostActionSuccess { post { id status } } ... on MutationError { message } } }`,
		map[string]any{"input": createInput(req, capability, assets)})
	if err != nil {
		if social.AsError(err).Kind == social.Retryable { // never connected
			return "", err
		}
		return "", needsPerson("Buffer did not answer: check there before sending it again", err)
	}
	var out struct {
		CreatePost *struct {
			Typename string `json:"__typename"`
			Message  string `json:"message"`
			Post     *struct {
				ID string `json:"id"`
			} `json:"post"`
		} `json:"createPost"`
	}
	_ = json.Unmarshal(body.Data, &out)
	if c := out.CreatePost; c != nil && c.Post != nil && c.Post.ID != "" {
		return c.Post.ID, nil // a success may carry errors as well
	}
	// Only this closed list of answers says that nothing was created.
	switch res.Status {
	case http.StatusBadRequest, http.StatusUnauthorized, http.StatusForbidden, http.StatusRequestEntityTooLarge, http.StatusTooManyRequests:
		if e := p.refusal(res, body, key); e != nil {
			return "", e
		}
		return "", rejected(res, social.Redact(body.message(), key))
	case http.StatusOK:
		if c := out.CreatePost; c != nil {
			msg := social.Redact(c.Message, key)
			switch c.Typename {
			case "InvalidInputError", "NotFoundError":
				return "", rejected(res, msg)
			case "LimitReachedError":
				return "", &social.Error{Kind: social.Permanent, Code: CodeLimitReached, Message: "Buffer: " + msg, HTTPStatus: res.Status}
			case "UnauthorizedError":
				return "", &social.Error{Kind: social.AuthExpired, Code: CodeKeyRefused, Message: "Buffer: " + msg, HTTPStatus: res.Status}
			}
		} else if refusedBeforeRunning(body) {
			if e := p.refusal(res, body, key); e != nil {
				return "", e
			}
			return "", rejected(res, social.Redact(body.message(), key))
		}
	}
	e := needsPerson("Buffer gave no clear answer: check there before sending it again", nil)
	e.HTTPStatus = res.Status
	return "", e
}

// refusedBeforeRunning reports GraphQL errors that stop the request before a post is made.
func refusedBeforeRunning(body gqlBody) bool {
	for _, e := range body.Errors {
		switch e.Extensions.Code {
		case "UNAUTHORIZED", "FORBIDDEN", "NOT_FOUND", "RATE_LIMIT_EXCEEDED", "INSUFFICIENT_SCOPE":
		default:
			return false
		}
		if len(e.Path) > 0 && (len(e.Path) != 1 || e.Path[0] != "createPost") {
			return false
		}
	}
	return len(body.Errors) > 0
}

func rejected(res social.Response, msg string) *social.Error {
	return &social.Error{Kind: social.Permanent, Code: CodeRejected, Message: "Buffer refused the post: " + msg, HTTPStatus: res.Status}
}

// createInput publishes at once. The planned time is Dream Social's, never Buffer's schedule.
func createInput(req social.PublishRequest, capability string, assets []string) map[string]any {
	files := make([]map[string]any, len(assets))
	for i, m := range req.Media {
		file := map[string]any{"id": assets[i]}
		if m.Kind == "video" {
			files[i] = map[string]any{"video": file}
			continue
		}
		if m.AltText != "" {
			file["metadata"] = map[string]any{"altText": m.AltText}
		}
		files[i] = map[string]any{"image": file}
	}
	// Buffer wants a single video of the feed as a reel.
	kind, share := "post", true
	switch capability {
	case "video", "reels_short":
		kind = "reel"
		if v, ok := adapterkit.OptBool(req.Options, "share_to_feed"); ok {
			share = v
		}
	case "stories":
		kind, share = "story", false
	}
	in := map[string]any{
		"channelId": req.Account.ExternalAccountID, "schedulingType": "automatic", "mode": "shareNow", "assets": files,
		"metadata": map[string]any{"instagram": map[string]any{"type": kind, "shouldShareToFeed": share}},
	}
	if req.Caption != "" && capability != "stories" {
		in["text"] = req.Caption
	}
	return in
}

// follow asks for the post for a short while after Buffer accepted it.
func (p *Provider) follow(ctx context.Context, key, id string) (social.PublishResult, error) {
	var last *post
	deadline, bounded := ctx.Deadline()
wait:
	for _, d := range waits {
		d = p.cfg.Interval(d)
		if bounded && time.Until(deadline) < d+lookupMargin {
			break
		}
		select {
		case <-ctx.Done():
			break wait
		case <-time.After(d):
		}
		seen, found, err := p.post(ctx, key, id)
		if err == nil && found {
			last = &seen
			if seen.Status != "scheduled" && seen.Status != "sending" {
				break
			}
		}
	}
	if last == nil {
		return social.PublishResult{}, adapterkit.Unknown(codeProcessing, "Buffer accepted the post and has not said yet whether it was published")
	}
	return p.outcome(*last)
}

type post struct {
	ID                 string     `json:"id"`
	Status             string     `json:"status"`
	ChannelID          string     `json:"channelId"`
	SchedulingType     string     `json:"schedulingType"`
	NotificationStatus string     `json:"notificationStatus"`
	ExternalLink       string     `json:"externalLink"`
	Text               string     `json:"text"`
	CreatedAt          time.Time  `json:"createdAt"`
	SentAt             *time.Time `json:"sentAt"`
	Error              *struct {
		Message string `json:"message"`
	} `json:"error"`
	Assets []struct {
		ID string `json:"id"`
	} `json:"assets"`
}

const postFields = `id status channelId schedulingType notificationStatus externalLink sentAt text createdAt error { message } assets { id }`

// published reports that Buffer itself published the post: a reminder, or a person's "marked as published", is not
// proof that the post is online.
func (x post) published() bool {
	return x.Status == "sent" && x.SchedulingType == "automatic" && x.NotificationStatus == ""
}

// post reads one post; found is false when Buffer does not have it.
func (p *Provider) post(ctx context.Context, key, id string) (post, bool, error) {
	var out struct {
		Post *post `json:"post"`
	}
	err := p.query(ctx, key, `query($input: PostInput!) { post(input: $input) { `+postFields+` } }`, map[string]any{"input": map[string]any{"id": id}}, &out)
	switch {
	case err != nil && social.AsError(err).Code == codeNotFound:
		return post{}, false, nil
	case err != nil:
		return post{}, false, err
	case out.Post == nil:
		return post{}, false, nil
	}
	return *out.Post, true, nil
}

// outcome turns the state of a post at Buffer into the result of the attempt.
func (p *Provider) outcome(x post) (social.PublishResult, error) {
	var none social.PublishResult
	switch x.Status {
	case "sent":
		if !x.published() {
			return none, adapterkit.Unknown(CodeReminder, "Buffer only sent a reminder: publish the post from the Buffer app")
		}
		at := p.cfg.Clock()
		if x.SentAt != nil {
			at = *x.SentAt
		}
		return social.PublishResult{ExternalID: x.ID, URL: x.ExternalLink, PublishedAt: at}, nil
	case "error":
		msg := "Buffer could not publish the post"
		if x.Error != nil && x.Error.Message != "" {
			msg = x.Error.Message
		}
		return none, adapterkit.Permanent(CodePostFailed, msg, nil)
	case "draft", "needs_approval":
		// It still goes out once somebody approves it there, so it has not failed.
		return none, adapterkit.Unknown(CodeApproval, "Buffer holds the post: approve or delete it there")
	}
	return none, adapterkit.Unknown(codeProcessing, "Buffer has not finished sending the post")
}

// unknown keeps a failed lookup of an existing post from failing the target or sending it again.
func unknown(err error) error {
	cp := *social.AsError(err)
	cp.Kind = social.Unknown
	return &cp
}

// retryable is for the steps before createPost: nothing was posted, so a lost answer is tried again.
func retryable(err error) error {
	e := social.AsError(err)
	if e.Kind != social.Unknown {
		return e
	}
	cp := *e
	cp.Kind = social.Retryable
	return &cp
}

// needsPerson is an outcome only a person can settle. The web app offers "send again" for this code.
func needsPerson(msg string, err error) *social.Error {
	return &social.Error{Kind: social.Unknown, Code: social.CodeResendNeedsConfirmation, Message: msg, Err: err}
}

// ownPost is the id Buffer gave for our request, unless the engine found that post to belong to another target.
func ownPost(st *adapterkit.State) string {
	id := st.Str(keyPostID)
	if slices.Contains(st.List(social.StateTakenPosts), id) {
		return ""
	}
	return id
}

// searchKey identifies a request by what Buffer keeps of it. Text that Buffer or a person changed gives another key.
func searchKey(channelID string, assets []string, text string) string {
	raw, _ := json.Marshal([]any{channelID, assets, strings.TrimSpace(text)})
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

// clockSkew is how far the creation time of our post at Buffer may be from the time we sent the request.
const clockSkew = 5 * time.Minute

// findSent lists the posts of the channel made around the time of the request and returns those with our channel, our
// files and our text. The files alone do not do: nobody has proved that two uploads never get one asset id.
func (p *Provider) findSent(ctx context.Context, key string, req social.PublishRequest, st *adapterkit.State, sent time.Time) ([]post, error) {
	want := st.Str(social.StateSearchKey)
	if want == "" {
		return nil, adapterkit.Unknown("bad_state", "nothing saved to recognise the post by")
	}
	taken := st.List(social.StateTakenPosts)
	channelID, org := req.Account.ExternalAccountID, st.Str(keyOrganization)
	if org == "" {
		c, err := p.channel(ctx, key, channelID)
		if err != nil {
			return nil, err
		}
		org = c.OrganizationID
	}
	var matches []post
	cursor := ""
	for range 40 {
		var out struct {
			Posts struct {
				Edges []struct {
					Node post `json:"node"`
				} `json:"edges"`
				Page struct {
					Next bool   `json:"hasNextPage"`
					End  string `json:"endCursor"`
				} `json:"pageInfo"`
			} `json:"posts"`
		}
		vars := map[string]any{"first": 50, "input": map[string]any{"organizationId": org, "filter": map[string]any{
			"channelIds": []string{channelID},
			"createdAt":  map[string]any{"start": sent.Add(-clockSkew).UTC().Format(time.RFC3339)},
			"status":     []string{"draft", "needs_approval", "scheduled", "sending", "sent", "error"},
		}}}
		if cursor != "" {
			vars["after"] = cursor
		}
		err := p.query(ctx, key, `query($first: Int, $after: String, $input: PostsInput!) { posts(first: $first, after: $after, input: $input) {
			edges { node { `+postFields+` } } pageInfo { hasNextPage endCursor } } }`, vars, &out)
		if err != nil {
			return nil, err
		}
		for _, e := range out.Posts.Edges {
			got := make([]string, len(e.Node.Assets))
			for i, a := range e.Node.Assets {
				got[i] = a.ID
			}
			if e.Node.ChannelID == channelID && searchKey(channelID, got, e.Node.Text) == want &&
				e.Node.CreatedAt.Sub(sent).Abs() <= clockSkew && !slices.Contains(taken, e.Node.ID) {
				matches = append(matches, e.Node)
			}
		}
		if !out.Posts.Page.Next {
			return matches, nil
		}
		cursor = out.Posts.Page.End
	}
	return nil, adapterkit.Unknown("too_many_posts", "too many posts to look through")
}
