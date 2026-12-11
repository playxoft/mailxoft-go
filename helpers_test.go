package mailxoft

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync"
	"testing"
	"time"
)

const testKey = "mx_test_abc123"

// call is one request the fake API got.
type call struct {
	Method string
	// Path is the escaped path, e.g. /v1/contacts/you%2Bnews%40example.com.
	Path   string
	Query  url.Values
	Header http.Header
	Body   []byte
}

// JSON decodes the body into a generic value.
func (c call) JSON(t *testing.T) map[string]any {
	t.Helper()
	var v map[string]any
	if err := json.Unmarshal(c.Body, &v); err != nil {
		t.Fatalf("body is not a JSON object: %s", c.Body)
	}
	return v
}

// responder answers one request.
type responder func(w http.ResponseWriter, r *http.Request)

// fakeAPI records every request and answers with the responders, in order.
// When it runs out of responders it answers 200 {}.
type fakeAPI struct {
	t          *testing.T
	server     *httptest.Server
	mu         sync.Mutex
	calls      []call
	responders []responder
	sleeps     []time.Duration
}

func newFakeAPI(t *testing.T, responders ...responder) *fakeAPI {
	t.Helper()
	f := &fakeAPI{t: t, responders: responders}
	f.server = httptest.NewUnstartedServer(http.HandlerFunc(f.handle))
	// A fresh connection per request, so a dropped connection is never replayed by net/http.
	f.server.Config.SetKeepAlivesEnabled(false)
	f.server.Start()
	t.Cleanup(f.server.Close)
	return f
}

func (f *fakeAPI) handle(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	f.mu.Lock()
	f.calls = append(f.calls, call{
		Method: r.Method,
		Path:   r.URL.EscapedPath(),
		Query:  r.URL.Query(),
		Header: r.Header.Clone(),
		Body:   body,
	})
	index := len(f.calls) - 1
	f.mu.Unlock()
	if index < len(f.responders) {
		f.responders[index](w, r)
		return
	}
	answer(200, map[string]any{})(w, r)
}

func (f *fakeAPI) Calls() []call {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]call(nil), f.calls...)
}

// client makes a client for the fake API that records its waits instead of sleeping.
func (f *fakeAPI) client(opts ...Option) *Client {
	opts = append([]Option{WithBaseURL(f.server.URL)}, opts...)
	c := NewClient(testKey, opts...)
	c.http.sleep = func(_ context.Context, d time.Duration) error {
		f.mu.Lock()
		f.sleeps = append(f.sleeps, d)
		f.mu.Unlock()
		return nil
	}
	c.http.random = func() float64 { return 0 }
	return c
}

// answer replies with JSON and optional header pairs ("Name", "value", ...).
func answer(status int, body any, headers ...string) responder {
	return func(w http.ResponseWriter, _ *http.Request) {
		for i := 0; i+1 < len(headers); i += 2 {
			w.Header().Set(headers[i], headers[i+1])
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(body)
	}
}

// apiError replies with the API's error shape.
func apiError(status int, code string, headers ...string) responder {
	return answer(status, map[string]any{
		"error": map[string]any{"code": code, "message": "Error " + code, "docs": "/docs/errors#" + code},
	}, headers...)
}

// raw replies with a body that is not JSON.
func raw(status int, body string) responder {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
		_, _ = io.WriteString(w, body)
	}
}

// redirect answers with a redirect to location.
func redirect(status int, location string) responder {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Location", location)
		w.WriteHeader(status)
	}
}

// dropConnection closes the connection without an answer, like a network failure.
func dropConnection() responder {
	return func(w http.ResponseWriter, _ *http.Request) {
		conn, _, err := w.(http.Hijacker).Hijack()
		if err == nil {
			conn.Close()
		}
	}
}

// stillRunning is the server's answer to a repeat of a keyed request that has not finished.
func stillRunning() responder {
	return answer(409, map[string]any{
		"error": map[string]any{
			"code":    "idempotency_conflict",
			"message": "Still running.",
			"details": map[string]any{"reason": "in_progress"},
		},
	})
}

func asAPIError(t *testing.T, err error) *Error {
	t.Helper()
	apiErr, ok := err.(*Error)
	if !ok {
		t.Fatalf("want *mailxoft.Error, got %T: %v", err, err)
	}
	return apiErr
}

var testEmail = &SendEmailParams{
	From:    "Acme <no-reply@example.com>",
	To:      []string{"you@example.com"},
	Subject: "Hello",
	Text:    "Hi there",
}
