package mailxoft

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	mathrand "math/rand"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	// A Retry-After longer than this (e.g. a daily quota) is not waited for.
	maxRetryAfter = 60 * time.Second
	baseDelay     = 500 * time.Millisecond
	maxDelay      = 8 * time.Second
	// How many times a keyed request is tried again while the server says the
	// same key is still running (about a minute of waiting in all). See do.
	maxStillRunningRetries = 10
)

// transport sends API calls and retries them when that is safe.
type transport struct {
	apiKey     string
	baseURL    string
	client     *http.Client
	timeout    time.Duration
	maxRetries int
	// Set when the API key or base URL is unusable. Every call returns it.
	configErr error

	// Swapped in tests so retries run without real waits or randomness.
	sleep  func(ctx context.Context, d time.Duration) error
	random func() float64
	now    func() time.Time
}

func newTransport(s settings) *transport {
	t := &transport{
		timeout:    s.timeout,
		maxRetries: s.maxRetries,
		sleep:      sleepContext,
		random:     mathrand.Float64,
		now:        time.Now,
	}
	t.client = withoutRedirects(s.httpClient)
	if t.timeout <= 0 {
		t.timeout = defaultTimeout
	}
	if t.maxRetries < 0 {
		t.maxRetries = 0
	}
	key, err := resolveAPIKey(s.apiKey)
	if err != nil {
		t.configErr = err
		return t
	}
	baseURL, err := resolveBaseURL(s.baseURL)
	if err != nil {
		t.configErr = err
		return t
	}
	t.apiKey = key
	t.baseURL = baseURL
	return t
}

// withoutRedirects returns a client that never follows redirects. Followed, a
// 301 or 302 turns a POST into a GET (a send would "succeed" with an empty
// answer), and a 307 or 308 sends the body and the API key to another host. A
// given client that has its own redirect policy is used as it is; one without
// is copied, so the caller's client is not changed.
func withoutRedirects(client *http.Client) *http.Client {
	if client == nil {
		return &http.Client{CheckRedirect: stopRedirects}
	}
	if client.CheckRedirect != nil {
		return client
	}
	copied := *client
	copied.CheckRedirect = stopRedirects
	return &copied
}

func stopRedirects(*http.Request, []*http.Request) error {
	return http.ErrUseLastResponse
}

// request is one API call.
type request struct {
	method string
	path   string
	query  url.Values
	// body is encoded as JSON. Nil sends no body.
	body           any
	idempotencyKey string
	// safeToRetry marks a POST that changes nothing on the server, so it is
	// safe to retry without an idempotency key.
	safeToRetry bool
	// afterLostAnswer runs when the call is about to fail after an earlier try
	// got no answer (timeout or network error), so that try may have done the
	// work. It fills the result and returns true to succeed instead of failing.
	afterLostAnswer func(ctx context.Context, err *Error) bool
}

// do sends one API call, retries it when that is safe, and decodes the answer into out.
//
// A keyed request whose answer was lost (timeout or network error) may still be
// running on the server, which then answers a retry with 409
// idempotency_conflict ("still running"). That retry is tried again with
// backoff, up to maxStillRunningRetries times on top of maxRetries, until the
// server returns the stored answer of the first try. Then it returns that 409.
func (t *transport) do(ctx context.Context, req request, out any) error {
	if t.configErr != nil {
		return t.configErr
	}
	// An empty ID leaves an empty path segment, which would reach another route
	// (GET /v1/emails/ instead of one email).
	if strings.HasSuffix(req.path, "/") || strings.Contains(req.path, "//") {
		return errors.New("mailxoft: the ID is required")
	}
	var body []byte
	if req.body != nil {
		encoded, err := encodeJSON(req.body)
		if err != nil {
			return fmt.Errorf("mailxoft: could not encode the request body: %w", err)
		}
		body = encoded
	}
	target := t.baseURL + "/v1" + req.path
	if len(req.query) > 0 {
		target += "?" + req.query.Encode()
	}

	// A POST without an idempotency key might run twice, so it is only sent once.
	retriesAllowed := req.method != http.MethodPost || req.idempotencyKey != "" || req.safeToRetry
	retries, stillRunningRetries := 0, 0
	// True once a try got no answer: the server may have done the work anyway.
	lostAnswer := false

	for {
		err := t.attempt(ctx, req, target, body, out)
		if err == nil {
			return nil
		}
		var apiErr *Error
		if !errors.As(err, &apiErr) {
			return err
		}
		if apiErr.Status == 0 {
			lostAnswer = true
		}

		var delay time.Duration
		retry := false
		if lostAnswer && req.idempotencyKey != "" && isStillRunning(apiErr) {
			if stillRunningRetries < maxStillRunningRetries {
				delay, retry = t.backoff(stillRunningRetries), true
				stillRunningRetries++
			}
		} else if retriesAllowed && retries < t.maxRetries {
			delay, retry = t.retryDelay(apiErr, retries)
			retries++
		}
		if retry {
			if err := t.sleep(ctx, delay); err != nil {
				return fmt.Errorf("mailxoft: %w", err)
			}
			continue
		}

		if lostAnswer && req.afterLostAnswer != nil && req.afterLostAnswer(ctx, apiErr) {
			return nil
		}
		return apiErr
	}
}

// attempt is one HTTP call. It decodes a 2xx answer into out, or returns an *Error.
func (t *transport) attempt(ctx context.Context, req request, target string, body []byte, out any) error {
	attemptCtx, cancel := context.WithTimeout(ctx, t.timeout)
	defer cancel()

	var reader io.Reader
	if body != nil {
		reader = bytes.NewReader(body)
	}
	httpReq, err := http.NewRequestWithContext(attemptCtx, req.method, target, reader)
	if err != nil {
		return fmt.Errorf("mailxoft: could not build the request: %w", err)
	}
	httpReq.Header.Set("Authorization", "Bearer "+t.apiKey)
	httpReq.Header.Set("Accept", "application/json")
	httpReq.Header.Set("User-Agent", "mailxoft-go/"+Version)
	if body != nil {
		httpReq.Header.Set("Content-Type", "application/json")
	}
	if req.idempotencyKey != "" {
		httpReq.Header.Set("Idempotency-Key", req.idempotencyKey)
	}

	resp, err := t.client.Do(httpReq)
	var data []byte
	if err == nil {
		data, err = io.ReadAll(resp.Body)
		resp.Body.Close()
	}
	if err != nil {
		if ctx.Err() != nil {
			// The caller canceled or its deadline passed: not retried.
			return fmt.Errorf("mailxoft: %w", ctx.Err())
		}
		if errors.Is(attemptCtx.Err(), context.DeadlineExceeded) {
			return &Error{
				Code:    CodeTimeout,
				Message: fmt.Sprintf("No answer from Mailxoft within %s.", t.timeout),
				cause:   err,
			}
		}
		return &Error{Code: CodeNetworkError, Message: "Could not reach Mailxoft: " + networkMessage(err), cause: err}
	}

	if resp.StatusCode >= 300 && resp.StatusCode < 400 {
		// Redirects are not followed (see withoutRedirects): the base URL is wrong.
		return t.unexpected(resp)
	}
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		if len(bytes.TrimSpace(data)) == 0 {
			return nil
		}
		if !json.Valid(data) {
			return t.unexpected(resp)
		}
		if out != nil {
			if err := json.Unmarshal(data, out); err != nil {
				return t.unexpected(resp)
			}
		}
		return nil
	}
	return t.errorFromResponse(resp, data)
}

// encodeJSON is json.Marshal without escaping <, > and &, so HTML bodies stay
// as written and do not grow.
func encodeJSON(v any) ([]byte, error) {
	var buf bytes.Buffer
	encoder := json.NewEncoder(&buf)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimSuffix(buf.Bytes(), []byte("\n")), nil
}

// networkMessage is the error without the "Post <url>:" prefix of *url.Error.
func networkMessage(err error) string {
	var urlErr *url.Error
	if errors.As(err, &urlErr) {
		return urlErr.Err.Error()
	}
	return err.Error()
}

func requestID(resp *http.Response) string {
	if id := resp.Header.Get("X-Request-Id"); id != "" {
		return id
	}
	return resp.Header.Get("Cf-Ray")
}

// parseRetryAfter reads Retry-After: a number of seconds or an HTTP date.
func (t *transport) parseRetryAfter(value string) (time.Duration, bool) {
	value = strings.TrimSpace(value)
	if value == "" {
		return 0, false
	}
	if seconds, err := strconv.ParseFloat(value, 64); err == nil {
		if seconds < 0 || math.IsInf(seconds, 0) || math.IsNaN(seconds) {
			return 0, false
		}
		return time.Duration(seconds * float64(time.Second)), true
	}
	date, err := http.ParseTime(value)
	if err != nil {
		return 0, false
	}
	wait := date.Sub(t.now())
	if wait < 0 {
		wait = 0
	}
	return wait.Round(time.Second), true
}

func (t *transport) newResponseError(resp *http.Response, code ErrorCode, message string) *Error {
	e := &Error{Status: resp.StatusCode, Code: code, Message: message, RequestID: requestID(resp)}
	e.RetryAfter, e.hasRetryAfter = t.parseRetryAfter(resp.Header.Get("Retry-After"))
	return e
}

func (t *transport) unexpected(resp *http.Response) *Error {
	return t.newResponseError(resp, CodeUnexpectedResponse,
		fmt.Sprintf("Unexpected answer from Mailxoft (HTTP %d).", resp.StatusCode))
}

func (t *transport) errorFromResponse(resp *http.Response, data []byte) *Error {
	var parsed struct {
		Error *struct {
			Code    *string         `json:"code"`
			Message *string         `json:"message"`
			Docs    string          `json:"docs"`
			Details json.RawMessage `json:"details"`
		} `json:"error"`
	}
	if err := json.Unmarshal(data, &parsed); err != nil || parsed.Error == nil ||
		parsed.Error.Code == nil || parsed.Error.Message == nil {
		return t.unexpected(resp)
	}
	e := t.newResponseError(resp, ErrorCode(*parsed.Error.Code), *parsed.Error.Message)
	e.Docs = parsed.Error.Docs
	if len(parsed.Error.Details) > 0 && string(parsed.Error.Details) != "null" {
		e.Details = parsed.Error.Details
	}
	return e
}

// isStillRunning reports the server's answer to a repeat of a keyed request
// that has not finished yet.
func isStillRunning(err *Error) bool {
	if err.Code != CodeIdempotencyConflict || len(err.Details) == 0 {
		return false
	}
	var details struct {
		Reason string `json:"reason"`
	}
	return json.Unmarshal(err.Details, &details) == nil && details.Reason == "in_progress"
}

// retryDelay is the wait before the next try, and false when the error should
// not be retried. Retries 429, 5xx, network errors and timeouts.
func (t *transport) retryDelay(err *Error, attempt int) (time.Duration, bool) {
	retryable := err.Status == 0 || err.Status == http.StatusTooManyRequests || err.Status >= 500
	if !retryable {
		return 0, false
	}
	if err.hasRetryAfter {
		if err.RetryAfter > maxRetryAfter {
			return 0, false
		}
		// A little jitter so many clients told to wait the same time do not all come back at once.
		return err.RetryAfter + time.Duration(t.random()*float64(250*time.Millisecond)), true
	}
	return t.backoff(attempt), true
}

// backoff is exponential (0.5 s, 1 s, 2 s, ... up to 8 s), with jitter between
// half and the full wait.
func (t *transport) backoff(attempt int) time.Duration {
	wait := baseDelay
	for i := 0; i < attempt && wait < maxDelay; i++ {
		wait *= 2
	}
	if wait > maxDelay {
		wait = maxDelay
	}
	return wait/2 + time.Duration(t.random()*float64(wait/2))
}

func sleepContext(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-timer.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// newIdempotencyKey returns a random UUID, so the SDK's own retries of a send never send twice.
func newIdempotencyKey() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		// Uniqueness is all a key needs, so the time is a fine fallback.
		return fmt.Sprintf("sdk-%d-%d", time.Now().UnixNano(), mathrand.Int63())
	}
	b[6] = (b[6] & 0x0f) | 0x40 // version 4
	b[8] = (b[8] & 0x3f) | 0x80 // variant 10
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

// escape encodes one path segment like JavaScript's encodeURIComponent, so an
// email address such as you+news@example.com stays one segment.
func escape(segment string) string {
	return strings.ReplaceAll(url.QueryEscape(segment), "+", "%20")
}

// itemPath is /<resource>/<id><action>, with the ID encoded.
func itemPath(resource, id, action string) string {
	return "/" + resource + "/" + escape(id) + action
}
