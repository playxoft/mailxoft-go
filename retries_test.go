package mailxoft

import (
	"context"
	"errors"
	"net/http"
	"reflect"
	"testing"
	"time"
)

var sent = map[string]any{"id": "em_1", "status": "queued"}

func TestErrorBodiesMapToError(t *testing.T) {
	api := newFakeAPI(t, answer(422, map[string]any{
		"error": map[string]any{
			"code": "validation_error", "message": "to: Use you@example.com.", "docs": "/docs/errors#validation_error",
			"details": []any{map[string]any{"path": "to", "message": "Use you@example.com."}},
		},
	}, "X-Request-Id", "req_123"))
	_, err := api.client().Emails.Send(ctx, testEmail)
	e := asAPIError(t, err)
	if e.Status != 422 || e.Code != CodeValidationError || e.Message != "to: Use you@example.com." ||
		e.Docs != "/docs/errors#validation_error" || e.RequestID != "req_123" {
		t.Errorf("error = %+v", e)
	}
	if string(e.Details) != `[{"message":"Use you@example.com.","path":"to"}]` {
		t.Errorf("details = %s", e.Details)
	}
	if len(api.Calls()) != 1 {
		t.Error("a 422 was retried")
	}
}

func TestALongRetryAfterIsNotWaitedFor(t *testing.T) {
	api := newFakeAPI(t, apiError(429, "quota_exceeded_daily", "Retry-After", "3600", "Cf-Ray", "8f00-AMS"))
	_, err := api.client().Emails.Send(ctx, testEmail)
	e := asAPIError(t, err)
	if e.Status != 429 || e.RetryAfter != time.Hour || e.RequestID != "8f00-AMS" {
		t.Errorf("error = %+v", e)
	}
	if len(api.Calls()) != 1 {
		t.Error("an hour long Retry-After was waited for")
	}
}

func TestPlanAndStorageLimitsAreNotRetried(t *testing.T) {
	for _, code := range []ErrorCode{CodePlanFeatureUnavailable, CodePlanLimitReached, CodeStorageLimitReached} {
		api := newFakeAPI(t, apiError(403, string(code)))
		_, err := api.client().Emails.Send(ctx, testEmail)
		if e := asAPIError(t, err); e.Code != code || e.Status != 403 || e.Docs != "/docs/errors#"+string(code) {
			t.Errorf("error = %+v", e)
		}
		if len(api.Calls()) != 1 {
			t.Errorf("%s was retried", code)
		}
	}
}

func TestANonJSONAnswerIsUnexpectedResponse(t *testing.T) {
	api := newFakeAPI(t, raw(403, "<html>Forbidden</html>"), raw(200, "not json"))
	c := api.client()
	_, err := c.Emails.Get(ctx, "em_1")
	if e := asAPIError(t, err); e.Status != 403 || e.Code != CodeUnexpectedResponse || e.Docs != "" {
		t.Errorf("error = %+v", e)
	}
	_, err = c.Emails.Get(ctx, "em_1")
	if e := asAPIError(t, err); e.Code != CodeUnexpectedResponse {
		t.Errorf("broken 200: %+v", e)
	}
}

func TestA429WaitsForRetryAfterAndKeepsTheIdempotencyKey(t *testing.T) {
	api := newFakeAPI(t, apiError(429, "rate_limited", "Retry-After", "2"), answer(200, sent))
	if _, err := api.client().Emails.Send(ctx, testEmail); err != nil {
		t.Fatal(err)
	}
	calls := api.Calls()
	if len(calls) != 2 || !reflect.DeepEqual(api.sleeps, []time.Duration{2 * time.Second}) {
		t.Fatalf("calls %d, waits %v", len(calls), api.sleeps)
	}
	if calls[0].Header.Get("Idempotency-Key") != calls[1].Header.Get("Idempotency-Key") {
		t.Error("the retry used another idempotency key")
	}
}

func TestA5xxIsRetriedWithExponentialBackoff(t *testing.T) {
	api := newFakeAPI(t, apiError(500, "internal_error"), apiError(502, "ses_error"), answer(200, map[string]any{"id": "em_1"}))
	if _, err := api.client().Emails.Get(ctx, "em_1"); err != nil {
		t.Fatal(err)
	}
	// Waits are half the backoff with no jitter: 250 ms, then 500 ms.
	if want := []time.Duration{250 * time.Millisecond, 500 * time.Millisecond}; !reflect.DeepEqual(api.sleeps, want) {
		t.Errorf("waits %v, want %v", api.sleeps, want)
	}
}

func TestItGivesUpAfterMaxRetries(t *testing.T) {
	api := newFakeAPI(t, apiError(503, "internal_error"), apiError(503, "internal_error"), answer(200, sent))
	_, err := api.client(WithMaxRetries(1)).Emails.Get(ctx, "em_1")
	if e := asAPIError(t, err); e.Status != 503 {
		t.Errorf("error = %+v", e)
	}
	if len(api.Calls()) != 2 {
		t.Errorf("calls = %d", len(api.Calls()))
	}
}

func TestOther4xxAndUnkeyedPostsAreNotRetried(t *testing.T) {
	api := newFakeAPI(t, apiError(500, "internal_error"))
	_, err := api.client().OTP.Verify(ctx, &OTPVerifyParams{Email: "you@example.com", Purpose: "login", Code: "123456"})
	if e := asAPIError(t, err); e.Status != 500 || len(api.Calls()) != 1 {
		t.Errorf("a verify was retried: %+v, %d calls", e, len(api.Calls()))
	}

	api = newFakeAPI(t, apiError(500, "internal_error"))
	_, _ = api.client().Broadcasts.Send(ctx, "bc_1", nil)
	if len(api.Calls()) != 1 {
		t.Error("a broadcast send was retried")
	}
}

func TestSafeCallsAndKeyedSendsAreRetried(t *testing.T) {
	cases := map[string]func(c *Client) error{
		"otp send": func(c *Client) error {
			_, err := c.OTP.Send(ctx, &OTPSendParams{Email: "you@example.com", Purpose: "login", From: "Acme <no-reply@example.com>"})
			return err
		},
		"validate": func(c *Client) error { _, err := c.Validate(ctx, "you@example.com"); return err },
		"contact": func(c *Client) error {
			_, err := c.Contacts.Create(ctx, &CreateContactParams{Email: "you@example.com"})
			return err
		},
		"verify": func(c *Client) error { _, err := c.Domains.Verify(ctx, "dom_1"); return err },
		"render": func(c *Client) error { _, err := c.Templates.Render(ctx, "welcome", nil); return err },
		"suppressions": func(c *Client) error {
			_, err := c.Suppressions.Add(ctx, &AddSuppressionsParams{Emails: []string{"you@example.com"}})
			return err
		},
		"mark read": func(c *Client) error { _, err := c.Inbound.Emails.MarkRead(ctx, "inm_1"); return err },
	}
	for name, run := range cases {
		api := newFakeAPI(t, apiError(500, "internal_error"), answer(200, map[string]any{}))
		if err := run(api.client()); err != nil || len(api.Calls()) != 2 {
			t.Errorf("%s: err %v, calls %d", name, err, len(api.Calls()))
		}
		calls := api.Calls()
		if calls[0].Header.Get("Idempotency-Key") != calls[1].Header.Get("Idempotency-Key") {
			t.Errorf("%s: the key changed between tries", name)
		}
	}
}

func TestNetworkErrorsAreRetried(t *testing.T) {
	api := newFakeAPI(t, dropConnection(), answer(200, sent))
	if _, err := api.client().Emails.Send(ctx, testEmail); err != nil {
		t.Fatal(err)
	}
	if len(api.Calls()) != 2 {
		t.Errorf("calls = %d", len(api.Calls()))
	}

	api = newFakeAPI(t, dropConnection())
	_, err := api.client(WithMaxRetries(0)).Emails.Get(ctx, "em_1")
	if e := asAPIError(t, err); e.Status != 0 || e.Code != CodeNetworkError || errors.Unwrap(e) == nil {
		t.Errorf("error = %+v", e)
	}
}

func TestATimedOutAttemptIsATimeoutAndIsRetried(t *testing.T) {
	hang := func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-time.After(2 * time.Second):
		}
	}
	api := newFakeAPI(t, hang)
	_, err := api.client(WithTimeout(50*time.Millisecond), WithMaxRetries(0)).Emails.Get(ctx, "em_1")
	if e := asAPIError(t, err); e.Status != 0 || e.Code != CodeTimeout {
		t.Errorf("error = %+v", e)
	}

	api = newFakeAPI(t, hang, answer(200, map[string]any{"id": "em_1"}))
	if _, err := api.client(WithTimeout(50*time.Millisecond)).Emails.Get(ctx, "em_1"); err != nil {
		t.Errorf("a timed out GET was not retried: %v", err)
	}
}

func TestACanceledContextStopsAtOnce(t *testing.T) {
	api := newFakeAPI(t, apiError(500, "internal_error"))
	c := api.client()
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	_, err := c.Emails.Get(canceled, "em_1")
	if !errors.Is(err, context.Canceled) {
		t.Errorf("err = %v", err)
	}
}

func TestAKeyedSendWaitsWhileTheFirstTryIsStillRunning(t *testing.T) {
	api := newFakeAPI(t, dropConnection(), stillRunning(), stillRunning(), answer(200, sent))
	if _, err := api.client(WithMaxRetries(1)).Emails.Send(ctx, testEmail); err != nil {
		t.Fatal(err)
	}
	calls := api.Calls()
	if len(calls) != 4 {
		t.Fatalf("calls = %d", len(calls))
	}
	for _, c := range calls[1:] {
		if c.Header.Get("Idempotency-Key") != calls[0].Header.Get("Idempotency-Key") {
			t.Error("the key changed between tries")
		}
	}
	// 250 ms after the network error, then the still-running backoff: 250 ms, then 500 ms.
	if want := []time.Duration{250 * time.Millisecond, 250 * time.Millisecond, 500 * time.Millisecond}; !reflect.DeepEqual(api.sleeps, want) {
		t.Errorf("waits %v, want %v", api.sleeps, want)
	}
}

func TestStillRunningIsWaitedForABoundedNumberOfTimes(t *testing.T) {
	responders := []responder{dropConnection()}
	for i := 0; i < 11; i++ {
		responders = append(responders, stillRunning())
	}
	api := newFakeAPI(t, responders...)
	_, err := api.client(WithMaxRetries(1)).Emails.Send(ctx, testEmail)
	if e := asAPIError(t, err); e.Status != 409 || e.Code != CodeIdempotencyConflict {
		t.Errorf("error = %+v", e)
	}
	// The first try, one normal retry, then 10 more while it was still running.
	if len(api.Calls()) != 12 {
		t.Errorf("calls = %d", len(api.Calls()))
	}
}

func TestStillRunningIsNotWaitedForWithoutALostAnswer(t *testing.T) {
	api := newFakeAPI(t, stillRunning())
	_, err := api.client().Emails.Send(ctx, testEmail, WithIdempotencyKey("order-1"))
	if e := asAPIError(t, err); e.Code != CodeIdempotencyConflict || len(api.Calls()) != 1 {
		t.Errorf("error %+v after %d calls", e, len(api.Calls()))
	}

	api = newFakeAPI(t, dropConnection(), apiError(409, "idempotency_conflict"))
	_, err = api.client().Emails.Send(ctx, testEmail)
	if e := asAPIError(t, err); e.Code != CodeIdempotencyConflict || len(api.Calls()) != 2 {
		t.Errorf("other conflicts must not be retried: %+v after %d calls", e, len(api.Calls()))
	}
}

func TestACancelWhoseAnswerWasLostChecksTheEmail(t *testing.T) {
	api := newFakeAPI(t, dropConnection(), apiError(409, "email_not_cancelable"), answer(200, map[string]any{"id": "em_1", "status": "canceled"}))
	out, err := api.client().Emails.Cancel(ctx, "em_1")
	if err != nil || out.Status != EmailStatusCanceled {
		t.Fatalf("cancel: %+v, %v", out, err)
	}
	methods := []string{}
	for _, c := range api.Calls() {
		methods = append(methods, c.Method)
	}
	if !reflect.DeepEqual(methods, []string{"DELETE", "DELETE", "GET"}) {
		t.Errorf("methods = %v", methods)
	}

	api = newFakeAPI(t, dropConnection(), apiError(409, "email_not_cancelable"), answer(200, map[string]any{"id": "em_1", "status": "sent"}))
	if _, err := api.client().Emails.Cancel(ctx, "em_1"); asAPIError(t, err).Code != CodeEmailNotCancelable {
		t.Errorf("err = %v", err)
	}

	api = newFakeAPI(t, apiError(409, "email_not_cancelable"))
	if _, err := api.client().Emails.Cancel(ctx, "em_1"); err == nil || len(api.Calls()) != 1 {
		t.Error("the email was looked up without a lost answer")
	}
}

func TestADeleteWhoseAnswerWasLostTreatsNotFoundAsDone(t *testing.T) {
	api := newFakeAPI(t, dropConnection(), apiError(404, "not_found"))
	out, err := api.client().Contacts.Delete(ctx, "you@example.com")
	if err != nil || out.ID != "you@example.com" || !out.Deleted {
		t.Fatalf("delete: %+v, %v", out, err)
	}

	api = newFakeAPI(t, apiError(404, "not_found"))
	if _, err := api.client().Contacts.Delete(ctx, "you@example.com"); asAPIError(t, err).Code != CodeNotFound {
		t.Errorf("a plain not_found must fail: %v", err)
	}
}

func TestRetryAfterAsAnHTTPDate(t *testing.T) {
	tr := &transport{now: func() time.Time { return time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC) }}
	wait, ok := tr.parseRetryAfter("Tue, 08 Dec 2026 10:00:30 GMT")
	if !ok || wait != 30*time.Second {
		t.Errorf("wait %v, ok %v", wait, ok)
	}
	if _, ok := tr.parseRetryAfter("soon"); ok {
		t.Error("a bad Retry-After was read")
	}
}

func TestRedirectsAreNotFollowed(t *testing.T) {
	// A followed 301 would turn the POST into a GET and "succeed" with an empty answer.
	api := newFakeAPI(t, redirect(301, "/v1/emails/elsewhere"), answer(200, map[string]any{}))
	_, err := api.client().Emails.Send(ctx, testEmail)
	if e := asAPIError(t, err); e.Status != 301 || e.Code != CodeUnexpectedResponse {
		t.Errorf("error = %+v", e)
	}
	if len(api.Calls()) != 1 {
		t.Errorf("the redirect was followed: %d calls", len(api.Calls()))
	}

	// A followed 307 would send the body, the key and the Idempotency-Key to another host.
	other := newFakeAPI(t)
	api = newFakeAPI(t, redirect(307, other.server.URL+"/v1/emails"))
	_, err = api.client().Emails.Send(ctx, testEmail)
	if e := asAPIError(t, err); e.Status != 307 || e.Code != CodeUnexpectedResponse {
		t.Errorf("error = %+v", e)
	}
	if len(other.Calls()) != 0 || len(api.Calls()) != 1 {
		t.Errorf("the redirect was followed: %d calls to the other host", len(other.Calls()))
	}
}

func TestAGivenHTTPClientIsCopiedToStopRedirects(t *testing.T) {
	other := newFakeAPI(t)
	api := newFakeAPI(t, redirect(308, other.server.URL+"/v1/emails"))
	given := &http.Client{}
	_, err := api.client(WithHTTPClient(given)).Emails.Send(ctx, testEmail)
	if e := asAPIError(t, err); e.Code != CodeUnexpectedResponse || len(other.Calls()) != 0 {
		t.Errorf("error %+v, %d calls to the other host", e, len(other.Calls()))
	}
	if given.CheckRedirect != nil {
		t.Error("the caller's client was changed")
	}

	// A client with its own redirect policy is used as it is.
	own := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return errors.New("no") }}
	if NewClient(testKey, WithHTTPClient(own)).http.client != own {
		t.Error("a client with its own CheckRedirect was replaced")
	}
}
