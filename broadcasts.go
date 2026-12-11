package mailxoft

import (
	"context"
	"net/http"
	"time"
)

// BroadcastStatus is where a broadcast is in its life.
type BroadcastStatus string

const (
	BroadcastStatusDraft     BroadcastStatus = "draft"
	BroadcastStatusScheduled BroadcastStatus = "scheduled"
	BroadcastStatusSending   BroadcastStatus = "sending"
	BroadcastStatusPaused    BroadcastStatus = "paused"
	BroadcastStatusSent      BroadcastStatus = "sent"
	BroadcastStatusCanceled  BroadcastStatus = "canceled"
	BroadcastStatusFailed    BroadcastStatus = "failed"
)

// BroadcastStats counts what happened to a broadcast's emails.
type BroadcastStats struct {
	Recipients   int `json:"recipients"`
	Pending      int `json:"pending"`
	Sent         int `json:"sent"`
	Delivered    int `json:"delivered"`
	Bounced      int `json:"bounced"`
	Complained   int `json:"complained"`
	Opened       int `json:"opened"`
	Clicked      int `json:"clicked"`
	Unsubscribed int `json:"unsubscribed"`
	Failed       int `json:"failed"`
}

// BroadcastTracking is whether opens and clicks are tracked.
type BroadcastTracking struct {
	Opens  bool `json:"opens"`
	Clicks bool `json:"clicks"`
}

// BroadcastSummary is a broadcast in a list.
type BroadcastSummary struct {
	ID         string          `json:"id"`
	Name       string          `json:"name"`
	Status     BroadcastStatus `json:"status"`
	AudienceID string          `json:"audience_id"`
	TemplateID string          `json:"template_id"`
	// From is empty until set.
	From     string            `json:"from"`
	ReplyTo  []string          `json:"reply_to"`
	Subject  string            `json:"subject"`
	Tracking BroadcastTracking `json:"tracking"`
	// Recipients counts the contacts it goes to: an estimate until sending starts.
	Recipients  int        `json:"recipients"`
	ScheduledAt *time.Time `json:"scheduled_at"`
	StartedAt   *time.Time `json:"started_at"`
	CompletedAt *time.Time `json:"completed_at"`
	Error       string     `json:"error"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
}

// Broadcast is one broadcast with its content and stats.
type Broadcast struct {
	BroadcastSummary
	HTML  string         `json:"html"`
	Text  string         `json:"text"`
	Stats BroadcastStats `json:"stats"`
}

// CreateBroadcastParams is the body of POST /v1/broadcasts. Only Name is needed for a draft.
type CreateBroadcastParams struct {
	Name string `json:"name"`
	// From is on a verified domain, e.g. Acme <news@news.example.com>.
	From       string   `json:"from,omitempty"`
	ReplyTo    []string `json:"reply_to,omitempty"`
	Subject    string   `json:"subject,omitempty"`
	AudienceID string   `json:"audience_id,omitempty"`
	// TemplateID is a saved template to send instead of HTML and Text.
	TemplateID string `json:"template_id,omitempty"`
	HTML       string `json:"html,omitempty"`
	Text       string `json:"text,omitempty"`
	// Tracking: both on unless turned off.
	Tracking *Tracking `json:"tracking,omitempty"`
}

// UpdateBroadcastParams is the body of PATCH /v1/broadcasts/{id}. Nil fields
// are left as they are; Clear removes a value.
type UpdateBroadcastParams struct {
	Name       string              `json:"name,omitempty"`
	From       *Nullable[string]   `json:"from,omitempty"`
	ReplyTo    *Nullable[[]string] `json:"reply_to,omitempty"`
	Subject    *string             `json:"subject,omitempty"`
	AudienceID *Nullable[string]   `json:"audience_id,omitempty"`
	TemplateID *Nullable[string]   `json:"template_id,omitempty"`
	HTML       *Nullable[string]   `json:"html,omitempty"`
	Text       *Nullable[string]   `json:"text,omitempty"`
	Tracking   *Tracking           `json:"tracking,omitempty"`
}

// SendBroadcastParams is the body of POST /v1/broadcasts/{id}/send.
type SendBroadcastParams struct {
	// ScheduledAt, a future time at most 30 days ahead, schedules the broadcast.
	ScheduledAt string `json:"scheduled_at,omitempty"`
}

// SendBroadcastResponse is the answer of Send and Schedule.
type SendBroadcastResponse struct {
	ID string `json:"id"`
	// Status is sending or scheduled.
	Status      BroadcastStatus `json:"status"`
	ScheduledAt *time.Time      `json:"scheduled_at"`
	Recipients  int             `json:"recipients"`
}

// CancelBroadcastResponse is the answer of BroadcastsService.Cancel.
type CancelBroadcastResponse struct {
	ID             string          `json:"id"`
	Status         BroadcastStatus `json:"status"`
	CanceledEmails int             `json:"canceled_emails"`
}

// BroadcastsService manages broadcasts (/v1/broadcasts). Needs a full access key.
type BroadcastsService struct {
	http *transport
}

// List returns one page of broadcasts, newest first.
func (s *BroadcastsService) List(ctx context.Context, params *ListParams) (*Page[BroadcastSummary], error) {
	return listPage[BroadcastSummary](ctx, s.http, "/broadcasts", newQuery(listParams(params)))
}

// ListAll walks every broadcast, fetching pages as it goes.
func (s *BroadcastsService) ListAll(ctx context.Context, params *ListParams) *Iter[BroadcastSummary] {
	limit, cursor := listParams(params)
	return newIter(ctx, cursor, func(ctx context.Context, cursor string) (*Page[BroadcastSummary], error) {
		return s.List(ctx, &ListParams{Limit: limit, Cursor: cursor})
	})
}

// Create saves a draft.
func (s *BroadcastsService) Create(ctx context.Context, params *CreateBroadcastParams) (*Broadcast, error) {
	out := new(Broadcast)
	err := s.http.do(ctx, request{method: http.MethodPost, path: "/broadcasts", body: orEmpty(params)}, out)
	return result(out, err)
}

// Get returns one broadcast with its content and stats.
func (s *BroadcastsService) Get(ctx context.Context, id string) (*Broadcast, error) {
	out := new(Broadcast)
	err := s.http.do(ctx, request{method: http.MethodGet, path: itemPath("broadcasts", id, "")}, out)
	return result(out, err)
}

// Update changes a draft, scheduled or paused broadcast.
func (s *BroadcastsService) Update(ctx context.Context, id string, params *UpdateBroadcastParams) (*Broadcast, error) {
	out := new(Broadcast)
	err := s.http.do(ctx, request{method: http.MethodPatch, path: itemPath("broadcasts", id, ""), body: orEmpty(params)}, out)
	return result(out, err)
}

// Delete removes a draft.
func (s *BroadcastsService) Delete(ctx context.Context, id string) (*Deleted, error) {
	return remove(ctx, s.http, itemPath("broadcasts", id, ""), id)
}

// Send sends now, or schedules with ScheduledAt; it resumes a paused broadcast.
// It is not retried: a send whose answer was lost may have started, so Get the
// broadcast before sending again.
func (s *BroadcastsService) Send(ctx context.Context, id string, params *SendBroadcastParams) (*SendBroadcastResponse, error) {
	out := new(SendBroadcastResponse)
	err := s.http.do(ctx, request{method: http.MethodPost, path: itemPath("broadcasts", id, "/send"), body: orEmpty(params)}, out)
	return result(out, err)
}

// Schedule is Send with a time.Time.
func (s *BroadcastsService) Schedule(ctx context.Context, id string, at time.Time) (*SendBroadcastResponse, error) {
	return s.Send(ctx, id, &SendBroadcastParams{ScheduledAt: at.Format(time.RFC3339)})
}

// Cancel stops a scheduled, sending or paused broadcast.
func (s *BroadcastsService) Cancel(ctx context.Context, id string) (*CancelBroadcastResponse, error) {
	out := new(CancelBroadcastResponse)
	err := s.http.do(ctx, request{method: http.MethodPost, path: itemPath("broadcasts", id, "/cancel")}, out)
	return result(out, err)
}
