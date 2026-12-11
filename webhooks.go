package mailxoft

import (
	"context"
	"encoding/json"
	"net/http"
	"time"
)

// WebhookEventType is the type of a webhook event.
type WebhookEventType string

const (
	EventEmailSent           WebhookEventType = "email.sent"
	EventEmailDelivered      WebhookEventType = "email.delivered"
	EventEmailBounced        WebhookEventType = "email.bounced"
	EventEmailComplained     WebhookEventType = "email.complained"
	EventEmailOpened         WebhookEventType = "email.opened"
	EventEmailClicked        WebhookEventType = "email.clicked"
	EventEmailReceived       WebhookEventType = "email.received"
	EventContactUnsubscribed WebhookEventType = "contact.unsubscribed"
)

// WebhookEndpoint is a URL that gets events.
type WebhookEndpoint struct {
	ID          string             `json:"id"`
	URL         string             `json:"url"`
	Description string             `json:"description"`
	Events      []WebhookEventType `json:"events"`
	// Enabled is false when turned off, by you or after too many failed deliveries.
	Enabled             bool       `json:"enabled"`
	ConsecutiveFailures int        `json:"consecutive_failures"`
	LastSuccessAt       *time.Time `json:"last_success_at"`
	LastFailureAt       *time.Time `json:"last_failure_at"`
	DisabledAt          *time.Time `json:"disabled_at"`
	CreatedAt           time.Time  `json:"created_at"`
	UpdatedAt           time.Time  `json:"updated_at"`
}

// CreatedWebhookEndpoint is a new endpoint with its signing secret (whsec_...),
// shown only in this answer.
type CreatedWebhookEndpoint struct {
	WebhookEndpoint
	Secret string `json:"secret"`
}

// CreateWebhookEndpointParams is the body of POST /v1/webhooks.
type CreateWebhookEndpointParams struct {
	// URL must be https.
	URL         string             `json:"url"`
	Events      []WebhookEventType `json:"events"`
	Description string             `json:"description,omitempty"`
}

// UpdateWebhookEndpointParams is the body of PATCH /v1/webhooks/{id}. Empty fields are left as they are.
type UpdateWebhookEndpointParams struct {
	URL         string             `json:"url,omitempty"`
	Events      []WebhookEventType `json:"events,omitempty"`
	Enabled     *bool              `json:"enabled,omitempty"`
	Description *Nullable[string]  `json:"description,omitempty"`
}

// RotatedWebhookSecret is the answer of RotateSecret.
type RotatedWebhookSecret struct {
	ID     string `json:"id"`
	Secret string `json:"secret"`
}

// WebhookTestResult is how a test event went.
type WebhookTestResult struct {
	DeliveryID     string `json:"delivery_id"`
	Succeeded      bool   `json:"succeeded"`
	ResponseStatus *int   `json:"response_status"`
	Error          string `json:"error"`
	DurationMs     *int   `json:"duration_ms"`
}

// WebhookDeliveryStatus is pending, succeeded or failed.
type WebhookDeliveryStatus string

const (
	DeliveryPending   WebhookDeliveryStatus = "pending"
	DeliverySucceeded WebhookDeliveryStatus = "succeeded"
	DeliveryFailed    WebhookDeliveryStatus = "failed"
)

// WebhookDelivery is one event sent (or to be sent) to an endpoint.
type WebhookDelivery struct {
	ID         string `json:"id"`
	EndpointID string `json:"endpoint_id"`
	// EventID is the id of the event in the payload. A retry keeps it.
	EventID        string                `json:"event_id"`
	EventType      string                `json:"event_type"`
	Status         WebhookDeliveryStatus `json:"status"`
	Attempts       int                   `json:"attempts"`
	ResponseStatus *int                  `json:"response_status"`
	Error          string                `json:"error"`
	DurationMs     *int                  `json:"duration_ms"`
	NextAttemptAt  *time.Time            `json:"next_attempt_at"`
	LastAttemptAt  *time.Time            `json:"last_attempt_at"`
	DeliveredAt    *time.Time            `json:"delivered_at"`
	CreatedAt      time.Time             `json:"created_at"`
}

// WebhookDeliveryDetail is a delivery with its payload and the start of the endpoint's answer.
type WebhookDeliveryDetail struct {
	WebhookDelivery
	Payload      json.RawMessage `json:"payload"`
	ResponseBody string          `json:"response_body"`
}

// ListWebhookDeliveriesParams filters an endpoint's deliveries.
type ListWebhookDeliveriesParams struct {
	Limit  int
	Cursor string
	Status WebhookDeliveryStatus
}

// RetriedWebhookDelivery is the answer of RetryDelivery.
type RetriedWebhookDelivery struct {
	DeliveryID string `json:"delivery_id"`
}

// WebhooksService manages the endpoints that get events (/v1/webhooks). Needs
// a full access key. Check incoming events with Verify or VerifyWebhook.
type WebhooksService struct {
	http *transport
}

// List returns one page of endpoints, newest first.
func (s *WebhooksService) List(ctx context.Context, params *ListParams) (*Page[WebhookEndpoint], error) {
	return listPage[WebhookEndpoint](ctx, s.http, "/webhooks", newQuery(listParams(params)))
}

// ListAll walks every endpoint, fetching pages as it goes.
func (s *WebhooksService) ListAll(ctx context.Context, params *ListParams) *Iter[WebhookEndpoint] {
	limit, cursor := listParams(params)
	return newIter(ctx, cursor, func(ctx context.Context, cursor string) (*Page[WebhookEndpoint], error) {
		return s.List(ctx, &ListParams{Limit: limit, Cursor: cursor})
	})
}

// Create adds an endpoint. The answer has the signing secret, shown only this once.
func (s *WebhooksService) Create(ctx context.Context, params *CreateWebhookEndpointParams) (*CreatedWebhookEndpoint, error) {
	out := new(CreatedWebhookEndpoint)
	err := s.http.do(ctx, request{method: http.MethodPost, path: "/webhooks", body: orEmpty(params)}, out)
	return result(out, err)
}

// Get returns one endpoint.
func (s *WebhooksService) Get(ctx context.Context, id string) (*WebhookEndpoint, error) {
	out := new(WebhookEndpoint)
	err := s.http.do(ctx, request{method: http.MethodGet, path: itemPath("webhooks", id, "")}, out)
	return result(out, err)
}

// Update changes an endpoint's URL, events, description or enabled flag.
func (s *WebhooksService) Update(ctx context.Context, id string, params *UpdateWebhookEndpointParams) (*WebhookEndpoint, error) {
	out := new(WebhookEndpoint)
	err := s.http.do(ctx, request{method: http.MethodPatch, path: itemPath("webhooks", id, ""), body: orEmpty(params)}, out)
	return result(out, err)
}

// Delete removes an endpoint.
func (s *WebhooksService) Delete(ctx context.Context, id string) (*Deleted, error) {
	return remove(ctx, s.http, itemPath("webhooks", id, ""), id)
}

// RotateSecret makes a new signing secret. The old one stops working at once.
func (s *WebhooksService) RotateSecret(ctx context.Context, id string) (*RotatedWebhookSecret, error) {
	out := new(RotatedWebhookSecret)
	err := s.http.do(ctx, request{method: http.MethodPost, path: itemPath("webhooks", id, "/rotate-secret")}, out)
	return result(out, err)
}

// Test sends one test event now and reports how it went.
func (s *WebhooksService) Test(ctx context.Context, id string) (*WebhookTestResult, error) {
	out := new(WebhookTestResult)
	err := s.http.do(ctx, request{method: http.MethodPost, path: itemPath("webhooks", id, "/test")}, out)
	return result(out, err)
}

// Deliveries returns one page of the endpoint's deliveries, newest first.
func (s *WebhooksService) Deliveries(ctx context.Context, id string, params *ListWebhookDeliveriesParams) (*Page[WebhookDelivery], error) {
	q := query{}
	if params != nil {
		q = newQuery(params.Limit, params.Cursor)
		q.set("status", string(params.Status))
	}
	return listPage[WebhookDelivery](ctx, s.http, itemPath("webhooks", id, "/deliveries"), q)
}

// Delivery returns one delivery with its payload and the start of the endpoint's answer.
func (s *WebhooksService) Delivery(ctx context.Context, id, deliveryID string) (*WebhookDeliveryDetail, error) {
	out := new(WebhookDeliveryDetail)
	err := s.http.do(ctx, request{method: http.MethodGet, path: itemPath("webhooks", id, "/deliveries/"+escape(deliveryID))}, out)
	return result(out, err)
}

// RetryDelivery queues the same payload again (same event ID).
func (s *WebhooksService) RetryDelivery(ctx context.Context, id, deliveryID string) (*RetriedWebhookDelivery, error) {
	out := new(RetriedWebhookDelivery)
	err := s.http.do(ctx, request{method: http.MethodPost, path: itemPath("webhooks", id, "/deliveries/"+escape(deliveryID)+"/retry")}, out)
	return result(out, err)
}

// Verify is the same as VerifyWebhook. It needs no API key.
func (s *WebhooksService) Verify(payload []byte, signatureHeader, secret string) (*WebhookEvent, error) {
	return VerifyWebhook(payload, signatureHeader, secret)
}
