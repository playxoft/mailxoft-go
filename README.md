# Mailxoft Go SDK

[![Go Reference](https://pkg.go.dev/badge/github.com/playxoft/mailxoft-go.svg)](https://pkg.go.dev/github.com/playxoft/mailxoft-go)
[![Test](https://github.com/playxoft/mailxoft-go/actions/workflows/test.yml/badge.svg)](https://github.com/playxoft/mailxoft-go/actions/workflows/test.yml)
[![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)

The official Go client for the [Mailxoft](https://mail.playxoft.com) email API. Standard library only, Go 1.21 or newer.

## Install

```bash
go get github.com/playxoft/mailxoft-go
```

## Quick start

Create an API key in the Mailxoft dashboard (**API keys**) and put it in your environment as `MAILXOFT_API_KEY`.

```go
client := mailxoft.New() // reads MAILXOFT_API_KEY

sent, err := client.Emails.Send(ctx, &mailxoft.SendEmailParams{
	From:    "Acme <hello@example.com>",
	To:      []string{"you@example.com"},
	Subject: "Hello",
	HTML:    "<p>It works.</p>",
})
```

A test key (`mx_test_...`) runs every check but never sends, and works before your domain is verified. The answer then lists what a live key would refuse in `sent.Warnings`.

## Examples

### Send with a template

```go
client.Emails.Send(ctx, &mailxoft.SendEmailParams{
	From:      "Acme <hello@example.com>",
	To:        []string{"you@example.com"},
	Template:  "welcome",
	Variables: map[string]any{"first_name": "Ada"},
}, mailxoft.WithIdempotencyKey("welcome-user-123"))
```

Every send carries an `Idempotency-Key`, so the SDK's own retries never send twice. Pass your own key (an order ID, a user ID) so your code running twice does not send twice either.

### Domains

```go
domain, err := client.Domains.Create(ctx, &mailxoft.CreateDomainParams{Name: "example.com"})
for _, record := range domain.Records {
	fmt.Println(record.Type, record.Name, record.Value) // add these at your DNS host
}
domain, err = client.Domains.Verify(ctx, domain.ID)
```

### Templates with data

```go
template, err := client.Templates.Create(ctx, &mailxoft.CreateTemplateParams{
	Name:    "Welcome",
	Subject: "Welcome, {{first_name}}",
	HTML:    "<p>Hi {{first_name}}, thanks for joining Acme.</p>",
})
preview, err := client.Templates.Render(ctx, template.Slug, &mailxoft.RenderTemplateParams{
	Variables: map[string]any{"first_name": "Ada"},
})
```

### Contacts and broadcasts

```go
audience, err := client.Audiences.Create(ctx, &mailxoft.CreateAudienceParams{Name: "Newsletter"})
client.Contacts.Bulk(ctx, &mailxoft.BulkContactsParams{
	Contacts:   []mailxoft.ContactInput{{Email: "you@example.com", FirstName: "Ada"}},
	AudienceID: audience.ID,
})
draft, err := client.Broadcasts.Create(ctx, &mailxoft.CreateBroadcastParams{
	Name:       "December news",
	From:       "Acme <news@example.com>",
	Subject:    "December at Acme",
	HTML:       "<p>Hi {{first_name}}, ...</p>",
	AudienceID: audience.ID,
})
client.Broadcasts.Schedule(ctx, draft.ID, time.Date(2026, 12, 24, 9, 0, 0, 0, time.UTC))
```

Every list has `List` (one page) and `ListAll`, which fetches pages as you go:

```go
it := client.Contacts.ListAll(ctx, &mailxoft.ListContactsParams{AudienceID: audience.ID, Status: "subscribed"})
for it.Next() {
	fmt.Println(it.Current().Email)
}
if err := it.Err(); err != nil {
	log.Fatal(err)
}
```

To clear a field on update, use `mailxoft.Clear`; to set one that can be cleared, use `mailxoft.Set`:

```go
client.Inbound.Addresses.Update(ctx, id, &mailxoft.UpdateInboundAddressParams{ForwardTo: mailxoft.Clear[string]()})
```

### Inbound email

```go
address, err := client.Inbound.Addresses.Create(ctx, &mailxoft.CreateInboundAddressParams{
	Address: "support@inbound.example.com",
})
unread, err := client.Inbound.Emails.List(ctx, &mailxoft.ListInboundEmailsParams{Unread: mailxoft.Bool(true)})
email, err := client.Inbound.Emails.Get(ctx, unread.Data[0].ID) // body and download links
client.Inbound.Emails.MarkRead(ctx, email.ID)
```

### Webhooks

Create an endpoint once and store its secret (it is shown only once):

```go
endpoint, err := client.Webhooks.Create(ctx, &mailxoft.CreateWebhookEndpointParams{
	URL:    "https://example.com/webhooks/mailxoft",
	Events: []mailxoft.WebhookEventType{mailxoft.EventEmailBounced, mailxoft.EventEmailReceived},
})
// save endpoint.Secret
```

Then check every request with the raw body. No API key is needed for this:

```go
http.HandleFunc("/webhooks/mailxoft", func(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	event, err := mailxoft.VerifyWebhook(body, r.Header.Get(mailxoft.WebhookSignatureHeader), secret)
	if err != nil {
		http.Error(w, "invalid signature", http.StatusBadRequest)
		return
	}
	switch event.Type {
	case mailxoft.EventEmailBounced:
		log.Println("bounced:", event.Email.To)
	case mailxoft.EventEmailReceived:
		log.Println("received:", event.Received.Subject)
	}
	w.WriteHeader(http.StatusNoContent)
})
```

`event.ID` stays the same on retries, so use it to drop duplicates.

## Errors

Every failed call returns a `*mailxoft.Error` with the HTTP `Status`, a stable `Code`, the `Message`, a `Docs` link and the `RequestID`:

```go
var apiErr *mailxoft.Error
if errors.As(err, &apiErr) {
	switch apiErr.Code {
	case mailxoft.CodeDomainNotVerified:
		// verify the domain first
	case mailxoft.CodeRateLimited:
		// wait apiErr.RetryAfter
	}
}
```

The SDK adds three codes of its own: `network_error` and `timeout` (Status 0), and `unexpected_response` for an answer that is not the API's JSON. Webhook checks return a `*mailxoft.WebhookError`.

## Configuration

```go
client := mailxoft.NewClient("mx_live_...",
	mailxoft.WithBaseURL("https://mail.example.com"), // a self-hosted instance
	mailxoft.WithTimeout(10*time.Second),             // per attempt, default 30 s
	mailxoft.WithMaxRetries(3),                       // default 2
	mailxoft.WithHTTPClient(&http.Client{}),
)
```

| Setting | Default |
|---|---|
| API key | `MAILXOFT_API_KEY` |
| Base URL | `MAILXOFT_API_URL`, else `https://mail.playxoft.com` (`mailxoft.DefaultBaseURL`) |
| Timeout | 30 seconds per attempt |
| Retries | 2, after a 429, a 5xx, a network error or a timeout, with backoff and `Retry-After` |

The base URL must use `https`. Plain `http://` is only allowed for `localhost`, `127.0.0.1` and `[::1]`, so a typo never sends your key in cleartext. Redirects are never followed: a redirect answer is an `unexpected_response` error.

`New` never fails. When the key is missing or does not look like a Mailxoft key, or the base URL is not allowed, every call returns an error that says what to fix. Neither the key nor the URL is ever printed.

## Docs

Full docs and the API reference: [mail.playxoft.com/docs](https://mail.playxoft.com/docs).

## Releasing

Go modules are released with git tags. To publish a version, tag it and push the tag:

```bash
git tag v0.1.0
git push origin v0.1.0
```

[pkg.go.dev](https://pkg.go.dev/github.com/playxoft/mailxoft-go) picks it up on the next `go get`.

## License

[MIT](LICENSE)
