package mailxoft

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"
)

const webhookSecret = "whsec_test_secret"

var deliveredEvent = `{"id":"evt_01","type":"email.delivered","created_at":"2026-12-08T10:15:30.000Z",` +
	`"data":{"email_id":"em_01","from":"Acme <no-reply@example.com>","to":["you@example.com"],"subject":"Hi","tags":{},"smtp_response":"250 OK"}}`

// sign builds a Mailxoft-Signature header the way the server does.
func sign(payload string, timestamp int64, secret string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	fmt.Fprintf(mac, "%d.%s", timestamp, payload)
	return fmt.Sprintf("t=%d,v1=%s", timestamp, hex.EncodeToString(mac.Sum(nil)))
}

func webhookFailure(t *testing.T, err error) *WebhookError {
	t.Helper()
	var webhookErr *WebhookError
	if !errors.As(err, &webhookErr) {
		t.Fatalf("want *WebhookError, got %T: %v", err, err)
	}
	return webhookErr
}

func TestVerifyWebhookReturnsTheTypedEvent(t *testing.T) {
	now := time.Now().Unix()
	event, err := VerifyWebhook([]byte(deliveredEvent), sign(deliveredEvent, now, webhookSecret), webhookSecret)
	if err != nil {
		t.Fatal(err)
	}
	if event.ID != "evt_01" || event.Type != EventEmailDelivered || event.Email == nil || event.Email.EmailID != "em_01" || event.Email.SMTPResponse != "250 OK" {
		t.Errorf("event = %+v, data = %+v", event, event.Email)
	}
	if !event.CreatedAt.Equal(time.Date(2026, 12, 8, 10, 15, 30, 0, time.UTC)) || event.Received != nil {
		t.Errorf("created_at %v, received %v", event.CreatedAt, event.Received)
	}
	// The same check through the client, which needs no API call.
	if _, err := New().Webhooks.Verify([]byte(deliveredEvent), sign(deliveredEvent, now, webhookSecret), webhookSecret); err != nil {
		t.Error(err)
	}
}

func TestVerifyWebhookTypesEveryKindOfData(t *testing.T) {
	opened := `{"id":"evt_02","type":"email.opened","created_at":"2026-12-08T10:20:00.000Z","data":{"email_id":"em_01","from":"a@example.com","to":[],"subject":"Hi","tags":{},` +
		`"open":{"at":"2026-12-08T10:20:00.000Z","user_agent":"Mozilla/5.0","machine":true},` +
		`"tracking":{"opens":{"enabled":true,"count":3,"machine_count":1,"first_at":"2026-12-08T10:16:00.000Z","last_at":"2026-12-08T10:20:00.000Z"},"clicks":{"enabled":true,"count":0,"machine_count":0,"first_at":null,"last_at":null}}}}`
	received := `{"id":"evt_03","type":"email.received","created_at":"2026-12-08T10:00:00.000Z","data":{"id":"inm_01","from":"Sender <sender@example.org>","to":["support@inbound.example.com"],"cc":[],` +
		`"subject":"Help","text":"Hello","html":null,"html_url":"https://mail.example.com/files/x","attachments":[{"filename":"invoice.pdf","content_type":"application/pdf","size":48213,"url":"https://mail.example.com/files/y"}],` +
		`"spam_verdict":"pass","virus_verdict":null,"received_at":"2026-12-08T10:00:00.000Z"}}`
	unsubscribed := `{"id":"evt_04","type":"contact.unsubscribed","created_at":"2026-12-08T10:20:00.000Z","data":{"contact_id":"con_01","email":"you@example.com","audience_id":null,"broadcast_id":"bc_01","email_id":null,"source":"one_click"}}`
	now := time.Now().Unix()

	event, err := VerifyWebhook([]byte(opened), sign(opened, now, webhookSecret), webhookSecret)
	if err != nil || !event.Email.Open.Machine || event.Email.Tracking.Opens.Count != 3 || event.Email.Tracking.Clicks.FirstAt != nil {
		t.Errorf("opened: %+v, %v", event, err)
	}
	event, err = VerifyWebhook([]byte(received), sign(received, now, webhookSecret), webhookSecret)
	if err != nil || event.Received.ID != "inm_01" || event.Received.HTML != "" || event.Received.Attachments[0].Size != 48213 || event.Received.VirusVerdict != "" || event.Email != nil {
		t.Errorf("received: %+v, %v", event.Received, err)
	}
	event, err = VerifyWebhook([]byte(unsubscribed), sign(unsubscribed, now, webhookSecret), webhookSecret)
	if err != nil || event.Unsubscribed.Source != "one_click" || event.Unsubscribed.AudienceID != "" || event.Unsubscribed.BroadcastID != "bc_01" {
		t.Errorf("unsubscribed: %+v, %v", event.Unsubscribed, err)
	}
}

func TestVerifyWebhookAcceptsAnyMatchingV1(t *testing.T) {
	now := time.Now().Unix()
	good := sign(deliveredEvent, now, webhookSecret)
	other := sign(deliveredEvent, now, "whsec_other")
	header := other + ",v1=" + strings.Split(good, "v1=")[1]
	if _, err := VerifyWebhook([]byte(deliveredEvent), header, webhookSecret); err != nil {
		t.Error(err)
	}
}

func TestVerifyWebhookRefusesBadRequests(t *testing.T) {
	now := time.Now().Unix()
	notAnEvent := `{"hello":"world"}`
	cases := []struct {
		name    string
		payload string
		header  string
		want    WebhookErrorCode
	}{
		{"wrong secret", deliveredEvent, sign(deliveredEvent, now, "whsec_other"), WebhookInvalidSignature},
		{"changed body", strings.Replace(deliveredEvent, "em_01", "em_02", 1), sign(deliveredEvent, now, webhookSecret), WebhookInvalidSignature},
		{"old timestamp", deliveredEvent, sign(deliveredEvent, now-301, webhookSecret), WebhookTimestampOutOfRange},
		{"future timestamp", deliveredEvent, sign(deliveredEvent, now+301, webhookSecret), WebhookTimestampOutOfRange},
		{"missing header", deliveredEvent, "", WebhookMissingSignature},
		{"malformed header", deliveredEvent, "t=abc,v1=xyz", WebhookInvalidSignature},
		{"no v1", deliveredEvent, fmt.Sprintf("t=%d", now), WebhookInvalidSignature},
		{"not an event", notAnEvent, sign(notAnEvent, now, webhookSecret), WebhookInvalidPayload},
		{"not JSON", "hello", sign("hello", now, webhookSecret), WebhookInvalidPayload},
	}
	for _, tc := range cases {
		_, err := VerifyWebhook([]byte(tc.payload), tc.header, webhookSecret)
		if got := webhookFailure(t, err); got.Code != tc.want {
			t.Errorf("%s: code %s, want %s", tc.name, got.Code, tc.want)
		}
	}
}

func TestVerifyWebhookToleranceAndSecret(t *testing.T) {
	old := time.Now().Unix() - 600
	if _, err := VerifyWebhookWithTolerance([]byte(deliveredEvent), sign(deliveredEvent, old, webhookSecret), webhookSecret, 15*time.Minute); err != nil {
		t.Errorf("a wider tolerance refused a 10 minute old event: %v", err)
	}
	_, err := VerifyWebhook([]byte(deliveredEvent), sign(deliveredEvent, time.Now().Unix(), webhookSecret), "")
	var webhookErr *WebhookError
	if err == nil || errors.As(err, &webhookErr) || !strings.Contains(err.Error(), "secret is required") {
		t.Errorf("an empty secret must be a plain error: %v", err)
	}
}
