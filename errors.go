package mailxoft

import (
	"encoding/json"
	"fmt"
	"time"
)

// ErrorCode is a stable error code. The API may add codes; unknown ones are
// passed through as they are.
type ErrorCode string

// Codes the API answers with. See https://mail.playxoft.com/docs for each one.
const (
	CodeBadRequest             ErrorCode = "bad_request"
	CodeUnauthorized           ErrorCode = "unauthorized"
	CodeInvalidAPIKey          ErrorCode = "invalid_api_key"
	CodeAPIKeyRevoked          ErrorCode = "api_key_revoked"
	CodeForbidden              ErrorCode = "forbidden"
	CodeRestrictedAPIKey       ErrorCode = "restricted_api_key"
	CodeDomainNotVerified      ErrorCode = "domain_not_verified"
	CodeDomainNotAllowed       ErrorCode = "domain_not_allowed"
	CodeWorkspacePaused        ErrorCode = "workspace_paused"
	CodePlanFeatureUnavailable ErrorCode = "plan_feature_unavailable"
	CodePlanLimitReached       ErrorCode = "plan_limit_reached"
	CodeStorageLimitReached    ErrorCode = "storage_limit_reached"
	CodeNotFound               ErrorCode = "not_found"
	CodeTemplateNotFound       ErrorCode = "template_not_found"
	CodeConflict               ErrorCode = "conflict"
	CodeIdempotencyConflict    ErrorCode = "idempotency_conflict"
	CodeEmailNotCancelable     ErrorCode = "email_not_cancelable"
	CodeEmailNotReschedulable  ErrorCode = "email_not_reschedulable"
	CodeBroadcastNotSendable   ErrorCode = "broadcast_not_sendable"
	CodeBroadcastNotCancelable ErrorCode = "broadcast_not_cancelable"
	CodePayloadTooLarge        ErrorCode = "payload_too_large"
	CodeValidationError        ErrorCode = "validation_error"
	CodeTemplateRenderError    ErrorCode = "template_render_error"
	CodeRecipientSuppressed    ErrorCode = "recipient_suppressed"
	CodeRateLimited            ErrorCode = "rate_limited"
	CodeQuotaExceededDaily     ErrorCode = "quota_exceeded_daily"
	CodeQuotaExceededMonthly   ErrorCode = "quota_exceeded_monthly"
	CodeInternalError          ErrorCode = "internal_error"
	CodeSESError               ErrorCode = "ses_error"
	CodeCloudflareError        ErrorCode = "cloudflare_error"
)

// Codes the SDK sets itself when there is no usable API answer.
const (
	// CodeNetworkError: the request did not reach the API (Status is 0).
	CodeNetworkError ErrorCode = "network_error"
	// CodeTimeout: no answer within the timeout (Status is 0).
	CodeTimeout ErrorCode = "timeout"
	// CodeUnexpectedResponse: the answer was not the JSON the SDK expected, for
	// example an HTML error page from a proxy. Status is the HTTP status.
	CodeUnexpectedResponse ErrorCode = "unexpected_response"
)

// Error is returned for every failed API call, after retries.
//
//	var apiErr *mailxoft.Error
//	if errors.As(err, &apiErr) && apiErr.Code == mailxoft.CodeDomainNotVerified { ... }
type Error struct {
	// Status is the HTTP status, or 0 when no answer arrived (network error or timeout).
	Status  int
	Code    ErrorCode
	Message string
	// Docs links to the docs for this code. Empty for the SDK's own codes.
	Docs string
	// Details is extra information as raw JSON, e.g. each validation problem.
	Details json.RawMessage
	// RequestID is the x-request-id (or Cloudflare cf-ray) header. Include it when you report a problem.
	RequestID string
	// RetryAfter is the wait the Retry-After header asked for. Zero when there was none.
	RetryAfter time.Duration

	hasRetryAfter bool
	cause         error
}

func (e *Error) Error() string {
	if e.Status == 0 {
		return fmt.Sprintf("mailxoft: %s: %s", e.Code, e.Message)
	}
	return fmt.Sprintf("mailxoft: %s (HTTP %d): %s", e.Code, e.Status, e.Message)
}

// Unwrap returns the underlying network error, if any.
func (e *Error) Unwrap() error { return e.cause }

// WebhookErrorCode says why a webhook request was refused.
type WebhookErrorCode string

const (
	// WebhookMissingSignature: no Mailxoft-Signature header.
	WebhookMissingSignature WebhookErrorCode = "missing_signature"
	// WebhookInvalidSignature: the header is malformed, or the signature does not match.
	WebhookInvalidSignature WebhookErrorCode = "invalid_signature"
	// WebhookTimestampOutOfRange: the signature is older (or newer) than the tolerance.
	WebhookTimestampOutOfRange WebhookErrorCode = "timestamp_out_of_range"
	// WebhookInvalidPayload: the signed body is not a Mailxoft event.
	WebhookInvalidPayload WebhookErrorCode = "invalid_payload"
)

// WebhookError is returned by VerifyWebhook when a request did not come from
// Mailxoft, or is too old. Answer 400 for it.
type WebhookError struct {
	Code    WebhookErrorCode
	Message string
}

func (e *WebhookError) Error() string {
	return fmt.Sprintf("mailxoft: %s: %s", e.Code, e.Message)
}
