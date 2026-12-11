package mailxoft

import (
	"context"
	"net/http"
	"time"
)

// EmailStatus is where an email is in its life.
type EmailStatus string

const (
	EmailStatusQueued          EmailStatus = "queued"
	EmailStatusScheduled       EmailStatus = "scheduled"
	EmailStatusSending         EmailStatus = "sending"
	EmailStatusSent            EmailStatus = "sent"
	EmailStatusDelivered       EmailStatus = "delivered"
	EmailStatusBounced         EmailStatus = "bounced"
	EmailStatusComplained      EmailStatus = "complained"
	EmailStatusRejected        EmailStatus = "rejected"
	EmailStatusFailed          EmailStatus = "failed"
	EmailStatusCanceled        EmailStatus = "canceled"
	EmailStatusDeliveryDelayed EmailStatus = "delivery_delayed"
	EmailStatusSuppressed      EmailStatus = "suppressed"
)

// Attachment is a file sent with an email.
type Attachment struct {
	Filename string `json:"filename"`
	// Content is the file itself. It is sent base64 encoded.
	Content     []byte `json:"content"`
	ContentType string `json:"content_type,omitempty"`
}

// Tracking turns open and click tracking on or off. A nil flag uses the default.
type Tracking struct {
	Opens  *bool `json:"opens,omitempty"`
	Clicks *bool `json:"clicks,omitempty"`
}

// SendEmailParams is the body of POST /v1/emails. Send HTML and/or Text, or a
// Template with Variables. Addresses are you@example.com or Name <you@example.com>.
type SendEmailParams struct {
	From    string   `json:"from"`
	To      []string `json:"to"`
	Cc      []string `json:"cc,omitempty"`
	Bcc     []string `json:"bcc,omitempty"`
	ReplyTo []string `json:"reply_to,omitempty"`
	// Subject is required unless you send a template. With a template, it replaces the template's subject.
	Subject string `json:"subject,omitempty"`
	HTML    string `json:"html,omitempty"`
	Text    string `json:"text,omitempty"`
	// Template is the slug of a saved template, e.g. password-reset. Send it instead of HTML and Text.
	Template string `json:"template,omitempty"`
	// Variables are values for the template. Missing ones render as empty text.
	Variables map[string]any `json:"variables,omitempty"`
	// Attachments: up to 20 files, at most 25 MB in total.
	Attachments []Attachment      `json:"attachments,omitempty"`
	Headers     map[string]string `json:"headers,omitempty"`
	Tags        map[string]string `json:"tags,omitempty"`
	// ScheduledAt is ISO 8601 with an offset, e.g. 2026-12-10T09:00:00+05:30
	// (time.Format(time.RFC3339)). A future time, at most 30 days ahead, saves
	// the email as scheduled.
	ScheduledAt string `json:"scheduled_at,omitempty"`
	// Tracking for this email. Sign-in and secret emails are never tracked.
	Tracking *Tracking `json:"tracking,omitempty"`
}

// SendEmailResponse is the answer of Send.
type SendEmailResponse struct {
	ID     string      `json:"id"`
	Status EmailStatus `json:"status"`
	// Suppressed lists addresses dropped because they are on the suppression list.
	Suppressed []string `json:"suppressed,omitempty"`
	// Warnings, only with a test key: what a live key would refuse the email for,
	// e.g. a from domain that is not verified yet.
	Warnings []string `json:"warnings,omitempty"`
}

// BatchSendResponse has one answer per email, in the order of the request.
type BatchSendResponse struct {
	Data []SendEmailResponse `json:"data"`
}

// EngagementTotals are the opens or clicks of one email.
type EngagementTotals struct {
	// Enabled is whether tracking was on for the email.
	Enabled bool `json:"enabled"`
	// Count includes MachineCount.
	Count int `json:"count"`
	// MachineCount counts opens or clicks that look automatic (privacy proxies, link scanners).
	MachineCount int        `json:"machine_count"`
	FirstAt      *time.Time `json:"first_at"`
	LastAt       *time.Time `json:"last_at"`
}

// EmailTracking holds an email's open and click totals.
type EmailTracking struct {
	Opens  EngagementTotals `json:"opens"`
	Clicks EngagementTotals `json:"clicks"`
}

// EmailError says why an email failed.
type EmailError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// EmailSummary is an email in a list.
type EmailSummary struct {
	ID          string            `json:"id"`
	From        string            `json:"from"`
	To          []string          `json:"to"`
	Cc          []string          `json:"cc"`
	Bcc         []string          `json:"bcc"`
	ReplyTo     []string          `json:"reply_to"`
	Subject     string            `json:"subject"`
	Status      EmailStatus       `json:"status"`
	Tags        map[string]string `json:"tags"`
	IsTest      bool              `json:"is_test"`
	ScheduledAt *time.Time        `json:"scheduled_at"`
	SentAt      *time.Time        `json:"sent_at"`
	LastEventAt *time.Time        `json:"last_event_at"`
	CreatedAt   time.Time         `json:"created_at"`
	Error       *EmailError       `json:"error"`
	Tracking    EmailTracking     `json:"tracking"`
}

// EmailAttachment describes a file sent with an email.
type EmailAttachment struct {
	Filename    string `json:"filename"`
	ContentType string `json:"content_type"`
	Size        int64  `json:"size"`
}

// EmailRecipient is one address of an email and its status.
type EmailRecipient struct {
	Email string `json:"email"`
	// Type is to, cc or bcc.
	Type   string `json:"type"`
	Status string `json:"status"`
}

// EmailEvent is one step in an email's timeline, e.g. delivered or opened.
type EmailEvent struct {
	ID         string         `json:"id"`
	Type       string         `json:"type"`
	Recipient  string         `json:"recipient"`
	Data       map[string]any `json:"data"`
	OccurredAt time.Time      `json:"occurred_at"`
}

// EmailDetail is one email with its body, recipients and events.
type EmailDetail struct {
	EmailSummary
	HTML        string            `json:"html"`
	Text        string            `json:"text"`
	Headers     map[string]string `json:"headers"`
	Attachments []EmailAttachment `json:"attachments"`
	Recipients  []EmailRecipient  `json:"recipients"`
	// Events are oldest first.
	Events []EmailEvent `json:"events"`
}

// ListEmailsParams filters GET /v1/emails. Newest emails come first.
type ListEmailsParams struct {
	Limit  int
	Cursor string
	Status EmailStatus
	// Tag is name:value, e.g. type:auth.
	Tag string
	// FromDate keeps emails created at or after this date or time, e.g. 2026-12-01.
	FromDate string
	// Opened: true for opened at least once, false for tracked and never opened.
	Opened *bool
	// Clicked: true for at least one click, false for tracked and never clicked.
	Clicked *bool
}

func (p *ListEmailsParams) query() query {
	if p == nil {
		return query{}
	}
	q := newQuery(p.Limit, p.Cursor)
	q.set("status", string(p.Status))
	q.set("tag", p.Tag)
	q.set("from_date", p.FromDate)
	q.setBool("opened", p.Opened)
	q.setBool("clicked", p.Clicked)
	return q
}

// EmailOpen is one open of an email. IP addresses are never stored.
type EmailOpen struct {
	// ID is the event ID, also the webhook event ID.
	ID        string    `json:"id"`
	At        time.Time `json:"at"`
	UserAgent string    `json:"user_agent"`
	// Machine is true when it looks automatic.
	Machine bool `json:"machine"`
}

// EmailClick is one link click of an email.
type EmailClick struct {
	ID        string    `json:"id"`
	At        time.Time `json:"at"`
	UserAgent string    `json:"user_agent"`
	Machine   bool      `json:"machine"`
	// URL is the link that was clicked.
	URL string `json:"url"`
}

// UpdateEmailParams is the body of PATCH /v1/emails/{id}.
type UpdateEmailParams struct {
	// ScheduledAt is the new send time, ISO 8601 with an offset, at most 30 days ahead.
	ScheduledAt string `json:"scheduled_at"`
}

// UpdateEmailResponse is the answer of Update and Reschedule.
type UpdateEmailResponse struct {
	ID          string      `json:"id"`
	Status      EmailStatus `json:"status"`
	ScheduledAt time.Time   `json:"scheduled_at"`
}

// CancelEmailResponse is the answer of Cancel.
type CancelEmailResponse struct {
	ID     string      `json:"id"`
	Status EmailStatus `json:"status"`
}

// EmailsService sends and reads emails.
type EmailsService struct {
	http *transport
}

// Send sends one email. POST /v1/emails. It answers right away with status
// queued (or scheduled). Every send carries an Idempotency-Key, so retries
// never send twice; see WithIdempotencyKey.
func (s *EmailsService) Send(ctx context.Context, params *SendEmailParams, opts ...RequestOption) (*SendEmailResponse, error) {
	out := new(SendEmailResponse)
	err := s.http.do(ctx, request{
		method:         http.MethodPost,
		path:           "/emails",
		body:           orEmpty(params),
		idempotencyKey: idempotencyKey(opts),
	}, out)
	return result(out, err)
}

// Batch sends up to 100 emails. POST /v1/emails/batch. If one is refused, none
// are sent. The batch counts as one request toward the requests per second limit.
func (s *EmailsService) Batch(ctx context.Context, emails []SendEmailParams, opts ...RequestOption) (*BatchSendResponse, error) {
	if emails == nil {
		emails = []SendEmailParams{}
	}
	out := new(BatchSendResponse)
	err := s.http.do(ctx, request{
		method:         http.MethodPost,
		path:           "/emails/batch",
		body:           emails,
		idempotencyKey: idempotencyKey(opts),
	}, out)
	return result(out, err)
}

// Get returns one email with its body, recipients and events. GET /v1/emails/{id}.
func (s *EmailsService) Get(ctx context.Context, id string) (*EmailDetail, error) {
	out := new(EmailDetail)
	err := s.http.do(ctx, request{method: http.MethodGet, path: itemPath("emails", id, "")}, out)
	return result(out, err)
}

// List returns one page of emails, newest first. GET /v1/emails.
func (s *EmailsService) List(ctx context.Context, params *ListEmailsParams) (*Page[EmailSummary], error) {
	return listPage[EmailSummary](ctx, s.http, "/emails", params.query())
}

// ListAll walks every email that matches the filters, fetching pages as it goes.
func (s *EmailsService) ListAll(ctx context.Context, params *ListEmailsParams) *Iter[EmailSummary] {
	p := ListEmailsParams{}
	if params != nil {
		p = *params
	}
	return newIter(ctx, p.Cursor, func(ctx context.Context, cursor string) (*Page[EmailSummary], error) {
		p.Cursor = cursor
		return s.List(ctx, &p)
	})
}

// Opens returns one page of the email's opens, newest first. GET /v1/emails/{id}/opens.
func (s *EmailsService) Opens(ctx context.Context, id string, params *ListParams) (*Page[EmailOpen], error) {
	return listPage[EmailOpen](ctx, s.http, itemPath("emails", id, "/opens"), newQuery(listParams(params)))
}

// Clicks returns one page of the email's link clicks, newest first. GET /v1/emails/{id}/clicks.
func (s *EmailsService) Clicks(ctx context.Context, id string, params *ListParams) (*Page[EmailClick], error) {
	return listPage[EmailClick](ctx, s.http, itemPath("emails", id, "/clicks"), newQuery(listParams(params)))
}

// Update moves an email that is still scheduled to a new send time.
// PATCH /v1/emails/{id}. Other statuses fail with email_not_reschedulable.
func (s *EmailsService) Update(ctx context.Context, id string, params *UpdateEmailParams) (*UpdateEmailResponse, error) {
	out := new(UpdateEmailResponse)
	err := s.http.do(ctx, request{method: http.MethodPatch, path: itemPath("emails", id, ""), body: orEmpty(params)}, out)
	return result(out, err)
}

// Reschedule is Update with a time.Time.
func (s *EmailsService) Reschedule(ctx context.Context, id string, at time.Time) (*UpdateEmailResponse, error) {
	return s.Update(ctx, id, &UpdateEmailParams{ScheduledAt: at.Format(time.RFC3339)})
}

// Cancel cancels an email that is still scheduled. DELETE /v1/emails/{id}.
//
// If a try got no answer, it may have canceled the email anyway, and the retry
// then fails with email_not_cancelable. In that case the email is fetched, and
// the call succeeds when it is canceled.
func (s *EmailsService) Cancel(ctx context.Context, id string) (*CancelEmailResponse, error) {
	out := new(CancelEmailResponse)
	err := s.http.do(ctx, request{
		method: http.MethodDelete,
		path:   itemPath("emails", id, ""),
		afterLostAnswer: func(ctx context.Context, err *Error) bool {
			if err.Code != CodeEmailNotCancelable {
				return false
			}
			// If this check fails too, the original error is the clearer one to return.
			email, getErr := s.Get(ctx, id)
			if getErr != nil || email.Status != EmailStatusCanceled {
				return false
			}
			*out = CancelEmailResponse{ID: email.ID, Status: EmailStatusCanceled}
			return true
		},
	}, out)
	return result(out, err)
}
