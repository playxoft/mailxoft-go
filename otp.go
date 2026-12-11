package mailxoft

import (
	"context"
	"net/http"
	"time"
)

// A send always carries an idempotency key, so a retry never emails a second
// code or link. A verify is never retried: a retry could use up a code that
// already worked.

// OTPSendParams is the body of POST /v1/otp/send.
type OTPSendParams struct {
	// Email is a bare address, e.g. you@example.com.
	Email string `json:"email"`
	// Purpose is what the code is for, e.g. login. Lowercase letters, numbers, - and _.
	Purpose string `json:"purpose"`
	// Length is the number of digits, 4 to 10. Zero uses the default (6).
	Length int `json:"length,omitempty"`
	// ExpiresIn is how many seconds the code stays valid, 60 to 3600. Zero uses the default (600).
	ExpiresIn int    `json:"expires_in,omitempty"`
	From      string `json:"from"`
	// Template is the slug of a template to send instead of the built-in email.
	// It gets the variables code, app_name and expires_in_minutes.
	Template string `json:"template,omitempty"`
	// AppName is shown in the email. Default: the display name of From, then the workspace name.
	AppName string `json:"app_name,omitempty"`
}

// OTPSendResponse is the answer of OTPService.Send.
type OTPSendResponse struct {
	ID        string    `json:"id"`
	ExpiresAt time.Time `json:"expires_at"`
	// TestCode is set only with a test key (mx_test_...), so tests can verify the code.
	TestCode string `json:"test_code,omitempty"`
	// Warnings, only with a test key: what a live key would refuse the email for.
	Warnings []string `json:"warnings,omitempty"`
}

// OTPVerifyParams is the body of POST /v1/otp/verify.
type OTPVerifyParams struct {
	Email   string `json:"email"`
	Purpose string `json:"purpose"`
	Code    string `json:"code"`
}

// OTPVerifyResponse is the answer of OTPService.Verify.
type OTPVerifyResponse struct {
	Valid bool `json:"valid"`
	// Reason says why a code did not work: expired, invalid, too_many_attempts or not_found.
	Reason string `json:"reason,omitempty"`
}

// OTPService sends and checks one-time codes.
type OTPService struct {
	http *transport
}

// Send emails a one-time code. POST /v1/otp/send.
func (s *OTPService) Send(ctx context.Context, params *OTPSendParams, opts ...RequestOption) (*OTPSendResponse, error) {
	out := new(OTPSendResponse)
	err := s.http.do(ctx, request{
		method:         http.MethodPost,
		path:           "/otp/send",
		body:           orEmpty(params),
		idempotencyKey: idempotencyKey(opts),
	}, out)
	return result(out, err)
}

// Verify checks a code. POST /v1/otp/verify. A code works once.
func (s *OTPService) Verify(ctx context.Context, params *OTPVerifyParams) (*OTPVerifyResponse, error) {
	out := new(OTPVerifyResponse)
	err := s.http.do(ctx, request{method: http.MethodPost, path: "/otp/verify", body: orEmpty(params)}, out)
	return result(out, err)
}

// IsValid is a shortcut for Verify(...).Valid.
func (s *OTPService) IsValid(ctx context.Context, params *OTPVerifyParams) (bool, error) {
	out, err := s.Verify(ctx, params)
	if err != nil {
		return false, err
	}
	return out.Valid, nil
}

// MagicLinkSendParams is the body of POST /v1/magic-links/send.
type MagicLinkSendParams struct {
	Email   string `json:"email"`
	Purpose string `json:"purpose"`
	// RedirectURL is the link in the email, with token=<token> added to its query.
	RedirectURL string `json:"redirect_url"`
	// ExpiresIn is how many seconds the link stays valid, 60 to 86400. Zero uses the default (900).
	ExpiresIn int    `json:"expires_in,omitempty"`
	From      string `json:"from"`
	// AppName is shown in the email. Default: the display name of From, then the workspace name.
	AppName string `json:"app_name,omitempty"`
}

// MagicLinkSendResponse is the answer of MagicLinksService.Send.
type MagicLinkSendResponse struct {
	ID        string    `json:"id"`
	ExpiresAt time.Time `json:"expires_at"`
	// TestToken is set only with a test key (mx_test_...), so tests can verify the link.
	TestToken string `json:"test_token,omitempty"`
	// Warnings, only with a test key: what a live key would refuse the email for.
	Warnings []string `json:"warnings,omitempty"`
}

// MagicLinkVerifyParams is the body of POST /v1/magic-links/verify.
type MagicLinkVerifyParams struct {
	Token string `json:"token"`
	// Purpose, when given, makes a link sent for another purpose invalid.
	Purpose string `json:"purpose,omitempty"`
}

// MagicLinkVerifyResponse is the answer of MagicLinksService.Verify.
type MagicLinkVerifyResponse struct {
	Valid   bool   `json:"valid"`
	Email   string `json:"email,omitempty"`
	Purpose string `json:"purpose,omitempty"`
	// Reason says why a link did not work: expired, invalid, already_used or not_found.
	Reason string `json:"reason,omitempty"`
}

// MagicLinksService sends and checks sign-in links.
type MagicLinksService struct {
	http *transport
}

// Send emails a link to RedirectURL?token=<token>. POST /v1/magic-links/send.
func (s *MagicLinksService) Send(ctx context.Context, params *MagicLinkSendParams, opts ...RequestOption) (*MagicLinkSendResponse, error) {
	out := new(MagicLinkSendResponse)
	err := s.http.do(ctx, request{
		method:         http.MethodPost,
		path:           "/magic-links/send",
		body:           orEmpty(params),
		idempotencyKey: idempotencyKey(opts),
	}, out)
	return result(out, err)
}

// Verify checks a token. POST /v1/magic-links/verify. A token works once; on
// success the answer has the Email.
func (s *MagicLinksService) Verify(ctx context.Context, params *MagicLinkVerifyParams) (*MagicLinkVerifyResponse, error) {
	out := new(MagicLinkVerifyResponse)
	err := s.http.do(ctx, request{method: http.MethodPost, path: "/magic-links/verify", body: orEmpty(params)}, out)
	return result(out, err)
}
