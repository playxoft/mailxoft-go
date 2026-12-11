# Changelog

All notable changes to `github.com/playxoft/mailxoft-go`. Versions follow [semantic versioning](https://semver.org).

## 0.1.0

The first public release.

- `mailxoft.New()` reads the API key from `MAILXOFT_API_KEY` and the base URL from `MAILXOFT_API_URL`, else uses the hosted Mailxoft at `https://mail.playxoft.com`. `mailxoft.NewClient(apiKey, opts...)` takes the key directly.
- Every operation of the API: emails (send, batch, list, get, reschedule, cancel, opens and clicks), analytics, OTP codes, magic links, address validation, domains, templates, audiences, contacts, broadcasts, webhook endpoints, suppressions and inbound email.
- `VerifyWebhook` checks the `Mailxoft-Signature` header and returns the typed event.
- Failed calls return `*mailxoft.Error` with `Status`, `Code`, `Message`, `Docs`, `Details`, `RequestID` and `RetryAfter`.
- Retries with backoff for 429, 5xx, network errors and timeouts, and an idempotency key on every send so retries never send twice.
- `List` and `ListAll` for every list, with cursor pagination.
- The base URL must use https; plain http is only allowed for localhost, 127.0.0.1 and [::1]. Redirects are never followed.
