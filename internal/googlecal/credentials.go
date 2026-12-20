package googlecal

import (
	"encoding/json"
	"errors"
	"fmt"

	"golang.org/x/oauth2"
	"golang.org/x/oauth2/endpoints"

	"github.com/Xeei/PersonalSpace/internal/secrets"
)

// Keychain keys. The client ID and secret are kept together as one item.
const (
	clientKey       = "google-oauth-client"
	refreshTokenKey = "google-refresh-token"
)

// readonlyScope lets the Dashboard read calendars and nothing else.
const readonlyScope = "https://www.googleapis.com/auth/calendar.readonly"

// ErrNoClient means no OAuth client is stored yet, so `--client-file` is needed.
var ErrNoClient = errors.New("no Google OAuth client stored")

// SaveClient stores the OAuth client's ID and secret in the secret store.
func SaveClient(store secrets.Store, c Client) error {
	b, err := json.Marshal(c)
	if err != nil {
		return err
	}
	return store.Set(clientKey, string(b))
}

// LoadClient reads the stored OAuth client, or returns an error wrapping ErrNoClient.
func LoadClient(store secrets.Store) (Client, error) {
	v, err := store.Get(clientKey)
	if errors.Is(err, secrets.ErrNotFound) {
		return Client{}, ErrNoClient
	}
	if err != nil {
		return Client{}, err
	}
	var c Client
	if err := json.Unmarshal([]byte(v), &c); err != nil || c.ID == "" || c.Secret == "" {
		return Client{}, fmt.Errorf("the OAuth client stored in Keychain is unreadable; store it again with --client-file: %w", ErrNoClient)
	}
	return c, nil
}

// SaveRefreshToken stores the refresh token from a completed sign-in.
func SaveRefreshToken(store secrets.Store, token string) error {
	return store.Set(refreshTokenKey, token)
}

func oauthConfig(c Client, redirectURL string) *oauth2.Config {
	return &oauth2.Config{
		ClientID:     c.ID,
		ClientSecret: c.Secret,
		Endpoint:     endpoints.Google,
		RedirectURL:  redirectURL,
		Scopes:       []string{readonlyScope},
	}
}
