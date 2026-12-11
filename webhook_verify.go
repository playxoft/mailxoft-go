package mailxoft

// Mailxoft signs every webhook with
//
//	Mailxoft-Signature: t=<unix seconds>,v1=<hex HMAC-SHA256 of "<t>.<raw body>">
//
// keyed with the endpoint secret (whsec_...) as UTF-8 text.

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// WebhookSignatureHeader is the header that carries the signature.
const WebhookSignatureHeader = "Mailxoft-Signature"

// DefaultWebhookTolerance is how far a signature timestamp may be from now.
const DefaultWebhookTolerance = 5 * time.Minute

// WebhookEvent is a verified webhook payload. Data holds the raw data object;
// Email, Received or Unsubscribed holds it decoded, by Type.
type WebhookEvent struct {
	// ID is the event ID. It stays the same on retries and replays: use it to drop duplicates.
	ID   string           `json:"id"`
	Type WebhookEventType `json:"type"`
	// CreatedAt is when the event happened.
	CreatedAt time.Time       `json:"created_at"`
	Data      json.RawMessage `json:"data"`

	// Email is set for the email.* events about sent emails.
	Email *EmailWebhookData `json:"-"`
	// Received is set for email.received (inbound email).
	Received *EmailReceivedWebhookData `json:"-"`
	// Unsubscribed is set for contact.unsubscribed.
	Unsubscribed *ContactUnsubscribedWebhookData `json:"-"`
}

// UnmarshalJSON reads an event and decodes its data by type.
func (e *WebhookEvent) UnmarshalJSON(b []byte) error {
	type plain WebhookEvent
	var p plain
	if err := json.Unmarshal(b, &p); err != nil {
		return err
	}
	*e = WebhookEvent(p)
	if len(e.Data) == 0 || string(e.Data) == "null" {
		return nil
	}
	switch {
	case e.Type == EventEmailReceived:
		e.Received = new(EmailReceivedWebhookData)
		return json.Unmarshal(e.Data, e.Received)
	case e.Type == EventContactUnsubscribed:
		e.Unsubscribed = new(ContactUnsubscribedWebhookData)
		return json.Unmarshal(e.Data, e.Unsubscribed)
	case strings.HasPrefix(string(e.Type), "email."):
		e.Email = new(EmailWebhookData)
		return json.Unmarshal(e.Data, e.Email)
	}
	return nil
}

// EmailWebhookData is the data of the email.* events about sent emails.
type EmailWebhookData struct {
	EmailID string            `json:"email_id"`
	From    string            `json:"from"`
	To      []string          `json:"to"`
	Subject string            `json:"subject"`
	Tags    map[string]string `json:"tags"`
	// Recipients are the addresses the event is about, when SES says which.
	Recipients []string `json:"recipients,omitempty"`
	// Bounce is set for email.bounced. A hard bounce puts the address on the suppression list.
	Bounce *WebhookBounce `json:"bounce,omitempty"`
	// Complaint is set for email.complained.
	Complaint *WebhookComplaint `json:"complaint,omitempty"`
	// SMTPResponse is set for email.delivered.
	SMTPResponse string `json:"smtp_response,omitempty"`
	// Open is set for email.opened.
	Open *WebhookOpen `json:"open,omitempty"`
	// Click is set for email.clicked.
	Click *WebhookClick `json:"click,omitempty"`
	// Tracking is the email's running totals, this event included (email.opened and email.clicked).
	Tracking *EmailTracking `json:"tracking,omitempty"`
	// Test is true for events sent with the dashboard's "Send test" button.
	Test bool `json:"test,omitempty"`
}

// WebhookBounce describes a bounce.
type WebhookBounce struct {
	// Type is hard or soft.
	Type    string `json:"type"`
	SubType string `json:"sub_type"`
	Message string `json:"message"`
}

// WebhookComplaint describes a spam complaint.
type WebhookComplaint struct {
	FeedbackType string `json:"feedback_type"`
}

// WebhookOpen describes an open: when, the app, and whether it looks automatic.
type WebhookOpen struct {
	At        time.Time `json:"at"`
	UserAgent string    `json:"user_agent"`
	Machine   bool      `json:"machine"`
}

// WebhookClick describes a link click.
type WebhookClick struct {
	At        time.Time `json:"at"`
	Link      string    `json:"link"`
	UserAgent string    `json:"user_agent"`
	Machine   bool      `json:"machine"`
}

// EmailReceivedWebhookData is the data of email.received. Links work for 7 days.
type EmailReceivedWebhookData struct {
	// ID is the inbound email ID (inm_...).
	ID   string `json:"id"`
	From string `json:"from"`
	// To starts with the address this copy was delivered to, then the other To recipients.
	To      []string `json:"to"`
	Cc      []string `json:"cc"`
	Subject string   `json:"subject"`
	Text    string   `json:"text"`
	// HTML is empty when it was over 50 KB: download it from HTMLURL.
	HTML        string               `json:"html"`
	HTMLURL     string               `json:"html_url"`
	Attachments []ReceivedAttachment `json:"attachments"`
	// SpamVerdict and VirusVerdict are pass, fail, gray or processing_failed
	// (Amazon SES scans), and empty for mail received through Cloudflare Email Routing.
	SpamVerdict  string    `json:"spam_verdict"`
	VirusVerdict string    `json:"virus_verdict"`
	ReceivedAt   time.Time `json:"received_at"`
	Test         bool      `json:"test,omitempty"`
}

// ReceivedAttachment is a file of an inbound email, with a signed download link.
type ReceivedAttachment struct {
	Filename    string `json:"filename"`
	ContentType string `json:"content_type"`
	Size        int64  `json:"size"`
	URL         string `json:"url"`
}

// ContactUnsubscribedWebhookData is the data of contact.unsubscribed. Test
// events carry only Test, so check it before you use the other fields.
type ContactUnsubscribedWebhookData struct {
	ContactID string `json:"contact_id"`
	Email     string `json:"email"`
	// AudienceID is the audience the contact left, or empty when they left every email of the workspace.
	AudienceID string `json:"audience_id"`
	// BroadcastID is the broadcast whose unsubscribe link or button was used, if any.
	BroadcastID string `json:"broadcast_id"`
	// EmailID is that broadcast's email to the contact, if it is still in the logs.
	EmailID string `json:"email_id"`
	// Source is page (the hosted unsubscribe page) or one_click (the mail app's button).
	Source string `json:"source"`
	Test   bool   `json:"test,omitempty"`
}

// VerifyWebhook checks the Mailxoft-Signature header against the raw body and
// returns the parsed event. Pass the body exactly as received, before any JSON
// parsing, and the header value, e.g. r.Header.Get(mailxoft.WebhookSignatureHeader).
//
// It returns a *WebhookError when the request did not come from Mailxoft or is
// more than 5 minutes old (answer 400 for it), and a plain error when secret is empty.
func VerifyWebhook(payload []byte, signatureHeader, secret string) (*WebhookEvent, error) {
	return verifyWebhook(payload, signatureHeader, secret, DefaultWebhookTolerance, time.Now())
}

// VerifyWebhookWithTolerance is VerifyWebhook with another limit on the signature's age.
func VerifyWebhookWithTolerance(payload []byte, signatureHeader, secret string, tolerance time.Duration) (*WebhookEvent, error) {
	return verifyWebhook(payload, signatureHeader, secret, tolerance, time.Now())
}

func verifyWebhook(payload []byte, header, secret string, tolerance time.Duration, now time.Time) (*WebhookEvent, error) {
	if secret == "" {
		return nil, errors.New("mailxoft: the webhook signing secret is required")
	}
	if strings.TrimSpace(header) == "" {
		return nil, &WebhookError{Code: WebhookMissingSignature, Message: "The Mailxoft-Signature header is missing."}
	}

	timestamp := int64(-1)
	var signatures [][]byte
	for _, part := range strings.Split(header, ",") {
		name, value, _ := strings.Cut(strings.TrimSpace(part), "=")
		switch name {
		case "t":
			if seconds, err := strconv.ParseInt(value, 10, 64); err == nil && seconds >= 0 && isDigits(value) {
				timestamp = seconds
			}
		case "v1":
			if len(value) == 64 {
				if signature, err := hex.DecodeString(value); err == nil {
					signatures = append(signatures, signature)
				}
			}
		}
	}
	if timestamp < 0 || len(signatures) == 0 {
		return nil, &WebhookError{Code: WebhookInvalidSignature, Message: "The Mailxoft-Signature header is malformed."}
	}

	age := now.Unix() - timestamp
	if age < 0 {
		age = -age
	}
	if age > int64(tolerance/time.Second) {
		return nil, &WebhookError{
			Code:    WebhookTimestampOutOfRange,
			Message: fmt.Sprintf("The signature timestamp is more than %d seconds away from now.", int64(tolerance/time.Second)),
		}
	}

	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(strconv.FormatInt(timestamp, 10) + "."))
	mac.Write(payload)
	expected := mac.Sum(nil)
	valid := false
	// hmac.Equal compares in constant time. Several v1 values are allowed: any match is enough.
	for _, signature := range signatures {
		if hmac.Equal(signature, expected) {
			valid = true
			break
		}
	}
	if !valid {
		return nil, &WebhookError{Code: WebhookInvalidSignature, Message: "The signature does not match the body."}
	}

	event := new(WebhookEvent)
	if err := json.Unmarshal(payload, event); err != nil {
		return nil, &WebhookError{Code: WebhookInvalidPayload, Message: "The body is not a Mailxoft webhook event."}
	}
	if event.ID == "" || event.Type == "" || event.CreatedAt.IsZero() || !bytes.HasPrefix(bytes.TrimSpace(event.Data), []byte("{")) {
		return nil, &WebhookError{Code: WebhookInvalidPayload, Message: "The body is not a Mailxoft webhook event."}
	}
	return event, nil
}

func isDigits(s string) bool {
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return s != ""
}
