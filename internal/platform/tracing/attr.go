package tracing

import (
	"regexp"

	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"
)

// Attr is something a span may carry. The constructors below are the allow-list: there is no way to attach free text,
// so post texts, names, addresses, tokens and URLs cannot leave the server in a trace.
type Attr struct{ kv attribute.KeyValue }

// Other replaces a value that does not have the shape of a code.
const Other = "other"

var codeShape = regexp.MustCompile(`^[a-z0-9_]{1,64}$`)
var nameShape = regexp.MustCompile(`^[a-z0-9_.]{1,64}$`)

// Code returns s when it looks like one of our codes and Other when it does not: adapters may pass a platform's own
// words through.
func Code(s string) string {
	if codeShape.MatchString(s) {
		return s
	}
	return Other
}

func name(key, s string) Attr {
	if !nameShape.MatchString(s) {
		s = Other
	}
	return Attr{attribute.String(key, s)}
}

func id(key string, v uuid.UUID) Attr { return Attr{attribute.String(key, v.String())} }

// Identifiers are random UUIDs.
func WorkspaceID(v uuid.UUID) Attr { return id("dreamsocial.workspace_id", v) }
func PostID(v uuid.UUID) Attr      { return id("dreamsocial.post_id", v) }
func TargetID(v uuid.UUID) Attr    { return id("dreamsocial.target_id", v) }
func JobID(v uuid.UUID) Attr       { return id("dreamsocial.job_id", v) }
func EventID(v uuid.UUID) Attr     { return id("dreamsocial.event_id", v) }

// Provider is the platform key, Kind a job kind, Topic an outbox topic.
func Provider(key string) Attr { return name("dreamsocial.provider", key) }
func Kind(s string) Attr       { return name("dreamsocial.kind", s) }
func Topic(s string) Attr      { return name("dreamsocial.topic", s) }

// Attempt is the number of the attempt.
func Attempt(n int) Attr { return Attr{attribute.Int("dreamsocial.attempt", n)} }

// Outcome and ErrorCode are our codes.
func Outcome(code string) Attr   { return Attr{attribute.String("dreamsocial.outcome", Code(code))} }
func ErrorCode(code string) Attr { return Attr{attribute.String("dreamsocial.error_code", Code(code))} }
