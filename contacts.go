package mailxoft

import (
	"context"
	"net/http"
	"time"
)

// Contact is a person broadcasts can go to.
type Contact struct {
	ID        string `json:"id"`
	Email     string `json:"email"`
	FirstName string `json:"first_name"`
	LastName  string `json:"last_name"`
	// Fields are custom fields, usable as {{variables}} in broadcasts.
	Fields map[string]string `json:"fields"`
	// Subscribed is false after an unsubscribe from every email of the workspace.
	Subscribed     bool       `json:"subscribed"`
	UnsubscribedAt *time.Time `json:"unsubscribed_at"`
	CreatedAt      time.Time  `json:"created_at"`
	UpdatedAt      time.Time  `json:"updated_at"`
}

// ContactAudience is an audience a contact is in. Subscribed is false after leaving it.
type ContactAudience struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Subscribed bool   `json:"subscribed"`
}

// ContactDetail is a contact with its audiences.
type ContactDetail struct {
	Contact
	Audiences []ContactAudience `json:"audiences"`
}

// ListContactsParams filters GET /v1/contacts.
type ListContactsParams struct {
	Limit      int
	Cursor     string
	AudienceID string
	// Status is all, subscribed or unsubscribed. Subscribed: would get a
	// broadcast (to the audience, when AudienceID is set).
	Status string
	// Q searches the email, first name and last name.
	Q string
}

func (p *ListContactsParams) query() query {
	if p == nil {
		return query{}
	}
	q := newQuery(p.Limit, p.Cursor)
	q.set("audience_id", p.AudienceID)
	q.set("status", p.Status)
	q.set("q", p.Q)
	return q
}

// ContactInput is one contact of a bulk import.
type ContactInput struct {
	Email     string `json:"email"`
	FirstName string `json:"first_name,omitempty"`
	LastName  string `json:"last_name,omitempty"`
	// Fields: up to 50. Keys use letters, numbers and underscores.
	Fields map[string]string `json:"fields,omitempty"`
}

// CreateContactParams is the body of POST /v1/contacts.
type CreateContactParams struct {
	Email       string            `json:"email"`
	FirstName   string            `json:"first_name,omitempty"`
	LastName    string            `json:"last_name,omitempty"`
	Fields      map[string]string `json:"fields,omitempty"`
	AudienceIDs []string          `json:"audience_ids,omitempty"`
}

// UpdateContactParams is the body of PATCH /v1/contacts/{id}. Nil fields are left as they are.
type UpdateContactParams struct {
	FirstName *Nullable[string] `json:"first_name,omitempty"`
	LastName  *Nullable[string] `json:"last_name,omitempty"`
	// Fields replaces all custom fields. Clear removes them.
	Fields *Nullable[map[string]string] `json:"fields,omitempty"`
}

// BulkContactsParams is the body of POST /v1/contacts/bulk.
type BulkContactsParams struct {
	// Contacts: up to 500 (and 1 MB) per call.
	Contacts   []ContactInput `json:"contacts"`
	AudienceID string         `json:"audience_id,omitempty"`
	// OnDuplicate is update (the default: fill in names and merge fields) or
	// skip (leave existing contacts alone).
	OnDuplicate string `json:"on_duplicate,omitempty"`
}

// BulkContactsResponse is the answer of Bulk.
type BulkContactsResponse struct {
	Created int `json:"created"`
	Updated int `json:"updated"`
	Skipped int `json:"skipped"`
}

// ContactSubscriptionParams limits an unsubscribe or resubscribe to one
// audience. Leave AudienceID empty for every email of the workspace.
type ContactSubscriptionParams struct {
	AudienceID string `json:"audience_id,omitempty"`
}

// ContactsService manages contacts (/v1/contacts). Contacts can be found by ID
// or email. Needs a full access key.
type ContactsService struct {
	http *transport
}

// List returns one page of contacts, newest first.
func (s *ContactsService) List(ctx context.Context, params *ListContactsParams) (*Page[Contact], error) {
	return listPage[Contact](ctx, s.http, "/contacts", params.query())
}

// ListAll walks every contact that matches the filters, fetching pages as it goes.
func (s *ContactsService) ListAll(ctx context.Context, params *ListContactsParams) *Iter[Contact] {
	p := ListContactsParams{}
	if params != nil {
		p = *params
	}
	return newIter(ctx, p.Cursor, func(ctx context.Context, cursor string) (*Page[Contact], error) {
		p.Cursor = cursor
		return s.List(ctx, &p)
	})
}

// Create creates the contact, or updates the one with the same email (names
// sent are filled in, fields are merged). The same call twice gives the same
// contact, so it is safe to retry.
func (s *ContactsService) Create(ctx context.Context, params *CreateContactParams) (*ContactDetail, error) {
	out := new(ContactDetail)
	err := s.http.do(ctx, request{method: http.MethodPost, path: "/contacts", body: orEmpty(params), safeToRetry: true}, out)
	return result(out, err)
}

// Bulk is like Create for up to 500 contacts.
func (s *ContactsService) Bulk(ctx context.Context, params *BulkContactsParams) (*BulkContactsResponse, error) {
	out := new(BulkContactsResponse)
	err := s.http.do(ctx, request{method: http.MethodPost, path: "/contacts/bulk", body: orEmpty(params)}, out)
	return result(out, err)
}

// Get returns one contact, by ID (con_...) or email.
func (s *ContactsService) Get(ctx context.Context, idOrEmail string) (*ContactDetail, error) {
	out := new(ContactDetail)
	err := s.http.do(ctx, request{method: http.MethodGet, path: itemPath("contacts", idOrEmail, "")}, out)
	return result(out, err)
}

// Update changes a contact, by ID or email.
func (s *ContactsService) Update(ctx context.Context, idOrEmail string, params *UpdateContactParams) (*ContactDetail, error) {
	out := new(ContactDetail)
	err := s.http.do(ctx, request{method: http.MethodPatch, path: itemPath("contacts", idOrEmail, ""), body: orEmpty(params)}, out)
	return result(out, err)
}

// Delete removes a contact, by ID or email.
func (s *ContactsService) Delete(ctx context.Context, idOrEmail string) (*Deleted, error) {
	return remove(ctx, s.http, itemPath("contacts", idOrEmail, ""), idOrEmail)
}

// Unsubscribe unsubscribes a contact from the workspace, or from one audience. Safe to retry.
func (s *ContactsService) Unsubscribe(ctx context.Context, idOrEmail string, params *ContactSubscriptionParams) (*ContactDetail, error) {
	return s.subscription(ctx, idOrEmail, "/unsubscribe", params)
}

// Resubscribe undoes an unsubscribe. Only use it when the person asked for it. Safe to retry.
func (s *ContactsService) Resubscribe(ctx context.Context, idOrEmail string, params *ContactSubscriptionParams) (*ContactDetail, error) {
	return s.subscription(ctx, idOrEmail, "/resubscribe", params)
}

func (s *ContactsService) subscription(ctx context.Context, idOrEmail, action string, params *ContactSubscriptionParams) (*ContactDetail, error) {
	out := new(ContactDetail)
	err := s.http.do(ctx, request{
		method:      http.MethodPost,
		path:        itemPath("contacts", idOrEmail, action),
		body:        orEmpty(params),
		safeToRetry: true,
	}, out)
	return result(out, err)
}
