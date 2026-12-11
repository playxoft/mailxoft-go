package mailxoft

// Where the client gets its API key and base URL: the arguments, then the
// environment, then the defaults.

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"strings"
)

var keyPrefixes = []string{"mx_live_", "mx_test_"}

const missingKey = "mailxoft: no API key. Set the " + APIKeyEnv + " environment variable, " +
	`or pass it: mailxoft.NewClient("mx_live_..."). ` +
	"Create a key in the Mailxoft dashboard, under API keys."

// readEnv returns an environment variable without surrounding spaces.
func readEnv(name string) string {
	return strings.TrimSpace(os.Getenv(name))
}

// keyProblem says why key cannot be a Mailxoft API key, or "" when it looks fine.
// The key itself is never put in the message.
func keyProblem(key string) string {
	for _, prefix := range keyPrefixes {
		if strings.HasPrefix(key, prefix) {
			return ""
		}
	}
	hint := ""
	switch {
	case len(key) >= 7 && strings.EqualFold(key[:7], "bearer "):
		hint = ` Leave out "Bearer ": pass only the key.`
	case strings.HasPrefix(key, "whsec_"):
		hint = " This looks like a webhook signing secret, not an API key."
	case strings.HasPrefix(key, `"`) || strings.HasPrefix(key, "'"):
		hint = " Remove the quotes around it."
	}
	return "mailxoft: the API key does not look right. Keys start with mx_live_ or mx_test_." + hint
}

// resolveAPIKey returns the given key, else MAILXOFT_API_KEY, or an error that
// says what is wrong.
func resolveAPIKey(given string) (string, error) {
	key := strings.TrimSpace(given)
	if key == "" {
		key = readEnv(APIKeyEnv)
	}
	if key == "" {
		return "", errors.New(missingKey)
	}
	if problem := keyProblem(key); problem != "" {
		return "", errors.New(problem)
	}
	return key, nil
}

// resolveBaseURL returns the given URL, else MAILXOFT_API_URL, else the hosted
// Mailxoft. It accepts "https://host", "https://host/" and "https://host/v1",
// and returns "https://host".
//
// Plain http is only allowed for a local instance, so a typo never sends the
// API key in cleartext. The errors never repeat the value: if the two
// environment variables were swapped, it would be the API key.
func resolveBaseURL(given string) (string, error) {
	value := strings.TrimSpace(given)
	source := "WithBaseURL"
	if value == "" {
		value = readEnv(APIURLEnv)
		source = APIURLEnv
	}
	if value == "" {
		value = DefaultBaseURL
	}
	parsed, err := url.Parse(value)
	if err != nil || parsed.Host == "" || (!strings.EqualFold(parsed.Scheme, "https") && !strings.EqualFold(parsed.Scheme, "http")) {
		return "", fmt.Errorf("mailxoft: the base URL (from %s) is not a full URL. Use one like https://mail.example.com.", source)
	}
	if strings.EqualFold(parsed.Scheme, "http") && !isLocalHost(parsed.Hostname()) {
		return "", fmt.Errorf("mailxoft: the base URL (from %s) must use https. Plain http is only allowed for localhost, 127.0.0.1 and [::1].", source)
	}
	value = strings.TrimRight(value, "/")
	return strings.TrimSuffix(value, "/v1"), nil
}

// isLocalHost reports a host on this machine, where plain http is safe.
func isLocalHost(host string) bool {
	return strings.EqualFold(host, "localhost") || host == "127.0.0.1" || host == "::1"
}
