package mailxoft_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/playxoft/mailxoft-go"
)

// These examples compile with the package but do not run: they need an API key.

func Example() {
	ctx := context.Background()
	client := mailxoft.New() // reads MAILXOFT_API_KEY

	sent, err := client.Emails.Send(ctx, &mailxoft.SendEmailParams{
		From:    "Acme <hello@example.com>",
		To:      []string{"you@example.com"},
		Subject: "Hello",
		HTML:    "<p>It works.</p>",
	})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(sent.ID)
}

func ExampleEmailsService_Send_template() {
	ctx := context.Background()
	client := mailxoft.New()

	_, err := client.Emails.Send(ctx, &mailxoft.SendEmailParams{
		From:      "Acme <hello@example.com>",
		To:        []string{"you@example.com"},
		Template:  "welcome",
		Variables: map[string]any{"first_name": "Ada"},
	}, mailxoft.WithIdempotencyKey("welcome-user-123"))
	if err != nil {
		log.Fatal(err)
	}
}

func ExampleError() {
	ctx := context.Background()
	client := mailxoft.New()

	_, err := client.Emails.Send(ctx, &mailxoft.SendEmailParams{From: "Acme <hello@example.com>", To: []string{"you@example.com"}, Subject: "Hi", Text: "Hi"})
	var apiErr *mailxoft.Error
	if errors.As(err, &apiErr) {
		switch apiErr.Code {
		case mailxoft.CodeDomainNotVerified:
			log.Print("Verify example.com in the dashboard first.")
		case mailxoft.CodeRateLimited:
			log.Printf("Slow down, try again in %s.", apiErr.RetryAfter)
		default:
			log.Print(apiErr.Code, apiErr.Message, apiErr.RequestID)
		}
	}
}

func ExampleContactsService_ListAll() {
	ctx := context.Background()
	client := mailxoft.New()

	it := client.Contacts.ListAll(ctx, &mailxoft.ListContactsParams{AudienceID: "aud_123", Status: "subscribed"})
	for it.Next() {
		fmt.Println(it.Current().Email)
	}
	if err := it.Err(); err != nil {
		log.Fatal(err)
	}
}

func ExampleBroadcastsService_Schedule() {
	ctx := context.Background()
	client := mailxoft.New()

	audience, err := client.Audiences.Create(ctx, &mailxoft.CreateAudienceParams{Name: "Newsletter"})
	if err != nil {
		log.Fatal(err)
	}
	draft, err := client.Broadcasts.Create(ctx, &mailxoft.CreateBroadcastParams{
		Name:       "December news",
		From:       "Acme <news@example.com>",
		Subject:    "December at Acme",
		HTML:       "<p>Hi {{first_name}}, ...</p>",
		AudienceID: audience.ID,
	})
	if err != nil {
		log.Fatal(err)
	}
	_, err = client.Broadcasts.Schedule(ctx, draft.ID, time.Date(2026, 12, 24, 9, 0, 0, 0, time.UTC))
	if err != nil {
		log.Fatal(err)
	}
}

func ExampleVerifyWebhook() {
	secret := os.Getenv("MAILXOFT_WEBHOOK_SECRET")

	http.HandleFunc("/webhooks/mailxoft", func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			http.Error(w, "cannot read body", http.StatusBadRequest)
			return
		}
		event, err := mailxoft.VerifyWebhook(body, r.Header.Get(mailxoft.WebhookSignatureHeader), secret)
		if err != nil {
			http.Error(w, "invalid signature", http.StatusBadRequest)
			return
		}
		if event.Type == mailxoft.EventEmailBounced && event.Email.Bounce != nil && event.Email.Bounce.Type == "hard" {
			log.Printf("hard bounce for %v", event.Email.To)
		}
		w.WriteHeader(http.StatusNoContent)
	})
}
