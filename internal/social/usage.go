package social

import "context"

// Usage is one billable or quota-relevant platform API call an adapter made.
type Usage struct {
	Operation  string // post_create, post_create_with_url, media_upload, read, user_read, delete
	Units      int    // resources billed (reads) or 1
	HTTPStatus int    // 0 when no answer arrived
}

type usageKey struct{}

// WithUsageRecorder makes adapters report their calls made with ctx to record.
func WithUsageRecorder(ctx context.Context, record func(Usage)) context.Context {
	return context.WithValue(ctx, usageKey{}, record)
}

// ReportUsage passes u to the recorder of ctx, if any.
func ReportUsage(ctx context.Context, u Usage) {
	if record, ok := ctx.Value(usageKey{}).(func(Usage)); ok {
		record(u)
	}
}
