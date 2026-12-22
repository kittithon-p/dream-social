package mcpserver

import (
	"context"
	"net/url"
	"strconv"

	"github.com/kittithon-p/dream-social/internal/oauthserver"
	"github.com/kittithon-p/dream-social/internal/rbac"
)

// The analytics tools read internal/analytics through its routes. A null metric means the platform does not report it.

const naNote = "null means not available (the platform does not report it), never zero"

type (
	periodArgs struct {
		wsArgs
		BrandID string `json:"brand_id,omitempty"`
		From    string `json:"from,omitempty" jsonschema:"YYYY-MM-DD, default 29 days before to"`
		To      string `json:"to,omitempty" jsonschema:"YYYY-MM-DD, default today"`
	}
	postNumbersArgs struct {
		wsArgs
		PostID string `json:"post_id"`
	}
	accountNumbersArgs struct {
		periodArgs
		SocialAccountID string `json:"social_account_id,omitempty"`
	}
	topArgs struct {
		periodArgs
		Metric string `json:"metric,omitempty" jsonschema:"impressions, reach, views, likes, comments, shares, saves, link_clicks, video_views, watch_time_ms or engagements (default)"`
		Limit  int    `json:"limit,omitempty"`
	}
	bestArgs struct {
		wsArgs
		BrandID         string `json:"brand_id,omitempty"`
		SocialAccountID string `json:"social_account_id,omitempty"`
		LookbackDays    int    `json:"lookback_days,omitempty" jsonschema:"default 90, at most 365"`
	}
)

func (a periodArgs) query(extra ...string) url.Values {
	return query(append([]string{"brand_id", a.BrandID, "from", a.From, "to", a.To}, extra...)...)
}

// combine fetches several reports into one object.
func (s *Server) combine(ctx context.Context, g *grant, q url.Values, parts map[string]string) (map[string]any, error) {
	out := map[string]any{"note": naNote}
	for name, path := range parts {
		values := url.Values{}
		for k, v := range q {
			values[k] = v
		}
		route, raw, _ := cutQuery(path)
		for k, v := range raw {
			values[k] = v
		}
		res, err := s.get(ctx, g, route, values)
		if err != nil {
			return nil, err
		}
		out[name] = res.Data
	}
	return out, nil
}

func cutQuery(path string) (string, url.Values, error) {
	u, err := url.Parse(path)
	if err != nil {
		return path, nil, err
	}
	return u.Path, u.Query(), nil
}

func (s *Server) registerAnalyticsTools() {
	read := func(name, title, desc string) spec {
		return spec{name: name, title: title, desc: desc + " " + naNote + ".", scope: oauthserver.ScopeRead, perm: rbac.PermAnalyticsRead, readOnly: true}
	}
	register(s, tool[postNumbersArgs]{spec: read("get_post_analytics", "Get post analytics", "Numbers of one published post on each account."),
		run: func(ctx context.Context, g *grant, in postNumbersArgs) (Result, error) {
			id, err := parseID("post_id", in.PostID)
			if err != nil {
				return Result{}, err
			}
			return s.get(ctx, g, "/analytics/posts/"+id.String(), nil)
		}})
	register(s, tool[accountNumbersArgs]{spec: read("get_account_analytics", "Get account analytics", "Daily followers, reach and profile views of accounts."),
		run: func(ctx context.Context, g *grant, in accountNumbersArgs) (Result, error) {
			return s.get(ctx, g, "/analytics/accounts", in.query("social_account_id", in.SocialAccountID))
		}})
	register(s, tool[periodArgs]{spec: read("get_brand_analytics", "Get brand analytics", "Totals of a period, the period before it, and by platform."),
		run: func(ctx context.Context, g *grant, in periodArgs) (Result, error) {
			out, err := s.combine(ctx, g, in.query(), map[string]string{"overview": "/analytics/overview", "by_platform": "/analytics/compare?by=platform"})
			return Result{Data: out}, err
		}})
	register(s, tool[topArgs]{spec: read("get_top_posts", "Get top posts", "Best posts of a period by one metric."),
		run: func(ctx context.Context, g *grant, in topArgs) (Result, error) {
			return s.get(ctx, g, "/analytics/top-posts", in.query("metric", in.Metric, "limit", limit(in.Limit)))
		}})
	register(s, tool[bestArgs]{spec: read("get_best_posting_times", "Get best posting times",
		"Times whose posts did better than the account's usual. A correlation over times already tried; enough_data=false means there are too few posts, so do not guess."),
		run: func(ctx context.Context, g *grant, in bestArgs) (Result, error) {
			days := ""
			if in.LookbackDays > 0 {
				days = strconv.Itoa(in.LookbackDays)
			}
			return s.get(ctx, g, "/analytics/best-times", query("brand_id", in.BrandID, "social_account_id", in.SocialAccountID, "lookback_days", days))
		}})
	register(s, tool[periodArgs]{spec: read("get_performance_report", "Get performance report",
		"Totals, comparisons by platform and campaign, and top posts of a period. Use only these numbers in a summary."),
		run: func(ctx context.Context, g *grant, in periodArgs) (Result, error) {
			out, err := s.combine(ctx, g, in.query(), map[string]string{"overview": "/analytics/overview", "by_platform": "/analytics/compare?by=platform",
				"by_campaign": "/analytics/compare?by=campaign", "top_posts": "/analytics/top-posts?limit=5"})
			if err != nil {
				return Result{}, err
			}
			// The signed-in user downloads files from the dashboard API; no file passes through the model.
			exports := map[string]string{}
			for _, format := range []string{"csv", "xlsx", "pdf"} {
				exports[format] = "/api/v1/workspaces/" + g.WorkspaceID.String() + "/analytics/export?" + in.query("format", format).Encode()
			}
			out["exports"] = exports
			return Result{Data: out}, nil
		}})
	register(s, tool[periodArgs]{spec: read("get_api_costs", "Get API costs", "Recorded social platform API calls and their list-price cost per month. AI costs are not included."),
		run: func(ctx context.Context, g *grant, in periodArgs) (Result, error) {
			return s.get(ctx, g, "/analytics/usage", in.query())
		}})
}
