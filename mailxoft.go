// Package mailxoft is the Go client for the Mailxoft email API.
//
// Create a client, then call a service on it. Every call takes a context.
//
//	client := mailxoft.New() // reads MAILXOFT_API_KEY
//	sent, err := client.Emails.Send(ctx, &mailxoft.SendEmailParams{
//		From:    "Acme <hello@example.com>",
//		To:      []string{"you@example.com"},
//		Subject: "Hello",
//		HTML:    "<p>It works.</p>",
//	})
//
// Failed calls return an *Error with a stable Code. The client retries 429
// answers, 5xx answers, network errors and timeouts when that is safe, and
// every send carries an Idempotency-Key so a retry never sends twice.
//
// Docs: https://mail.playxoft.com/docs
package mailxoft

import (
	"context"
	"net/http"
	"time"
)

// Version is the SDK version. It is sent in the User-Agent header.
const Version = "0.1.0"

// DefaultBaseURL is the hosted Mailxoft. A self-hosted instance passes its own
// URL with WithBaseURL, or sets the MAILXOFT_API_URL environment variable.
const DefaultBaseURL = "https://mail.playxoft.com"

// Environment variables the client reads when no value is passed.
const (
	APIKeyEnv = "MAILXOFT_API_KEY"
	APIURLEnv = "MAILXOFT_API_URL"
)

const (
	defaultTimeout    = 30 * time.Second
	defaultMaxRetries = 2
)

// Client talks to the Mailxoft API. It is safe for concurrent use.
type Client struct {
	Emails     *EmailsService
	Analytics  *AnalyticsService
	OTP        *OTPService
	MagicLinks *MagicLinksService
	// Webhooks manages webhook endpoints. Use VerifyWebhook to check the events they get.
	Webhooks *WebhooksService

	// Managing the workspace. These need a full access key; a test key can only read.
	Domains      *DomainsService
	Templates    *TemplatesService
	Audiences    *AudiencesService
	Contacts     *ContactsService
	Broadcasts   *BroadcastsService
	Suppressions *SuppressionsService
	Inbound      *InboundService

	http *transport
}

// Option changes a client setting. Pass options to New or NewClient.
type Option func(*settings)

type settings struct {
	apiKey     string
	baseURL    string
	httpClient *http.Client
	timeout    time.Duration
	maxRetries int
}

// WithBaseURL sets the Mailxoft host, e.g. https://mail.example.com for a
// self-hosted instance. A trailing "/" or "/v1" is fine.
// Default: MAILXOFT_API_URL, else DefaultBaseURL.
func WithBaseURL(baseURL string) Option {
	return func(s *settings) { s.baseURL = baseURL }
}

// WithHTTPClient sets the *http.Client used for requests. Default: a new client.
// Redirects are never followed: a client without its own CheckRedirect is
// copied with one that stops at the first answer, and a 3xx answer is an
// unexpected_response error.
func WithHTTPClient(httpClient *http.Client) Option {
	return func(s *settings) { s.httpClient = httpClient }
}

// WithTimeout sets the time limit of each attempt. Default: 30 seconds.
func WithTimeout(timeout time.Duration) Option {
	return func(s *settings) { s.timeout = timeout }
}

// WithMaxRetries sets how many extra tries follow a 429, a 5xx, a network error
// or a timeout. Default: 2. Zero turns retries off.
func WithMaxRetries(maxRetries int) Option {
	return func(s *settings) { s.maxRetries = maxRetries }
}

// New makes a client with the API key from the MAILXOFT_API_KEY environment variable.
//
// It never fails: when the key is missing or does not look right, or the base
// URL is not a full URL, every call returns an error that says what to fix.
func New(opts ...Option) *Client {
	return NewClient("", opts...)
}

// NewClient makes a client with the given API key (mx_live_... or mx_test_...).
// An empty key falls back to the MAILXOFT_API_KEY environment variable.
func NewClient(apiKey string, opts ...Option) *Client {
	s := settings{apiKey: apiKey, timeout: defaultTimeout, maxRetries: defaultMaxRetries}
	for _, opt := range opts {
		opt(&s)
	}
	t := newTransport(s)
	return &Client{
		Emails:       &EmailsService{http: t},
		Analytics:    &AnalyticsService{http: t},
		OTP:          &OTPService{http: t},
		MagicLinks:   &MagicLinksService{http: t},
		Webhooks:     &WebhooksService{http: t},
		Domains:      &DomainsService{http: t},
		Templates:    &TemplatesService{http: t},
		Audiences:    &AudiencesService{http: t},
		Contacts:     &ContactsService{http: t},
		Broadcasts:   &BroadcastsService{http: t},
		Suppressions: &SuppressionsService{http: t},
		Inbound: &InboundService{
			Addresses: &InboundAddressesService{http: t},
			Emails:    &InboundEmailsService{http: t},
		},
		http: t,
	}
}

// ValidationReason says why an address is not valid.
type ValidationReason string

const (
	ValidationInvalidSyntax ValidationReason = "invalid_syntax"
	ValidationNoMX          ValidationReason = "no_mx"
	ValidationNullMX        ValidationReason = "null_mx"
	ValidationDisposable    ValidationReason = "disposable"
	ValidationRole          ValidationReason = "role"
	ValidationSuppressed    ValidationReason = "suppressed"
)

// ValidationChecks are the checks behind a validation answer.
type ValidationChecks struct {
	Syntax bool `json:"syntax"`
	// MX is nil when DNS could not be checked.
	MX         *bool `json:"mx"`
	Disposable bool  `json:"disposable"`
	Role       bool  `json:"role"`
	Suppressed bool  `json:"suppressed"`
}

// ValidateEmailResponse is the answer of Validate.
type ValidateEmailResponse struct {
	// Email is the bare, lowercased address when it could be read, else the input.
	Email   string             `json:"email"`
	Valid   bool               `json:"valid"`
	Reasons []ValidationReason `json:"reasons"`
	Checks  ValidationChecks   `json:"checks"`
	// Suggestion is a likely fix for a typo, e.g. the domain gmail.com for gmial.com.
	Suggestion string `json:"suggestion,omitempty"`
}

// Validate checks an address: syntax, MX records, disposable and role
// addresses, and the workspace suppression list. POST /v1/validate.
func (c *Client) Validate(ctx context.Context, email string) (*ValidateEmailResponse, error) {
	out := new(ValidateEmailResponse)
	// Validation changes nothing on the server, so it is safe to retry.
	err := c.http.do(ctx, request{
		method:      http.MethodPost,
		path:        "/validate",
		body:        map[string]string{"email": email},
		safeToRetry: true,
	}, out)
	return result(out, err)
}

// result returns out, or nil when err is set, so callers never get half a value.
func result[T any](out *T, err error) (*T, error) {
	if err != nil {
		return nil, err
	}
	return out, nil
}
