package mailxoft

import (
	"context"
	"net/http"
	"time"
)

// SuppressionReason says why an address is suppressed.
type SuppressionReason string

const (
	SuppressionHardBounce  SuppressionReason = "hard_bounce"
	SuppressionComplaint   SuppressionReason = "complaint"
	SuppressionUnsubscribe SuppressionReason = "unsubscribe"
	SuppressionManual      SuppressionReason = "manual"
)

// Suppression is an address the workspace never sends to.
type Suppression struct {
	ID     string            `json:"id"`
	Email  string            `json:"email"`
	Reason SuppressionReason `json:"reason"`
	// EmailID is the email that bounced or got the complaint, when known.
	EmailID   string    `json:"email_id"`
	Note      string    `json:"note"`
	CreatedAt time.Time `json:"created_at"`
}

// ListSuppressionsParams filters GET /v1/suppressions.
type ListSuppressionsParams struct {
	Limit  int
	Cursor string
	Reason SuppressionReason
	// Q keeps addresses that contain this text.
	Q string
}

func (p *ListSuppressionsParams) query() query {
	if p == nil {
		return query{}
	}
	q := newQuery(p.Limit, p.Cursor)
	q.set("reason", string(p.Reason))
	q.set("q", p.Q)
	return q
}

// AddSuppressionsParams is the body of POST /v1/suppressions.
type AddSuppressionsParams struct {
	// Emails: up to 500 addresses.
	Emails []string `json:"emails"`
	Note   string   `json:"note,omitempty"`
}

// AddSuppressionsResponse is the answer of SuppressionsService.Add.
type AddSuppressionsResponse struct {
	Added   int `json:"added"`
	Skipped int `json:"skipped"`
}

// SuppressionsService manages the addresses the workspace never sends to
// (/v1/suppressions). Needs a full access key.
type SuppressionsService struct {
	http *transport
}

// List returns one page of suppressions, newest first.
func (s *SuppressionsService) List(ctx context.Context, params *ListSuppressionsParams) (*Page[Suppression], error) {
	return listPage[Suppression](ctx, s.http, "/suppressions", params.query())
}

// ListAll walks every suppression that matches the filters, fetching pages as it goes.
func (s *SuppressionsService) ListAll(ctx context.Context, params *ListSuppressionsParams) *Iter[Suppression] {
	p := ListSuppressionsParams{}
	if params != nil {
		p = *params
	}
	return newIter(ctx, p.Cursor, func(ctx context.Context, cursor string) (*Page[Suppression], error) {
		p.Cursor = cursor
		return s.List(ctx, &p)
	})
}

// Add suppresses up to 500 addresses, with reason manual. Adding one twice
// changes nothing, so it is safe to retry.
func (s *SuppressionsService) Add(ctx context.Context, params *AddSuppressionsParams) (*AddSuppressionsResponse, error) {
	out := new(AddSuppressionsResponse)
	err := s.http.do(ctx, request{method: http.MethodPost, path: "/suppressions", body: orEmpty(params), safeToRetry: true}, out)
	return result(out, err)
}

// Get returns one suppression, by ID or email. not_found means the address is not suppressed.
func (s *SuppressionsService) Get(ctx context.Context, idOrEmail string) (*Suppression, error) {
	out := new(Suppression)
	err := s.http.do(ctx, request{method: http.MethodGet, path: itemPath("suppressions", idOrEmail, "")}, out)
	return result(out, err)
}

// Remove takes an address off the list, by ID or email: emails can go to it again.
func (s *SuppressionsService) Remove(ctx context.Context, idOrEmail string) (*Deleted, error) {
	return remove(ctx, s.http, itemPath("suppressions", idOrEmail, ""), idOrEmail)
}
