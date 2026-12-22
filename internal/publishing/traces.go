package publishing

import (
	"errors"

	"github.com/kittithon-p/dream-social/internal/platform/tracing"
	"github.com/kittithon-p/dream-social/internal/social"
	"github.com/kittithon-p/dream-social/internal/store"
)

func jobAttrs(j store.PublishingJob) []tracing.Attr {
	return []tracing.Attr{tracing.JobID(j.ID), tracing.TargetID(j.PostTargetID), tracing.WorkspaceID(j.WorkspaceID), tracing.Kind(j.Kind)}
}

// failStep marks a provider call that failed with our classification of the error, never with its text.
func failStep(span tracing.Span, err error) {
	if err == nil {
		return
	}
	var se *social.Error
	if errors.As(err, &se) {
		span.Set(tracing.Outcome(string(se.Kind)), tracing.ErrorCode(se.Code))
	}
	span.Fail(err)
}
