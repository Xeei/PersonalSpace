package googlecal

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sync"
	"time"

	"golang.org/x/oauth2"

	"github.com/Xeei/PersonalSpace/internal/calendar"
	"github.com/Xeei/PersonalSpace/internal/secrets"
)

const eventsURL = "https://www.googleapis.com/calendar/v3/calendars/%s/events"

// Source is the real Calendar Source: a thin adapter over the Google Calendar
// API. It reads its credentials from the secret store on each call, so a
// sign-in made while the Dashboard runs takes effect without a restart.
type Source struct {
	Store secrets.Store

	mu       sync.Mutex
	tokens   oauth2.TokenSource
	tokensOf credentials // what tokens was built from
}

type credentials struct {
	client       Client
	refreshToken string
}

var _ calendar.Source = (*Source)(nil)

// Events lists the events in the given calendars that overlap [from, to).
func (s *Source) Events(ctx context.Context, calendarIDs []string, from, to time.Time) ([]calendar.Event, error) {
	tokens, err := s.tokenSource()
	if err != nil {
		return nil, err
	}
	httpClient := oauth2.NewClient(ctx, tokens)

	var events []calendar.Event
	for _, id := range calendarIDs {
		got, err := listEvents(ctx, httpClient, id, from, to)
		if err != nil {
			return nil, err
		}
		events = append(events, got...)
	}
	return events, nil
}

func (s *Source) tokenSource() (oauth2.TokenSource, error) {
	client, err := LoadClient(s.Store)
	if errors.Is(err, ErrNoClient) {
		return nil, fmt.Errorf("%v: %w", err, calendar.ErrNotSetUp)
	}
	if err != nil {
		return nil, err
	}
	refreshToken, err := s.Store.Get(refreshTokenKey)
	if errors.Is(err, secrets.ErrNotFound) {
		return nil, fmt.Errorf("no Google sign-in yet: %w", calendar.ErrNotSetUp)
	}
	if err != nil {
		return nil, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	creds := credentials{client, refreshToken}
	if s.tokens == nil || s.tokensOf != creds {
		// The token source keeps the access token and refreshes it when it expires.
		s.tokens = oauthConfig(client, "").TokenSource(context.Background(), &oauth2.Token{RefreshToken: refreshToken})
		s.tokensOf = creds
	}
	return s.tokens, nil
}

// googleEvent is the part of a Google Calendar API event the Dashboard reads.
type googleEvent struct {
	ID          string    `json:"id"`
	Status      string    `json:"status"`
	Summary     string    `json:"summary"`
	HTMLLink    string    `json:"htmlLink"`
	HangoutLink string    `json:"hangoutLink"`
	Start       eventTime `json:"start"`
	End         eventTime `json:"end"`
	Attendees   []struct {
		Self           bool   `json:"self"`
		ResponseStatus string `json:"responseStatus"`
	} `json:"attendees"`
	ConferenceData *struct {
		EntryPoints []struct {
			EntryPointType string `json:"entryPointType"`
			URI            string `json:"uri"`
		} `json:"entryPoints"`
	} `json:"conferenceData"`
}

// eventTime is a timed event's dateTime, or an all-day event's date.
type eventTime struct {
	Date     string `json:"date,omitempty"`
	DateTime string `json:"dateTime,omitempty"`
}

func listEvents(ctx context.Context, httpClient *http.Client, calendarID string, from, to time.Time) ([]calendar.Event, error) {
	var events []calendar.Event
	pageToken := ""
	for {
		q := url.Values{
			"timeMin":      {from.Format(time.RFC3339)},
			"timeMax":      {to.Format(time.RFC3339)},
			"singleEvents": {"true"}, // expand recurring events into instances
			"orderBy":      {"startTime"},
			"maxResults":   {"250"},
		}
		if pageToken != "" {
			q.Set("pageToken", pageToken)
		}
		reqURL := fmt.Sprintf(eventsURL, url.PathEscape(calendarID)) + "?" + q.Encode()
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, reqURL, nil)
		if err != nil {
			return nil, err
		}
		res, err := httpClient.Do(req)
		if err != nil {
			return nil, signInError(err)
		}
		var page struct {
			Items         []googleEvent `json:"items"`
			NextPageToken string        `json:"nextPageToken"`
		}
		err = decodeResponse(res, &page)
		if err != nil {
			return nil, fmt.Errorf("calendar %q: %w", calendarID, err)
		}
		for _, item := range page.Items {
			if e, ok := toEvent(item, calendarID, from.Location()); ok {
				events = append(events, e)
			}
		}
		if page.NextPageToken == "" {
			return events, nil
		}
		pageToken = page.NextPageToken
	}
}

func decodeResponse(res *http.Response, v any) error {
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(res.Body, 512))
		return fmt.Errorf("google calendar API answered %s: %s", res.Status, body)
	}
	return json.NewDecoder(res.Body).Decode(v)
}

// signInError turns a revoked or expired sign-in into ErrNotSetUp, so the
// Widget tells the owner to sign in again.
func signInError(err error) error {
	var re *oauth2.RetrieveError
	if errors.As(err, &re) && re.ErrorCode == "invalid_grant" {
		return fmt.Errorf("google sign-in expired or was revoked: %w", calendar.ErrNotSetUp)
	}
	return err
}

func toEvent(g googleEvent, calendarID string, loc *time.Location) (calendar.Event, bool) {
	if g.Status == "cancelled" {
		return calendar.Event{}, false
	}
	e := calendar.Event{
		ID:          g.ID,
		CalendarID:  calendarID,
		Title:       g.Summary,
		Link:        g.HTMLLink,
		MeetingLink: g.HangoutLink,
		Response:    "accepted", // no attendee list: the owner's own event
	}
	if g.ConferenceData != nil {
		for _, ep := range g.ConferenceData.EntryPoints {
			if ep.EntryPointType == "video" && ep.URI != "" {
				e.MeetingLink = ep.URI
				break
			}
		}
	}
	for _, a := range g.Attendees {
		if a.Self && a.ResponseStatus != "" {
			e.Response = a.ResponseStatus
		}
	}

	var err1, err2 error
	if g.Start.Date != "" {
		// All-day: dates are whole days in local time; the end date is exclusive.
		e.AllDay = true
		e.Start, err1 = time.ParseInLocation(time.DateOnly, g.Start.Date, loc)
		e.End, err2 = time.ParseInLocation(time.DateOnly, g.End.Date, loc)
	} else {
		e.Start, err1 = time.Parse(time.RFC3339, g.Start.DateTime)
		e.End, err2 = time.Parse(time.RFC3339, g.End.DateTime)
	}
	if err1 != nil || err2 != nil {
		return calendar.Event{}, false
	}
	return e, true
}
