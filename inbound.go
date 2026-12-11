package mailxoft

import (
	"context"
	"net/http"
	"time"
)

// InboundService receives email: addresses and the emails they got. Needs a full access key.
type InboundService struct {
	Addresses *InboundAddressesService
	Emails    *InboundEmailsService
}

// InboundAddress is an address that receives email.
type InboundAddress struct {
	ID string `json:"id"`
	// Address is e.g. support@inbound.example.com, or *@inbound.example.com.
	Address     string `json:"address"`
	Domain      string `json:"domain"`
	Description string `json:"description"`
	ForwardTo   string `json:"forward_to"`
	// ForwardToConfirmed is true once the owner of ForwardTo confirmed it.
	ForwardToConfirmed bool      `json:"forward_to_confirmed"`
	Enabled            bool      `json:"enabled"`
	CreatedAt          time.Time `json:"created_at"`
	UpdatedAt          time.Time `json:"updated_at"`
}

// CreateInboundAddressParams is the body of POST /v1/inbound/addresses.
type CreateInboundAddressParams struct {
	Address     string `json:"address"`
	Description string `json:"description,omitempty"`
	ForwardTo   string `json:"forward_to,omitempty"`
	Enabled     *bool  `json:"enabled,omitempty"`
}

// UpdateInboundAddressParams is the body of PATCH /v1/inbound/addresses/{id}. Nil fields are left as they are.
type UpdateInboundAddressParams struct {
	Description *Nullable[string] `json:"description,omitempty"`
	// ForwardTo: Clear turns forwarding off.
	ForwardTo *Nullable[string] `json:"forward_to,omitempty"`
	Enabled   *bool             `json:"enabled,omitempty"`
}

// InboundEmailSummary is a received email in a list.
type InboundEmailSummary struct {
	ID              string    `json:"id"`
	AddressID       string    `json:"address_id"`
	From            string    `json:"from"`
	To              []string  `json:"to"`
	Subject         string    `json:"subject"`
	AttachmentCount int       `json:"attachment_count"`
	Size            int64     `json:"size"`
	Read            bool      `json:"read"`
	ReceivedAt      time.Time `json:"received_at"`
}

// InboundAttachment is a file of a received email, with a signed download link.
type InboundAttachment struct {
	Filename    string `json:"filename"`
	ContentType string `json:"content_type"`
	Size        int64  `json:"size"`
	URL         string `json:"url"`
}

// InboundEmail is one received email with its body and download links.
type InboundEmail struct {
	InboundEmailSummary
	Cc        []string `json:"cc"`
	ReplyTo   string   `json:"reply_to"`
	MessageID string   `json:"message_id"`
	InReplyTo string   `json:"in_reply_to"`
	Text      string   `json:"text"`
	// HTML is empty when over 50 KB: download it from HTMLURL.
	HTML    string `json:"html"`
	HTMLURL string `json:"html_url"`
	// RawURL downloads the whole message (.eml).
	RawURL      string              `json:"raw_url"`
	Attachments []InboundAttachment `json:"attachments"`
	// LinksExpireAt is when the links stop working (one hour).
	LinksExpireAt time.Time  `json:"links_expire_at"`
	BodyDeleted   bool       `json:"body_deleted"`
	ReadAt        *time.Time `json:"read_at"`
	ForwardedAt   *time.Time `json:"forwarded_at"`
}

// ListInboundEmailsParams filters GET /v1/inbound/emails.
type ListInboundEmailsParams struct {
	Limit     int
	Cursor    string
	AddressID string
	// Unread: true for only unread, false for only read.
	Unread *bool
	// Q searches the sender and subject.
	Q string
}

func (p *ListInboundEmailsParams) query() query {
	if p == nil {
		return query{}
	}
	q := newQuery(p.Limit, p.Cursor)
	q.set("address_id", p.AddressID)
	q.setBool("unread", p.Unread)
	q.set("q", p.Q)
	return q
}

// MarkedInboundEmailRead is the answer of MarkRead.
type MarkedInboundEmailRead struct {
	ID     string    `json:"id"`
	ReadAt time.Time `json:"read_at"`
}

// InboundAddressesService manages inbound addresses (/v1/inbound/addresses).
type InboundAddressesService struct {
	http *transport
}

// List returns one page of inbound addresses, newest first.
func (s *InboundAddressesService) List(ctx context.Context, params *ListParams) (*Page[InboundAddress], error) {
	return listPage[InboundAddress](ctx, s.http, "/inbound/addresses", newQuery(listParams(params)))
}

// ListAll walks every inbound address, fetching pages as it goes.
func (s *InboundAddressesService) ListAll(ctx context.Context, params *ListParams) *Iter[InboundAddress] {
	limit, cursor := listParams(params)
	return newIter(ctx, cursor, func(ctx context.Context, cursor string) (*Page[InboundAddress], error) {
		return s.List(ctx, &ListParams{Limit: limit, Cursor: cursor})
	})
}

// Create adds an inbound address.
func (s *InboundAddressesService) Create(ctx context.Context, params *CreateInboundAddressParams) (*InboundAddress, error) {
	out := new(InboundAddress)
	err := s.http.do(ctx, request{method: http.MethodPost, path: "/inbound/addresses", body: orEmpty(params)}, out)
	return result(out, err)
}

// Get returns one inbound address.
func (s *InboundAddressesService) Get(ctx context.Context, id string) (*InboundAddress, error) {
	out := new(InboundAddress)
	err := s.http.do(ctx, request{method: http.MethodGet, path: itemPath("inbound/addresses", id, "")}, out)
	return result(out, err)
}

// Update changes an inbound address.
func (s *InboundAddressesService) Update(ctx context.Context, id string, params *UpdateInboundAddressParams) (*InboundAddress, error) {
	out := new(InboundAddress)
	err := s.http.do(ctx, request{method: http.MethodPatch, path: itemPath("inbound/addresses", id, ""), body: orEmpty(params)}, out)
	return result(out, err)
}

// Delete removes an inbound address.
func (s *InboundAddressesService) Delete(ctx context.Context, id string) (*Deleted, error) {
	return remove(ctx, s.http, itemPath("inbound/addresses", id, ""), id)
}

// InboundEmailsService reads received emails (/v1/inbound/emails).
type InboundEmailsService struct {
	http *transport
}

// List returns one page of received emails, newest first.
func (s *InboundEmailsService) List(ctx context.Context, params *ListInboundEmailsParams) (*Page[InboundEmailSummary], error) {
	return listPage[InboundEmailSummary](ctx, s.http, "/inbound/emails", params.query())
}

// ListAll walks every received email that matches the filters, fetching pages as it goes.
func (s *InboundEmailsService) ListAll(ctx context.Context, params *ListInboundEmailsParams) *Iter[InboundEmailSummary] {
	p := ListInboundEmailsParams{}
	if params != nil {
		p = *params
	}
	return newIter(ctx, p.Cursor, func(ctx context.Context, cursor string) (*Page[InboundEmailSummary], error) {
		p.Cursor = cursor
		return s.List(ctx, &p)
	})
}

// Get returns one received email with signed download links (valid for one
// hour). It does not mark the email read.
func (s *InboundEmailsService) Get(ctx context.Context, id string) (*InboundEmail, error) {
	out := new(InboundEmail)
	err := s.http.do(ctx, request{method: http.MethodGet, path: itemPath("inbound/emails", id, "")}, out)
	return result(out, err)
}

// MarkRead marks a received email read. Safe to retry.
func (s *InboundEmailsService) MarkRead(ctx context.Context, id string) (*MarkedInboundEmailRead, error) {
	out := new(MarkedInboundEmailRead)
	err := s.http.do(ctx, request{method: http.MethodPost, path: itemPath("inbound/emails", id, "/read"), safeToRetry: true}, out)
	return result(out, err)
}
