package mailxoft

import (
	"strings"
	"testing"
)

func TestNewReadsTheKeyAndURLFromTheEnvironment(t *testing.T) {
	api := newFakeAPI(t)
	t.Setenv(APIKeyEnv, " mx_live_from_env ")
	t.Setenv(APIURLEnv, api.server.URL+"/v1/")
	if _, err := New().Domains.Get(ctx, "dom_1"); err != nil {
		t.Fatal(err)
	}
	got := api.Calls()[0]
	if got.Header.Get("Authorization") != "Bearer mx_live_from_env" || got.Path != "/v1/domains/dom_1" {
		t.Errorf("got %q to %s", got.Header.Get("Authorization"), got.Path)
	}
}

func TestDefaultBaseURLIsTheHostedMailxoft(t *testing.T) {
	t.Setenv(APIKeyEnv, "mx_test_abc")
	t.Setenv(APIURLEnv, "")
	c := New()
	if c.http.configErr != nil || c.http.baseURL != DefaultBaseURL || DefaultBaseURL != "https://mail.playxoft.com" {
		t.Errorf("base URL = %q, err = %v", c.http.baseURL, c.http.configErr)
	}
	if c.http.timeout != defaultTimeout || c.http.maxRetries != defaultMaxRetries {
		t.Errorf("timeout %v, retries %d", c.http.timeout, c.http.maxRetries)
	}
}

func TestArgumentsWinOverTheEnvironment(t *testing.T) {
	t.Setenv(APIKeyEnv, "mx_live_env")
	t.Setenv(APIURLEnv, "https://env.example.com")
	c := NewClient("mx_test_arg", WithBaseURL("https://mail.example.com/"))
	if c.http.apiKey != "mx_test_arg" || c.http.baseURL != "https://mail.example.com" {
		t.Errorf("key %q, url %q", c.http.apiKey, c.http.baseURL)
	}
}

func TestBaseURLAcceptsATrailingSlashOrV1(t *testing.T) {
	for _, given := range []string{"https://mail.example.com", "https://mail.example.com/", "https://mail.example.com/v1", "https://mail.example.com/v1/"} {
		if got, err := resolveBaseURL(given); err != nil || got != "https://mail.example.com" {
			t.Errorf("%q gave %q, %v", given, got, err)
		}
	}
}

func TestAMissingKeyFailsEveryCallWithAClearMessage(t *testing.T) {
	api := newFakeAPI(t)
	t.Setenv(APIKeyEnv, "")
	_, err := New(WithBaseURL(api.server.URL)).Emails.Send(ctx, testEmail)
	if err == nil || !strings.HasPrefix(err.Error(), "mailxoft: no API key. Set the MAILXOFT_API_KEY environment variable") {
		t.Fatalf("err = %v", err)
	}
	if len(api.Calls()) != 0 {
		t.Error("a call was made without a key")
	}
}

func TestKeysThatDoNotLookRightGetAHintButNeverEchoTheKey(t *testing.T) {
	cases := map[string]string{
		"sk_live_super_secret_value":   "Keys start with mx_live_ or mx_test_.",
		"Bearer mx_live_secret_value":  `Leave out "Bearer "`,
		"whsec_secret_value":           "webhook signing secret",
		`"mx_live_secret_value"`:       "Remove the quotes",
		"'mx_live_secret_value_quote'": "Remove the quotes",
	}
	for key, hint := range cases {
		_, err := NewClient(key).Emails.Get(ctx, "em_1")
		if err == nil || !strings.Contains(err.Error(), "does not look right") || !strings.Contains(err.Error(), hint) {
			t.Errorf("%s: err = %v", key, err)
			continue
		}
		if strings.Contains(err.Error(), "secret_value") {
			t.Errorf("the key leaked into the message: %v", err)
		}
	}
}

func TestABaseURLThatIsNotAFullURLFails(t *testing.T) {
	for _, given := range []string{"mail.example.com", "ftp://mail.example.com", "not a url"} {
		_, err := NewClient(testKey, WithBaseURL(given)).Emails.Get(ctx, "em_1")
		if err == nil || !strings.Contains(err.Error(), "is not a full URL. Use one like https://mail.example.com.") {
			t.Errorf("%q: err = %v", given, err)
		}
	}
}

func TestPlainHTTPIsOnlyAllowedForLocalhost(t *testing.T) {
	for _, local := range []string{"http://localhost:8787", "http://LOCALHOST", "http://127.0.0.1:8787/v1", "http://[::1]:8787"} {
		if _, err := resolveBaseURL(local); err != nil {
			t.Errorf("%s: %v", local, err)
		}
	}
	for _, remote := range []string{"http://mail.example.com", "http://10.0.0.5", "HTTP://mail.example.com"} {
		_, err := NewClient(testKey, WithBaseURL(remote)).Emails.Get(ctx, "em_1")
		if err == nil || !strings.Contains(err.Error(), "must use https. Plain http is only allowed for localhost, 127.0.0.1 and [::1].") {
			t.Errorf("%s: err = %v", remote, err)
		}
	}
}

func TestABadBaseURLIsNeverEchoed(t *testing.T) {
	// With the two variables swapped, the "URL" is the API key.
	t.Setenv(APIKeyEnv, "mx_live_key")
	t.Setenv(APIURLEnv, "mx_live_super_secret_value")
	_, err := New().Emails.Get(ctx, "em_1")
	if err == nil || strings.Contains(err.Error(), "secret_value") || !strings.Contains(err.Error(), "(from MAILXOFT_API_URL)") {
		t.Errorf("err = %v", err)
	}
	t.Setenv(APIURLEnv, "http://mail.example.com/?key=mx_live_super_secret_value")
	_, err = New().Emails.Get(ctx, "em_1")
	if err == nil || strings.Contains(err.Error(), "secret_value") {
		t.Errorf("err = %v", err)
	}
}
