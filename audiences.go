package mailxoft

import (
	"context"
	"net/http"
	"time"
)

// Audience is a list of contacts that broadcasts go to.
type Audience struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Description  string `json:"description"`
	ContactCount int    `json:"contact_count"`
	// SubscribedCount counts contacts subscribed to the audience and to the workspace.
	SubscribedCount int       `json:"subscribed_count"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`
}

// CreateAudienceParams is the body of POST /v1/audiences.
type CreateAudienceParams struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
}

// UpdateAudienceParams is the body of PATCH /v1/audiences/{id}. Empty fields are left as they are.
type UpdateAudienceParams struct {
	Name        string            `json:"name,omitempty"`
	Description *Nullable[string] `json:"description,omitempty"`
}

// AddAudienceContactsParams adds up to 500 contacts in all. Emails that are not
// contacts yet become contacts.
type AddAudienceContactsParams struct {
	ContactIDs []string `json:"contact_ids,omitempty"`
	Emails     []string `json:"emails,omitempty"`
}

// AddAudienceContactsResponse is the answer of AddContacts.
type AddAudienceContactsResponse struct {
	Added   int `json:"added"`
	Created int `json:"created"`
}

// RemoveAudienceContactResponse is the answer of RemoveContact.
type RemoveAudienceContactResponse struct {
	AudienceID string `json:"audience_id"`
	ContactID  string `json:"contact_id"`
	Removed    bool   `json:"removed"`
}

// AudiencesService manages audiences (/v1/audiences). List an audience's
// contacts with Contacts.List and AudienceID. Needs a full access key.
type AudiencesService struct {
	http *transport
}

// List returns one page of audiences, newest first.
func (s *AudiencesService) List(ctx context.Context, params *ListParams) (*Page[Audience], error) {
	return listPage[Audience](ctx, s.http, "/audiences", newQuery(listParams(params)))
}

// ListAll walks every audience, fetching pages as it goes.
func (s *AudiencesService) ListAll(ctx context.Context, params *ListParams) *Iter[Audience] {
	limit, cursor := listParams(params)
	return newIter(ctx, cursor, func(ctx context.Context, cursor string) (*Page[Audience], error) {
		return s.List(ctx, &ListParams{Limit: limit, Cursor: cursor})
	})
}

// Create adds an audience.
func (s *AudiencesService) Create(ctx context.Context, params *CreateAudienceParams) (*Audience, error) {
	out := new(Audience)
	err := s.http.do(ctx, request{method: http.MethodPost, path: "/audiences", body: orEmpty(params)}, out)
	return result(out, err)
}

// Get returns one audience.
func (s *AudiencesService) Get(ctx context.Context, id string) (*Audience, error) {
	out := new(Audience)
	err := s.http.do(ctx, request{method: http.MethodGet, path: itemPath("audiences", id, "")}, out)
	return result(out, err)
}

// Update changes an audience's name or description.
func (s *AudiencesService) Update(ctx context.Context, id string, params *UpdateAudienceParams) (*Audience, error) {
	out := new(Audience)
	err := s.http.do(ctx, request{method: http.MethodPatch, path: itemPath("audiences", id, ""), body: orEmpty(params)}, out)
	return result(out, err)
}

// Delete removes an audience. The contacts stay.
func (s *AudiencesService) Delete(ctx context.Context, id string) (*Deleted, error) {
	return remove(ctx, s.http, itemPath("audiences", id, ""), id)
}

// AddContacts adds contacts to an audience. Adding a contact twice changes
// nothing, so this is safe to retry.
func (s *AudiencesService) AddContacts(ctx context.Context, id string, params *AddAudienceContactsParams) (*AddAudienceContactsResponse, error) {
	out := new(AddAudienceContactsResponse)
	err := s.http.do(ctx, request{
		method:      http.MethodPost,
		path:        itemPath("audiences", id, "/contacts"),
		body:        orEmpty(params),
		safeToRetry: true,
	}, out)
	return result(out, err)
}

// RemoveContact removes a contact from an audience, by contact ID or email.
// The contact itself stays.
func (s *AudiencesService) RemoveContact(ctx context.Context, id, contactIDOrEmail string) (*RemoveAudienceContactResponse, error) {
	out := new(RemoveAudienceContactResponse)
	err := s.http.do(ctx, request{
		method: http.MethodDelete,
		path:   itemPath("audiences", id, "/contacts/"+escape(contactIDOrEmail)),
	}, out)
	return result(out, err)
}
