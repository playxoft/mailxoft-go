package mailxoft

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"
)

var ctx = context.Background()

var uuidPattern = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)

func TestSendEmailSendsAuthUserAgentJSONAndAnIdempotencyKey(t *testing.T) {
	api := newFakeAPI(t, answer(200, map[string]any{"id": "em_1", "status": "queued", "warnings": []string{"not verified"}}))
	sent, err := api.client().Emails.Send(ctx, &SendEmailParams{
		From:        "Acme <no-reply@example.com>",
		To:          []string{"you@example.com"},
		ReplyTo:     []string{"support@example.com"},
		Subject:     "Your invoice",
		HTML:        "<p>Attached.</p>",
		Attachments: []Attachment{{Filename: "invoice.txt", Content: []byte("hello"), ContentType: "text/plain"}},
		Tags:        map[string]string{"type": "billing"},
		Tracking:    &Tracking{Opens: Bool(false)},
	})
	if err != nil {
		t.Fatal(err)
	}
	if sent.ID != "em_1" || sent.Status != EmailStatusQueued || len(sent.Warnings) != 1 {
		t.Fatalf("unexpected answer: %+v", sent)
	}

	got := api.Calls()[0]
	if got.Method != "POST" || got.Path != "/v1/emails" {
		t.Fatalf("got %s %s", got.Method, got.Path)
	}
	wantHeaders := map[string]string{
		"Authorization": "Bearer " + testKey,
		"Accept":        "application/json",
		"Content-Type":  "application/json",
		"User-Agent":    "mailxoft-go/" + Version,
	}
	for name, want := range wantHeaders {
		if got.Header.Get(name) != want {
			t.Errorf("header %s = %q, want %q", name, got.Header.Get(name), want)
		}
	}
	if !uuidPattern.MatchString(got.Header.Get("Idempotency-Key")) {
		t.Errorf("Idempotency-Key = %q, want a random UUID", got.Header.Get("Idempotency-Key"))
	}

	want := map[string]any{
		"from":        "Acme <no-reply@example.com>",
		"to":          []any{"you@example.com"},
		"reply_to":    []any{"support@example.com"},
		"subject":     "Your invoice",
		"html":        "<p>Attached.</p>",
		"attachments": []any{map[string]any{"filename": "invoice.txt", "content": "aGVsbG8=", "content_type": "text/plain"}},
		"tags":        map[string]any{"type": "billing"},
		"tracking":    map[string]any{"opens": false},
	}
	if !strings.Contains(string(got.Body), `"html":"<p>Attached.</p>"`) {
		t.Errorf("HTML was escaped on the wire: %s", got.Body)
	}
	if body := got.JSON(t); !reflect.DeepEqual(body, want) {
		t.Errorf("body = %v\nwant   %v", body, want)
	}
}

func TestIdempotencyKeyIsTheGivenOneOrNewPerCall(t *testing.T) {
	api := newFakeAPI(t)
	c := api.client()
	if _, err := c.Emails.Send(ctx, testEmail, WithIdempotencyKey("receipt-1234")); err != nil {
		t.Fatal(err)
	}
	_, _ = c.Emails.Send(ctx, testEmail)
	_, _ = c.Emails.Send(ctx, testEmail)

	calls := api.Calls()
	if calls[0].Header.Get("Idempotency-Key") != "receipt-1234" {
		t.Errorf("given key not sent: %q", calls[0].Header.Get("Idempotency-Key"))
	}
	if calls[1].Header.Get("Idempotency-Key") == calls[2].Header.Get("Idempotency-Key") {
		t.Error("two calls without a key got the same key")
	}
}

func TestBatchSendsAJSONArray(t *testing.T) {
	api := newFakeAPI(t, answer(200, map[string]any{"data": []any{map[string]any{"id": "em_1", "status": "queued"}, map[string]any{"id": "em_2", "status": "queued"}}}))
	out, err := api.client().Emails.Batch(ctx, []SendEmailParams{*testEmail, *testEmail})
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Data) != 2 || out.Data[1].ID != "em_2" {
		t.Fatalf("unexpected answer: %+v", out)
	}
	got := api.Calls()[0]
	var body []map[string]any
	if err := json.Unmarshal(got.Body, &body); err != nil || len(body) != 2 {
		t.Fatalf("body is not an array of two emails: %s", got.Body)
	}
	if got.Path != "/v1/emails/batch" || got.Header.Get("Idempotency-Key") == "" {
		t.Errorf("got %s with key %q", got.Path, got.Header.Get("Idempotency-Key"))
	}
}

func TestGetDecodesTimesAndNulls(t *testing.T) {
	api := newFakeAPI(t, answer(200, map[string]any{
		"id": "em_1", "status": "delivered", "created_at": "2026-12-08T10:15:30.000Z",
		"sent_at": nil, "error": nil, "html": nil, "to": []string{"you@example.com"},
		"tracking": map[string]any{
			"opens":  map[string]any{"enabled": true, "count": 3, "machine_count": 1, "first_at": "2026-12-08T10:16:00.000Z", "last_at": nil},
			"clicks": map[string]any{"enabled": false, "count": 0, "machine_count": 0, "first_at": nil, "last_at": nil},
		},
		"events": []any{map[string]any{"id": "evt_1", "type": "delivered", "recipient": "you@example.com", "data": nil, "occurred_at": "2026-12-08T10:15:31.000Z"}},
	}))
	email, err := api.client().Emails.Get(ctx, "em_1")
	if err != nil {
		t.Fatal(err)
	}
	if !email.CreatedAt.Equal(time.Date(2026, 12, 8, 10, 15, 30, 0, time.UTC)) {
		t.Errorf("CreatedAt = %v", email.CreatedAt)
	}
	if email.SentAt != nil || email.Error != nil || email.HTML != "" {
		t.Errorf("nulls not empty: %+v", email)
	}
	if email.Tracking.Opens.Count != 3 || email.Tracking.Opens.FirstAt == nil || len(email.Events) != 1 {
		t.Errorf("tracking or events not decoded: %+v", email)
	}
	if got := api.Calls()[0]; got.Method != "GET" || got.Path != "/v1/emails/em_1" {
		t.Errorf("got %s %s", got.Method, got.Path)
	}
}

func TestListSendsFiltersAsQuery(t *testing.T) {
	api := newFakeAPI(t, answer(200, map[string]any{"data": []any{map[string]any{"id": "em_1"}}, "next_cursor": "em_1"}))
	page, err := api.client().Emails.List(ctx, &ListEmailsParams{Limit: 10, Status: EmailStatusBounced, Opened: Bool(false), Tag: "type:auth"})
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Data) != 1 || page.NextCursor != "em_1" || !page.HasMore() {
		t.Fatalf("unexpected page: %+v", page)
	}
	q := api.Calls()[0].Query
	if q.Get("limit") != "10" || q.Get("status") != "bounced" || q.Get("opened") != "false" || q.Get("tag") != "type:auth" || q.Has("clicked") || q.Has("cursor") {
		t.Errorf("query = %v", q)
	}
}

func TestRescheduleAndCancel(t *testing.T) {
	api := newFakeAPI(t,
		answer(200, map[string]any{"id": "em_1", "status": "scheduled", "scheduled_at": "2026-12-24T09:00:00.000Z"}),
		answer(200, map[string]any{"id": "em_1", "status": "canceled"}),
	)
	c := api.client()
	at := time.Date(2026, 12, 24, 9, 0, 0, 0, time.UTC)
	updated, err := c.Emails.Reschedule(ctx, "em_1", at)
	if err != nil || !updated.ScheduledAt.Equal(at) {
		t.Fatalf("reschedule: %+v, %v", updated, err)
	}
	canceled, err := c.Emails.Cancel(ctx, "em_1")
	if err != nil || canceled.Status != EmailStatusCanceled {
		t.Fatalf("cancel: %+v, %v", canceled, err)
	}
	calls := api.Calls()
	if calls[0].Method != "PATCH" || calls[0].JSON(t)["scheduled_at"] != "2026-12-24T09:00:00Z" {
		t.Errorf("reschedule sent %s %s", calls[0].Method, calls[0].Body)
	}
	if calls[1].Method != "DELETE" || calls[1].Path != "/v1/emails/em_1" {
		t.Errorf("cancel sent %s %s", calls[1].Method, calls[1].Path)
	}
}

func TestOTPMagicLinksAndValidate(t *testing.T) {
	api := newFakeAPI(t,
		answer(200, map[string]any{"id": "otp_1", "expires_at": "2026-12-08T10:10:00.000Z", "test_code": "123456"}),
		answer(200, map[string]any{"valid": false, "reason": "expired"}),
		answer(200, map[string]any{"id": "ml_1", "expires_at": "2026-12-08T10:15:00.000Z", "test_token": "tok"}),
		answer(200, map[string]any{"valid": true, "email": "you@example.com", "purpose": "login"}),
		answer(200, map[string]any{"email": "you@example.com", "valid": true, "reasons": []string{}, "checks": map[string]any{"syntax": true, "mx": nil}}),
	)
	c := api.client()
	sent, err := c.OTP.Send(ctx, &OTPSendParams{Email: "you@example.com", Purpose: "login", From: "Acme <no-reply@example.com>"})
	if err != nil || sent.TestCode != "123456" {
		t.Fatalf("otp send: %+v, %v", sent, err)
	}
	valid, err := c.OTP.IsValid(ctx, &OTPVerifyParams{Email: "you@example.com", Purpose: "login", Code: "123456"})
	if err != nil || valid {
		t.Fatalf("otp verify: %v, %v", valid, err)
	}
	link, err := c.MagicLinks.Send(ctx, &MagicLinkSendParams{Email: "you@example.com", Purpose: "login", RedirectURL: "https://example.com/auth", From: "Acme <no-reply@example.com>"})
	if err != nil || link.TestToken != "tok" {
		t.Fatalf("magic link send: %+v, %v", link, err)
	}
	checked, err := c.MagicLinks.Verify(ctx, &MagicLinkVerifyParams{Token: "tok"})
	if err != nil || !checked.Valid || checked.Email != "you@example.com" {
		t.Fatalf("magic link verify: %+v, %v", checked, err)
	}
	validation, err := c.Validate(ctx, "you@example.com")
	if err != nil || !validation.Valid || validation.Checks.MX != nil {
		t.Fatalf("validate: %+v, %v", validation, err)
	}

	calls := api.Calls()
	wantPaths := []string{"/v1/otp/send", "/v1/otp/verify", "/v1/magic-links/send", "/v1/magic-links/verify", "/v1/validate"}
	for i, want := range wantPaths {
		if calls[i].Method != "POST" || calls[i].Path != want {
			t.Errorf("call %d: %s %s, want POST %s", i, calls[i].Method, calls[i].Path, want)
		}
	}
	// Sends carry a key so retries never send twice; verifies do not, so they are never retried.
	if calls[0].Header.Get("Idempotency-Key") == "" || calls[2].Header.Get("Idempotency-Key") == "" {
		t.Error("sends must carry an Idempotency-Key")
	}
	if calls[1].Header.Get("Idempotency-Key") != "" || calls[3].Header.Get("Idempotency-Key") != "" {
		t.Error("verifies must not carry an Idempotency-Key")
	}
	if calls[2].JSON(t)["redirect_url"] != "https://example.com/auth" || calls[4].JSON(t)["email"] != "you@example.com" {
		t.Errorf("bodies: %s / %s", calls[2].Body, calls[4].Body)
	}
}

func TestIDsAndEmailsAreEncodedInPaths(t *testing.T) {
	api := newFakeAPI(t)
	c := api.client()
	_, _ = c.Contacts.Get(ctx, "you+news@example.com")
	_, _ = c.Audiences.RemoveContact(ctx, "aud_1", "you+news@example.com")
	_, _ = c.Emails.Get(ctx, "em/1 2")
	calls := api.Calls()
	want := []string{
		"/v1/contacts/you%2Bnews%40example.com",
		"/v1/audiences/aud_1/contacts/you%2Bnews%40example.com",
		"/v1/emails/em%2F1%202",
	}
	for i, path := range want {
		if calls[i].Path != path {
			t.Errorf("path %d = %s, want %s", i, calls[i].Path, path)
		}
	}

	if _, err := c.Emails.Get(ctx, ""); err == nil || err.Error() != "mailxoft: the ID is required" {
		t.Errorf("an empty ID must fail: %v", err)
	}
	if _, err := c.Webhooks.Delivery(ctx, "whe_1", ""); err == nil {
		t.Error("an empty delivery ID must fail")
	}
	if len(api.Calls()) != len(want) {
		t.Error("a call with an empty ID reached the API")
	}
}

func TestVersionIsInTheChangelog(t *testing.T) {
	changelog, err := os.ReadFile("CHANGELOG.md")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(changelog), "## "+Version) {
		t.Errorf("CHANGELOG.md has no entry for %s", Version)
	}
}

func TestErrorsAs(t *testing.T) {
	api := newFakeAPI(t, apiError(403, "domain_not_verified"))
	_, err := api.client().Emails.Send(ctx, testEmail)
	var apiErr *Error
	if !errors.As(err, &apiErr) || apiErr.Code != CodeDomainNotVerified {
		t.Fatalf("errors.As failed for %v", err)
	}
	if err.Error() != "mailxoft: domain_not_verified (HTTP 403): Error domain_not_verified" {
		t.Errorf("Error() = %q", err.Error())
	}
}
