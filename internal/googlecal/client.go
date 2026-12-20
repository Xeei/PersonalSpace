// Package googlecal connects the Calendar Widget to Google Calendar: the OAuth
// client, the one-time browser sign-in, and the Source adapter.
package googlecal

import (
	"encoding/json"
	"errors"
	"fmt"
)

// Client is a desktop-app OAuth client from Google Cloud.
type Client struct {
	ID     string `json:"client_id"`
	Secret string `json:"client_secret"`
}

const desktopHint = "create an OAuth client of type \"Desktop app\" in Google Cloud Console and download its JSON"

// ParseClientFile reads the OAuth client JSON downloaded from Google Cloud. Only a
// desktop-app client works, since sign-in uses a loopback redirect.
func ParseClientFile(data []byte) (Client, error) {
	var file struct {
		Installed *Client         `json:"installed"`
		Web       json.RawMessage `json:"web"`
	}
	if err := json.Unmarshal(data, &file); err != nil {
		return Client{}, fmt.Errorf("not a Google OAuth client JSON file (%v); %s", err, desktopHint)
	}
	switch {
	case file.Installed != nil:
	case file.Web != nil:
		return Client{}, errors.New("this is a \"Web application\" OAuth client; " + desktopHint)
	default:
		return Client{}, errors.New("this file holds no desktop-app OAuth client; " + desktopHint)
	}
	c := *file.Installed
	if c.ID == "" {
		return Client{}, errors.New("the OAuth client JSON has no client_id; " + desktopHint)
	}
	if c.Secret == "" {
		return Client{}, errors.New("the OAuth client JSON has no client_secret; " + desktopHint)
	}
	return c, nil
}
