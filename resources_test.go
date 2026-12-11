package mailxoft

import (
	"encoding/json"
	"reflect"
	"testing"
	"time"
)

// operations lists every operation of https://mail.playxoft.com/v1/openapi.json.
var operations = []string{
	"POST /v1/emails", "GET /v1/emails", "POST /v1/emails/batch", "GET /v1/emails/{id}",
	"DELETE /v1/emails/{id}", "PATCH /v1/emails/{id}", "GET /v1/emails/{id}/opens", "GET /v1/emails/{id}/clicks",
	"POST /v1/otp/send", "POST /v1/otp/verify", "POST /v1/magic-links/send", "POST /v1/magic-links/verify",
	"POST /v1/validate", "GET /v1/analytics",
	"GET /v1/domains", "POST /v1/domains", "GET /v1/domains/{id}", "DELETE /v1/domains/{id}",
	"POST /v1/domains/{id}/verify", "POST /v1/domains/{id}/auto-dns",
	"GET /v1/templates", "POST /v1/templates", "GET /v1/templates/{id}", "PATCH /v1/templates/{id}",
	"DELETE /v1/templates/{id}", "POST /v1/templates/{id}/render",
	"GET /v1/audiences", "POST /v1/audiences", "GET /v1/audiences/{id}", "PATCH /v1/audiences/{id}",
	"DELETE /v1/audiences/{id}", "POST /v1/audiences/{id}/contacts", "DELETE /v1/audiences/{id}/contacts/{contact_id}",
	"GET /v1/contacts", "POST /v1/contacts", "POST /v1/contacts/bulk", "GET /v1/contacts/{id}",
	"PATCH /v1/contacts/{id}", "DELETE /v1/contacts/{id}", "POST /v1/contacts/{id}/unsubscribe",
	"POST /v1/contacts/{id}/resubscribe",
	"GET /v1/broadcasts", "POST /v1/broadcasts", "GET /v1/broadcasts/{id}", "PATCH /v1/broadcasts/{id}",
	"DELETE /v1/broadcasts/{id}", "POST /v1/broadcasts/{id}/send", "POST /v1/broadcasts/{id}/cancel",
	"GET /v1/webhooks", "POST /v1/webhooks", "GET /v1/webhooks/{id}", "PATCH /v1/webhooks/{id}",
	"DELETE /v1/webhooks/{id}", "POST /v1/webhooks/{id}/rotate-secret", "POST /v1/webhooks/{id}/test",
	"GET /v1/webhooks/{id}/deliveries", "GET /v1/webhooks/{id}/deliveries/{delivery_id}",
	"POST /v1/webhooks/{id}/deliveries/{delivery_id}/retry",
	"GET /v1/suppressions", "POST /v1/suppressions", "GET /v1/suppressions/{id}", "DELETE /v1/suppressions/{id}",
	"GET /v1/inbound/addresses", "POST /v1/inbound/addresses", "GET /v1/inbound/addresses/{id}",
	"PATCH /v1/inbound/addresses/{id}", "DELETE /v1/inbound/addresses/{id}",
	"GET /v1/inbound/emails", "GET /v1/inbound/emails/{id}", "POST /v1/inbound/emails/{id}/read",
}

type operationCase struct {
	op     string // the OpenAPI operation it covers
	call   func(c *Client) error
	method string
	path   string
	query  string // encoded query, sorted by name
	body   string // JSON body, compared as values; empty means no body
}

func ignore[T any](_ T, err error) error { return err }

func operationCases() []operationCase {
	at := time.Date(2026, 12, 24, 9, 0, 0, 0, time.UTC)
	return []operationCase{
		// Emails, OTP, magic links, validation and analytics.
		{"POST /v1/emails", func(c *Client) error { return ignore(c.Emails.Send(ctx, testEmail)) }, "POST", "/v1/emails", "",
			`{"from":"Acme <no-reply@example.com>","to":["you@example.com"],"subject":"Hello","text":"Hi there"}`},
		{"GET /v1/emails", func(c *Client) error { return ignore(c.Emails.List(ctx, &ListEmailsParams{Clicked: Bool(true)})) }, "GET", "/v1/emails", "clicked=true", ""},
		{"POST /v1/emails/batch", func(c *Client) error { return ignore(c.Emails.Batch(ctx, []SendEmailParams{*testEmail})) }, "POST", "/v1/emails/batch", "",
			`[{"from":"Acme <no-reply@example.com>","to":["you@example.com"],"subject":"Hello","text":"Hi there"}]`},
		{"GET /v1/emails/{id}", func(c *Client) error { return ignore(c.Emails.Get(ctx, "em_1")) }, "GET", "/v1/emails/em_1", "", ""},
		{"DELETE /v1/emails/{id}", func(c *Client) error { return ignore(c.Emails.Cancel(ctx, "em_1")) }, "DELETE", "/v1/emails/em_1", "", ""},
		{"PATCH /v1/emails/{id}", func(c *Client) error { return ignore(c.Emails.Reschedule(ctx, "em_1", at)) }, "PATCH", "/v1/emails/em_1", "",
			`{"scheduled_at":"2026-12-24T09:00:00Z"}`},
		{"GET /v1/emails/{id}/opens", func(c *Client) error { return ignore(c.Emails.Opens(ctx, "em_1", &ListParams{Limit: 5})) }, "GET", "/v1/emails/em_1/opens", "limit=5", ""},
		{"GET /v1/emails/{id}/clicks", func(c *Client) error { return ignore(c.Emails.Clicks(ctx, "em_1", &ListParams{Cursor: "c1"})) }, "GET", "/v1/emails/em_1/clicks", "cursor=c1", ""},
		{"POST /v1/otp/send", func(c *Client) error {
			return ignore(c.OTP.Send(ctx, &OTPSendParams{Email: "you@example.com", Purpose: "login", Length: 8, From: "Acme <no-reply@example.com>"}))
		}, "POST", "/v1/otp/send", "", `{"email":"you@example.com","purpose":"login","length":8,"from":"Acme <no-reply@example.com>"}`},
		{"POST /v1/otp/verify", func(c *Client) error {
			return ignore(c.OTP.Verify(ctx, &OTPVerifyParams{Email: "you@example.com", Purpose: "login", Code: "123456"}))
		}, "POST", "/v1/otp/verify", "", `{"email":"you@example.com","purpose":"login","code":"123456"}`},
		{"POST /v1/magic-links/send", func(c *Client) error {
			return ignore(c.MagicLinks.Send(ctx, &MagicLinkSendParams{Email: "you@example.com", Purpose: "login", RedirectURL: "https://example.com/auth", From: "Acme <no-reply@example.com>"}))
		}, "POST", "/v1/magic-links/send", "", `{"email":"you@example.com","purpose":"login","redirect_url":"https://example.com/auth","from":"Acme <no-reply@example.com>"}`},
		{"POST /v1/magic-links/verify", func(c *Client) error {
			return ignore(c.MagicLinks.Verify(ctx, &MagicLinkVerifyParams{Token: "tok", Purpose: "login"}))
		}, "POST", "/v1/magic-links/verify", "", `{"token":"tok","purpose":"login"}`},
		{"POST /v1/validate", func(c *Client) error { return ignore(c.Validate(ctx, "you@example.com")) }, "POST", "/v1/validate", "", `{"email":"you@example.com"}`},
		{"GET /v1/analytics", func(c *Client) error {
			return ignore(c.Analytics.Get(ctx, &AnalyticsParams{From: "2026-12-01", GroupBy: "day"}))
		}, "GET", "/v1/analytics", "from=2026-12-01&group_by=day", ""},

		// Domains.
		{"GET /v1/domains", func(c *Client) error { return ignore(c.Domains.List(ctx, nil)) }, "GET", "/v1/domains", "", ""},
		{"POST /v1/domains", func(c *Client) error { return ignore(c.Domains.Create(ctx, &CreateDomainParams{Name: "example.com"})) }, "POST", "/v1/domains", "", `{"name":"example.com"}`},
		{"GET /v1/domains/{id}", func(c *Client) error { return ignore(c.Domains.Get(ctx, "dom_1")) }, "GET", "/v1/domains/dom_1", "", ""},
		{"DELETE /v1/domains/{id}", func(c *Client) error { return ignore(c.Domains.Delete(ctx, "dom_1")) }, "DELETE", "/v1/domains/dom_1", "", ""},
		{"POST /v1/domains/{id}/verify", func(c *Client) error { return ignore(c.Domains.Verify(ctx, "dom_1")) }, "POST", "/v1/domains/dom_1/verify", "", ""},
		{"POST /v1/domains/{id}/auto-dns", func(c *Client) error { return ignore(c.Domains.AutoDNS(ctx, "dom_1")) }, "POST", "/v1/domains/dom_1/auto-dns", "", ""},

		// Templates.
		{"GET /v1/templates", func(c *Client) error { return ignore(c.Templates.List(ctx, &ListParams{Limit: 2})) }, "GET", "/v1/templates", "limit=2", ""},
		{"POST /v1/templates", func(c *Client) error {
			return ignore(c.Templates.Create(ctx, &CreateTemplateParams{Name: "Welcome", Subject: "Hi {{name}}", HTML: "<p>Hi</p>"}))
		}, "POST", "/v1/templates", "", `{"name":"Welcome","subject":"Hi {{name}}","html":"<p>Hi</p>"}`},
		{"GET /v1/templates/{id}", func(c *Client) error { return ignore(c.Templates.Get(ctx, "welcome")) }, "GET", "/v1/templates/welcome", "", ""},
		{"PATCH /v1/templates/{id}", func(c *Client) error {
			return ignore(c.Templates.Update(ctx, "welcome", &UpdateTemplateParams{Text: Clear[string](), BaseVersion: 3}))
		}, "PATCH", "/v1/templates/welcome", "", `{"text":null,"base_version":3}`},
		{"DELETE /v1/templates/{id}", func(c *Client) error { return ignore(c.Templates.Delete(ctx, "welcome")) }, "DELETE", "/v1/templates/welcome", "", ""},
		{"POST /v1/templates/{id}/render", func(c *Client) error {
			return ignore(c.Templates.Render(ctx, "welcome", &RenderTemplateParams{Variables: map[string]any{"name": "Ada"}}))
		}, "POST", "/v1/templates/welcome/render", "", `{"variables":{"name":"Ada"}}`},

		// Audiences.
		{"GET /v1/audiences", func(c *Client) error { return ignore(c.Audiences.List(ctx, nil)) }, "GET", "/v1/audiences", "", ""},
		{"POST /v1/audiences", func(c *Client) error {
			return ignore(c.Audiences.Create(ctx, &CreateAudienceParams{Name: "Newsletter"}))
		}, "POST", "/v1/audiences", "", `{"name":"Newsletter"}`},
		{"GET /v1/audiences/{id}", func(c *Client) error { return ignore(c.Audiences.Get(ctx, "aud_1")) }, "GET", "/v1/audiences/aud_1", "", ""},
		{"PATCH /v1/audiences/{id}", func(c *Client) error {
			return ignore(c.Audiences.Update(ctx, "aud_1", &UpdateAudienceParams{Description: Clear[string]()}))
		}, "PATCH", "/v1/audiences/aud_1", "", `{"description":null}`},
		{"DELETE /v1/audiences/{id}", func(c *Client) error { return ignore(c.Audiences.Delete(ctx, "aud_1")) }, "DELETE", "/v1/audiences/aud_1", "", ""},
		{"POST /v1/audiences/{id}/contacts", func(c *Client) error {
			return ignore(c.Audiences.AddContacts(ctx, "aud_1", &AddAudienceContactsParams{Emails: []string{"you@example.com"}}))
		}, "POST", "/v1/audiences/aud_1/contacts", "", `{"emails":["you@example.com"]}`},
		{"DELETE /v1/audiences/{id}/contacts/{contact_id}", func(c *Client) error { return ignore(c.Audiences.RemoveContact(ctx, "aud_1", "con_1")) },
			"DELETE", "/v1/audiences/aud_1/contacts/con_1", "", ""},

		// Contacts.
		{"GET /v1/contacts", func(c *Client) error {
			return ignore(c.Contacts.List(ctx, &ListContactsParams{AudienceID: "aud_1", Status: "subscribed", Q: "ada"}))
		}, "GET", "/v1/contacts", "audience_id=aud_1&q=ada&status=subscribed", ""},
		{"POST /v1/contacts", func(c *Client) error {
			return ignore(c.Contacts.Create(ctx, &CreateContactParams{Email: "you@example.com", FirstName: "Ada", AudienceIDs: []string{"aud_1"}}))
		}, "POST", "/v1/contacts", "", `{"email":"you@example.com","first_name":"Ada","audience_ids":["aud_1"]}`},
		{"POST /v1/contacts/bulk", func(c *Client) error {
			return ignore(c.Contacts.Bulk(ctx, &BulkContactsParams{Contacts: []ContactInput{{Email: "you@example.com"}}, OnDuplicate: "skip"}))
		}, "POST", "/v1/contacts/bulk", "", `{"contacts":[{"email":"you@example.com"}],"on_duplicate":"skip"}`},
		{"GET /v1/contacts/{id}", func(c *Client) error { return ignore(c.Contacts.Get(ctx, "con_1")) }, "GET", "/v1/contacts/con_1", "", ""},
		{"PATCH /v1/contacts/{id}", func(c *Client) error {
			return ignore(c.Contacts.Update(ctx, "con_1", &UpdateContactParams{FirstName: Set("Ada"), Fields: Clear[map[string]string]()}))
		}, "PATCH", "/v1/contacts/con_1", "", `{"first_name":"Ada","fields":null}`},
		{"DELETE /v1/contacts/{id}", func(c *Client) error { return ignore(c.Contacts.Delete(ctx, "con_1")) }, "DELETE", "/v1/contacts/con_1", "", ""},
		{"POST /v1/contacts/{id}/unsubscribe", func(c *Client) error {
			return ignore(c.Contacts.Unsubscribe(ctx, "con_1", &ContactSubscriptionParams{AudienceID: "aud_1"}))
		}, "POST", "/v1/contacts/con_1/unsubscribe", "", `{"audience_id":"aud_1"}`},
		{"POST /v1/contacts/{id}/resubscribe", func(c *Client) error { return ignore(c.Contacts.Resubscribe(ctx, "con_1", nil)) },
			"POST", "/v1/contacts/con_1/resubscribe", "", `{}`},

		// Broadcasts.
		{"GET /v1/broadcasts", func(c *Client) error { return ignore(c.Broadcasts.List(ctx, nil)) }, "GET", "/v1/broadcasts", "", ""},
		{"POST /v1/broadcasts", func(c *Client) error {
			return ignore(c.Broadcasts.Create(ctx, &CreateBroadcastParams{Name: "December news", AudienceID: "aud_1", Tracking: &Tracking{Clicks: Bool(false)}}))
		}, "POST", "/v1/broadcasts", "", `{"name":"December news","audience_id":"aud_1","tracking":{"clicks":false}}`},
		{"GET /v1/broadcasts/{id}", func(c *Client) error { return ignore(c.Broadcasts.Get(ctx, "bc_1")) }, "GET", "/v1/broadcasts/bc_1", "", ""},
		{"PATCH /v1/broadcasts/{id}", func(c *Client) error {
			return ignore(c.Broadcasts.Update(ctx, "bc_1", &UpdateBroadcastParams{TemplateID: Clear[string](), HTML: Set("<p>Hi</p>"), ReplyTo: Set([]string{"you@example.com"})}))
		}, "PATCH", "/v1/broadcasts/bc_1", "", `{"template_id":null,"html":"<p>Hi</p>","reply_to":["you@example.com"]}`},
		{"DELETE /v1/broadcasts/{id}", func(c *Client) error { return ignore(c.Broadcasts.Delete(ctx, "bc_1")) }, "DELETE", "/v1/broadcasts/bc_1", "", ""},
		{"POST /v1/broadcasts/{id}/send", func(c *Client) error { return ignore(c.Broadcasts.Schedule(ctx, "bc_1", at)) }, "POST", "/v1/broadcasts/bc_1/send", "",
			`{"scheduled_at":"2026-12-24T09:00:00Z"}`},
		{"POST /v1/broadcasts/{id}/cancel", func(c *Client) error { return ignore(c.Broadcasts.Cancel(ctx, "bc_1")) }, "POST", "/v1/broadcasts/bc_1/cancel", "", ""},

		// Webhook endpoints.
		{"GET /v1/webhooks", func(c *Client) error { return ignore(c.Webhooks.List(ctx, nil)) }, "GET", "/v1/webhooks", "", ""},
		{"POST /v1/webhooks", func(c *Client) error {
			return ignore(c.Webhooks.Create(ctx, &CreateWebhookEndpointParams{URL: "https://example.com/hooks", Events: []WebhookEventType{EventEmailBounced}}))
		}, "POST", "/v1/webhooks", "", `{"url":"https://example.com/hooks","events":["email.bounced"]}`},
		{"GET /v1/webhooks/{id}", func(c *Client) error { return ignore(c.Webhooks.Get(ctx, "whe_1")) }, "GET", "/v1/webhooks/whe_1", "", ""},
		{"PATCH /v1/webhooks/{id}", func(c *Client) error {
			return ignore(c.Webhooks.Update(ctx, "whe_1", &UpdateWebhookEndpointParams{Enabled: Bool(false)}))
		}, "PATCH", "/v1/webhooks/whe_1", "", `{"enabled":false}`},
		{"DELETE /v1/webhooks/{id}", func(c *Client) error { return ignore(c.Webhooks.Delete(ctx, "whe_1")) }, "DELETE", "/v1/webhooks/whe_1", "", ""},
		{"POST /v1/webhooks/{id}/rotate-secret", func(c *Client) error { return ignore(c.Webhooks.RotateSecret(ctx, "whe_1")) }, "POST", "/v1/webhooks/whe_1/rotate-secret", "", ""},
		{"POST /v1/webhooks/{id}/test", func(c *Client) error { return ignore(c.Webhooks.Test(ctx, "whe_1")) }, "POST", "/v1/webhooks/whe_1/test", "", ""},
		{"GET /v1/webhooks/{id}/deliveries", func(c *Client) error {
			return ignore(c.Webhooks.Deliveries(ctx, "whe_1", &ListWebhookDeliveriesParams{Status: DeliveryFailed}))
		}, "GET", "/v1/webhooks/whe_1/deliveries", "status=failed", ""},
		{"GET /v1/webhooks/{id}/deliveries/{delivery_id}", func(c *Client) error { return ignore(c.Webhooks.Delivery(ctx, "whe_1", "whd_1")) },
			"GET", "/v1/webhooks/whe_1/deliveries/whd_1", "", ""},
		{"POST /v1/webhooks/{id}/deliveries/{delivery_id}/retry", func(c *Client) error { return ignore(c.Webhooks.RetryDelivery(ctx, "whe_1", "whd_1")) },
			"POST", "/v1/webhooks/whe_1/deliveries/whd_1/retry", "", ""},

		// Suppressions.
		{"GET /v1/suppressions", func(c *Client) error {
			return ignore(c.Suppressions.List(ctx, &ListSuppressionsParams{Reason: SuppressionHardBounce}))
		}, "GET", "/v1/suppressions", "reason=hard_bounce", ""},
		{"POST /v1/suppressions", func(c *Client) error {
			return ignore(c.Suppressions.Add(ctx, &AddSuppressionsParams{Emails: []string{"you@example.com"}, Note: "Asked by phone"}))
		}, "POST", "/v1/suppressions", "", `{"emails":["you@example.com"],"note":"Asked by phone"}`},
		{"GET /v1/suppressions/{id}", func(c *Client) error { return ignore(c.Suppressions.Get(ctx, "you@example.com")) }, "GET", "/v1/suppressions/you%40example.com", "", ""},
		{"DELETE /v1/suppressions/{id}", func(c *Client) error { return ignore(c.Suppressions.Remove(ctx, "sup_1")) }, "DELETE", "/v1/suppressions/sup_1", "", ""},

		// Inbound.
		{"GET /v1/inbound/addresses", func(c *Client) error { return ignore(c.Inbound.Addresses.List(ctx, nil)) }, "GET", "/v1/inbound/addresses", "", ""},
		{"POST /v1/inbound/addresses", func(c *Client) error {
			return ignore(c.Inbound.Addresses.Create(ctx, &CreateInboundAddressParams{Address: "support@inbound.example.com", ForwardTo: "you@example.com"}))
		}, "POST", "/v1/inbound/addresses", "", `{"address":"support@inbound.example.com","forward_to":"you@example.com"}`},
		{"GET /v1/inbound/addresses/{id}", func(c *Client) error { return ignore(c.Inbound.Addresses.Get(ctx, "ina_1")) }, "GET", "/v1/inbound/addresses/ina_1", "", ""},
		{"PATCH /v1/inbound/addresses/{id}", func(c *Client) error {
			return ignore(c.Inbound.Addresses.Update(ctx, "ina_1", &UpdateInboundAddressParams{ForwardTo: Clear[string]()}))
		}, "PATCH", "/v1/inbound/addresses/ina_1", "", `{"forward_to":null}`},
		{"DELETE /v1/inbound/addresses/{id}", func(c *Client) error { return ignore(c.Inbound.Addresses.Delete(ctx, "ina_1")) }, "DELETE", "/v1/inbound/addresses/ina_1", "", ""},
		{"GET /v1/inbound/emails", func(c *Client) error {
			return ignore(c.Inbound.Emails.List(ctx, &ListInboundEmailsParams{Unread: Bool(true)}))
		}, "GET", "/v1/inbound/emails", "unread=true", ""},
		{"GET /v1/inbound/emails/{id}", func(c *Client) error { return ignore(c.Inbound.Emails.Get(ctx, "inm_1")) }, "GET", "/v1/inbound/emails/inm_1", "", ""},
		{"POST /v1/inbound/emails/{id}/read", func(c *Client) error { return ignore(c.Inbound.Emails.MarkRead(ctx, "inm_1")) }, "POST", "/v1/inbound/emails/inm_1/read", "", ""},
	}
}

func TestEveryOperationIsCovered(t *testing.T) {
	covered := map[string]bool{}
	for _, c := range operationCases() {
		covered[c.op] = true
	}
	if len(operations) != 70 {
		t.Fatalf("the OpenAPI document has 70 operations, the list has %d", len(operations))
	}
	for _, op := range operations {
		if !covered[op] {
			t.Errorf("no test for %s", op)
		}
	}
}

func TestEveryOperationSendsTheRightRequest(t *testing.T) {
	for _, tc := range operationCases() {
		t.Run(tc.op, func(t *testing.T) {
			api := newFakeAPI(t)
			if err := tc.call(api.client()); err != nil {
				t.Fatal(err)
			}
			calls := api.Calls()
			if len(calls) != 1 {
				t.Fatalf("calls = %d", len(calls))
			}
			got := calls[0]
			if got.Method != tc.method || got.Path != tc.path || got.Query.Encode() != tc.query {
				t.Errorf("got %s %s?%s, want %s %s?%s", got.Method, got.Path, got.Query.Encode(), tc.method, tc.path, tc.query)
			}
			if tc.body == "" {
				if len(got.Body) != 0 {
					t.Errorf("unexpected body %s", got.Body)
				}
				if got.Header.Get("Content-Type") != "" {
					t.Errorf("Content-Type set without a body")
				}
				return
			}
			var gotBody, wantBody any
			if err := json.Unmarshal(got.Body, &gotBody); err != nil {
				t.Fatalf("body is not JSON: %s", got.Body)
			}
			if err := json.Unmarshal([]byte(tc.body), &wantBody); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(gotBody, wantBody) {
				t.Errorf("body = %s\nwant   %s", got.Body, tc.body)
			}
		})
	}
}

func TestManagementAnswersDecode(t *testing.T) {
	api := newFakeAPI(t,
		answer(201, map[string]any{
			"id": "dom_1", "name": "example.com", "purpose": "sending", "status": "pending", "created_at": "2026-12-08T10:00:00.000Z",
			"last_checked_at": nil, "verified_at": nil, "mail_from_domain": "mail.example.com",
			"dmarc": map[string]any{"found": false, "record": nil, "parent": nil},
			"ses":   map[string]any{"identity_status": nil, "dkim_status": "PENDING", "mail_from_status": nil},
			"records": []any{map[string]any{"purpose": "mail_from_mx", "type": "MX", "name": "mail.example.com", "value": "feedback-smtp.us-east-1.amazonses.com",
				"priority": 10, "required": true, "status": "pending", "last_checked_at": nil}},
		}),
		answer(201, map[string]any{"id": "whe_1", "url": "https://example.com/hooks", "events": []string{"email.bounced"}, "enabled": true, "secret": "whsec_abc", "created_at": "2026-12-08T10:00:00.000Z", "updated_at": "2026-12-08T10:00:00.000Z"}),
		answer(200, map[string]any{"id": "whd_1", "endpoint_id": "whe_1", "event_type": "email.bounced", "status": "failed", "attempts": 3, "response_status": 500, "duration_ms": nil, "payload": map[string]any{"id": "evt_1"}, "response_body": "oops", "created_at": "2026-12-08T10:00:00.000Z"}),
		answer(200, map[string]any{"from": "2026-12-01", "to": "2026-12-07", "tag": nil, "totals": map[string]any{"sent": 10, "opened": map[string]any{"unique": 4}, "rates": map[string]any{"delivery": 0.9, "open": nil}},
			"days": []any{map[string]any{"day": "2026-12-01", "sent": 2}}}),
	)
	c := api.client()

	domain, err := c.Domains.Create(ctx, &CreateDomainParams{Name: "example.com"})
	if err != nil || domain.Status != DomainStatusPending || domain.SES.DkimStatus != "PENDING" || *domain.Records[0].Priority != 10 || domain.VerifiedAt != nil {
		t.Errorf("domain: %+v, %v", domain, err)
	}
	endpoint, err := c.Webhooks.Create(ctx, &CreateWebhookEndpointParams{URL: "https://example.com/hooks"})
	if err != nil || endpoint.Secret != "whsec_abc" || endpoint.Events[0] != EventEmailBounced {
		t.Errorf("endpoint: %+v, %v", endpoint, err)
	}
	delivery, err := c.Webhooks.Delivery(ctx, "whe_1", "whd_1")
	if err != nil || *delivery.ResponseStatus != 500 || delivery.DurationMs != nil || string(delivery.Payload) != `{"id":"evt_1"}` {
		t.Errorf("delivery: %+v, %v", delivery, err)
	}
	stats, err := c.Analytics.Get(ctx, nil)
	if err != nil || stats.Totals.Sent != 10 || stats.Totals.Opened.Unique != 4 || *stats.Totals.Rates.Delivery != 0.9 || stats.Totals.Rates.Open != nil || stats.Days[0].Sent != 2 {
		t.Errorf("analytics: %+v, %v", stats, err)
	}
}

func TestNullableEncodesSetClearAndLeftOut(t *testing.T) {
	params := UpdateBroadcastParams{From: Set("Acme <news@example.com>"), AudienceID: Clear[string]()}
	encoded, err := encodeJSON(params)
	if err != nil {
		t.Fatal(err)
	}
	if string(encoded) != `{"from":"Acme <news@example.com>","audience_id":null}` {
		t.Errorf("encoded = %s", encoded)
	}
	if v, ok := Set("x").Value(); !ok || v != "x" {
		t.Error("Set value")
	}
	if _, ok := Clear[string]().Value(); ok {
		t.Error("Clear value")
	}
}
