package mailxoft

import (
	"context"
	"net/http"
	"time"
)

// TemplateVariable is a {{variable}} used in a template, with its sample value.
type TemplateVariable struct {
	Name   string `json:"name"`
	Sample string `json:"sample,omitempty"`
}

// TemplateSummary is a template in a list.
type TemplateSummary struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// Slug is what you send with: SendEmailParams.Template.
	Slug        string `json:"slug"`
	Description string `json:"description"`
	Subject     string `json:"subject"`
	// Version is the current version. Every content change adds one.
	Version   int       `json:"version"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// Template is one template with its content.
type Template struct {
	TemplateSummary
	HTML string `json:"html"`
	// Text is empty when the plain text is made from the HTML at send time.
	Text      string             `json:"text"`
	UseLayout bool               `json:"use_layout"`
	Variables []TemplateVariable `json:"variables"`
}

// CreateTemplateParams is the body of POST /v1/templates.
type CreateTemplateParams struct {
	Name string `json:"name"`
	// Slug is made from the name when left empty.
	Slug        string `json:"slug,omitempty"`
	Description string `json:"description,omitempty"`
	Subject     string `json:"subject"`
	HTML        string `json:"html"`
	Text        string `json:"text,omitempty"`
	// UseLayout wraps the HTML in the workspace layout. Default true.
	UseLayout *bool `json:"use_layout,omitempty"`
	// Samples are sample values for previews, by variable name.
	Samples map[string]string `json:"samples,omitempty"`
}

// UpdateTemplateParams is the body of PATCH /v1/templates/{id}. Empty fields
// are left as they are. A change to the subject, HTML, text or samples saves a
// new version.
type UpdateTemplateParams struct {
	Name        string            `json:"name,omitempty"`
	Slug        string            `json:"slug,omitempty"`
	Description *Nullable[string] `json:"description,omitempty"`
	Subject     string            `json:"subject,omitempty"`
	HTML        string            `json:"html,omitempty"`
	// Text: Clear makes the plain text from the HTML at send time.
	Text      *Nullable[string] `json:"text,omitempty"`
	UseLayout *bool             `json:"use_layout,omitempty"`
	Samples   map[string]string `json:"samples,omitempty"`
	// BaseVersion is the version your change is based on: a newer one answers conflict.
	BaseVersion int `json:"base_version,omitempty"`
}

// RenderTemplateParams is the body of POST /v1/templates/{id}/render.
type RenderTemplateParams struct {
	Variables map[string]any `json:"variables,omitempty"`
	// Subject replaces the template's subject, as on a send.
	Subject string `json:"subject,omitempty"`
}

// RenderedTemplate is a template rendered like a send would, without sending.
type RenderedTemplate struct {
	Subject string `json:"subject"`
	HTML    string `json:"html"`
	Text    string `json:"text"`
	Version int    `json:"version"`
}

// TemplatesService manages templates (/v1/templates). Templates can be found
// by ID or slug. Needs a full access key.
type TemplatesService struct {
	http *transport
}

// List returns one page of templates, newest first.
func (s *TemplatesService) List(ctx context.Context, params *ListParams) (*Page[TemplateSummary], error) {
	return listPage[TemplateSummary](ctx, s.http, "/templates", newQuery(listParams(params)))
}

// ListAll walks every template, fetching pages as it goes.
func (s *TemplatesService) ListAll(ctx context.Context, params *ListParams) *Iter[TemplateSummary] {
	limit, cursor := listParams(params)
	return newIter(ctx, cursor, func(ctx context.Context, cursor string) (*Page[TemplateSummary], error) {
		return s.List(ctx, &ListParams{Limit: limit, Cursor: cursor})
	})
}

// Create saves a new template.
func (s *TemplatesService) Create(ctx context.Context, params *CreateTemplateParams) (*Template, error) {
	out := new(Template)
	err := s.http.do(ctx, request{method: http.MethodPost, path: "/templates", body: orEmpty(params)}, out)
	return result(out, err)
}

// Get returns one template, by ID (tpl_...) or slug.
func (s *TemplatesService) Get(ctx context.Context, idOrSlug string) (*Template, error) {
	out := new(Template)
	err := s.http.do(ctx, request{method: http.MethodGet, path: itemPath("templates", idOrSlug, "")}, out)
	return result(out, err)
}

// Update changes a template, by ID or slug.
func (s *TemplatesService) Update(ctx context.Context, idOrSlug string, params *UpdateTemplateParams) (*Template, error) {
	out := new(Template)
	err := s.http.do(ctx, request{method: http.MethodPatch, path: itemPath("templates", idOrSlug, ""), body: orEmpty(params)}, out)
	return result(out, err)
}

// Delete removes a template, by ID or slug.
func (s *TemplatesService) Delete(ctx context.Context, idOrSlug string) (*Deleted, error) {
	return remove(ctx, s.http, itemPath("templates", idOrSlug, ""), idOrSlug)
}

// Render renders the current version like a send would, without sending. Safe to retry.
func (s *TemplatesService) Render(ctx context.Context, idOrSlug string, params *RenderTemplateParams) (*RenderedTemplate, error) {
	out := new(RenderedTemplate)
	err := s.http.do(ctx, request{
		method:      http.MethodPost,
		path:        itemPath("templates", idOrSlug, "/render"),
		body:        orEmpty(params),
		safeToRetry: true,
	}, out)
	return result(out, err)
}
