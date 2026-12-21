package social

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// MaxResponseBytes caps provider responses read into memory.
const MaxResponseBytes = 8 << 20

// NewHTTPClient returns the client adapters should use: sane timeouts, no automatic cookie jar, limited redirects.
func NewHTTPClient(timeout time.Duration) *http.Client {
	if timeout <= 0 {
		timeout = 60 * time.Second
	}
	return &http.Client{
		Timeout: timeout,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 3 {
				return errors.New("too many redirects")
			}
			return nil
		},
	}
}

// Response is a buffered provider response.
type Response struct {
	Status int
	Header http.Header
	Body   []byte
}

// JSON decodes the body into v.
func (r Response) JSON(v any) error {
	if err := json.Unmarshal(r.Body, v); err != nil {
		return &Error{Kind: Unknown, Code: "bad_response", Message: "provider returned a response that is not valid JSON", HTTPStatus: r.Status, Err: err}
	}
	return nil
}

// Do sends req and buffers the response. Transport failures are classified: a failure to connect means the request
// never reached the provider (Retryable); a timeout or broken connection after connecting may have been processed
// (Unknown, which forces reconciliation before any retry). The caller classifies non-2xx statuses.
func Do(client *http.Client, req *http.Request) (Response, error) {
	// Adapters only call fixed official API hosts (or the account's own https instance URL validated at connect time);
	// user-supplied URLs go through internal/platform/safehttp instead.
	res, err := client.Do(req) //nolint:gosec // G704: see above
	if err != nil {
		return Response{}, ClassifyTransport(req.Context(), err)
	}
	defer func() { _ = res.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(res.Body, MaxResponseBytes))
	if err != nil {
		return Response{}, &Error{Kind: Unknown, Code: "response_read_failed", Message: "connection broke while reading the provider response", HTTPStatus: res.StatusCode, Err: err}
	}
	return Response{Status: res.StatusCode, Header: res.Header, Body: body}, nil
}

// ClassifyTransport maps a client.Do error to a provider error.
func ClassifyTransport(ctx context.Context, err error) *Error {
	var opErr *net.OpError
	var dnsErr *net.DNSError
	switch {
	case errors.As(err, &dnsErr), errors.As(err, &opErr) && opErr.Op == "dial":
		return &Error{Kind: Retryable, Code: "connect_failed", Message: "could not connect to the provider", Err: err}
	case errors.Is(err, context.Canceled) && ctx.Err() != nil:
		return &Error{Kind: Unknown, Code: "canceled", Message: "request canceled after it may have been sent", Err: err}
	default:
		// Timeouts and resets after the connection was established: the provider may have acted on the request.
		return &Error{Kind: Unknown, Code: "timeout", Message: "no definitive response from the provider", Err: err}
	}
}

// NewJSONRequest builds a request with a JSON body.
func NewJSONRequest(ctx context.Context, method, rawURL string, body any) (*http.Request, error) {
	var rdr io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		rdr = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, rawURL, rdr)
	if err != nil {
		return nil, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("Accept", "application/json")
	return req, nil
}

// NewFormRequest builds an application/x-www-form-urlencoded request.
func NewFormRequest(ctx context.Context, method, rawURL string, form url.Values) (*http.Request, error) {
	req, err := http.NewRequestWithContext(ctx, method, rawURL, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	return req, nil
}

// Redact removes secrets from text that is about to be stored or logged (provider error messages sometimes echo
// request parameters).
func Redact(s string, secrets ...string) string {
	for _, sec := range secrets {
		if len(sec) >= 6 {
			s = strings.ReplaceAll(s, sec, "[REDACTED]")
		}
	}
	if len(s) > 1000 {
		s = s[:1000]
	}
	return s
}

// Poll calls check every interval until it reports done, returns an error, or ctx/maxWait expires (then Unknown).
func Poll(ctx context.Context, interval, maxWait time.Duration, check func(ctx context.Context) (done bool, err error)) error {
	deadline := time.Now().Add(maxWait)
	for {
		done, err := check(ctx)
		if err != nil || done {
			return err
		}
		if time.Now().After(deadline) {
			return &Error{Kind: Unknown, Code: "processing_timeout", Message: fmt.Sprintf("provider did not finish processing within %s", maxWait)}
		}
		select {
		case <-ctx.Done():
			return &Error{Kind: Unknown, Code: "processing_timeout", Message: "stopped waiting for provider processing", Err: ctx.Err()}
		case <-time.After(interval):
		}
	}
}
