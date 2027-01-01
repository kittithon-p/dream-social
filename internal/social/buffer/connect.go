package buffer

import (
	"context"
	"net/http"
	"slices"

	"github.com/kittithon-p/dream-social/internal/social"
)

// Permissions a personal API key needs (chosen when the key is made at Buffer).
const (
	scopeAccountRead = "account:read"
	scopePostsRead   = "posts:read"
	scopePostsWrite  = "posts:write"
	scopeAssetsRead  = "assets:read"
	scopeAssetsWrite = "assets:write"
)

// noID is an id nothing can have; the permission checks name it so that they can never create or change anything.
const noID = "000000000000000000000000"

// scopeError says which permissions the key lacks.
type scopeError struct {
	missing []string
	err     *social.Error
}

func (e *scopeError) Error() string           { return e.err.Error() }
func (e *scopeError) Unwrap() error           { return e.err }
func (e *scopeError) MissingScopes() []string { return e.missing }

// Connect reads the channels the key can publish to, after checking that the key has the permissions publishing needs.
//
// Buffer names no query for the permissions of a key. Each one is tried with a request that cannot create anything,
// and only a clear "insufficient scope" refuses the key: the documents do not say in which order Buffer checks a
// request, and this has not been tried with a real key. A permission that slips through is reported by the first
// post that needs it.
func (p *Provider) Connect(ctx context.Context, apiKey string) (social.Credential, []social.AccountInfo, error) {
	var (
		cred     = social.Credential{AccessToken: apiKey}
		missing  []string
		accounts []social.AccountInfo
		org      = noID
	)
	lacks := func(err error, scope string) bool {
		if err == nil || social.AsError(err).Code != CodeKeyScope {
			return false
		}
		if !slices.Contains(missing, scope) {
			missing = append(missing, scope)
		}
		return true
	}

	var account struct {
		Account struct {
			Organizations []struct {
				ID string `json:"id"`
			} `json:"organizations"`
		} `json:"account"`
	}
	err := p.query(ctx, apiKey, `query { account { organizations { id } } }`, nil, &account)
	if err != nil && !lacks(err, scopeAccountRead) {
		return cred, nil, err
	}
	for i, o := range account.Account.Organizations {
		if i == 0 {
			org = o.ID
		}
		var out struct {
			Channels []channel `json:"channels"`
		}
		err := p.query(ctx, apiKey, `query($input: ChannelsInput!) { channels(input: $input) { `+channelFields+` } }`,
			map[string]any{"input": map[string]any{"organizationId": o.ID}}, &out)
		if err != nil && !lacks(err, scopeAccountRead) {
			return cred, nil, err
		}
		for _, c := range out.Channels {
			if c.Service != p.net.service {
				continue
			}
			info := p.info(c)
			// A personal Instagram profile can only be sent a reminder: it is shown, so that the person learns why.
			if c.personal() {
				info.Unavailable = CodePersonalProfile
			}
			accounts = append(accounts, info)
		}
	}

	probe := func(client *http.Client, scope, doc string, vars map[string]any) {
		res, body, err := p.send(ctx, client, apiKey, doc, vars)
		if err != nil {
			return
		}
		if e := p.refusal(res, body, apiKey); e != nil {
			lacks(e, scope)
		}
	}
	probe(p.api, scopePostsRead, `query($input: PostsInput!) { posts(first: 1, input: $input) { edges { node { id } } } }`,
		map[string]any{"input": map[string]any{"organizationId": org}})
	probe(p.api, scopeAssetsRead, `query($input: AssetsInput!) { assets(input: $input) { edges { node { id } } } }`,
		map[string]any{"input": map[string]any{"organizationId": org, "ids": []string{noID}}})
	// A draft for a channel that cannot exist.
	probe(p.single, scopePostsWrite, `mutation($input: CreatePostInput!) { createPost(input: $input) { __typename } }`,
		map[string]any{"input": map[string]any{"channelId": noID, "schedulingType": "automatic", "mode": "addToQueue", "saveToDraft": true, "text": "permission check", "assets": []any{}}})
	// An upload without the required file name and organization, and without a byte of a file.
	hdr := http.Header{}
	hdr.Set("Upload-Length", "1")
	_, err = p.tus(ctx, apiKey, http.MethodPost, p.cfg.Host(uploadURL)+"/uploads", hdr, nil, 0)
	lacks(err, scopeAssetsWrite)

	if len(missing) > 0 {
		return cred, nil, &scopeError{missing: missing, err: &social.Error{Kind: social.AuthExpired, Code: CodeKeyScope, Message: "the Buffer API key lacks a permission"}}
	}
	return cred, accounts, nil
}
