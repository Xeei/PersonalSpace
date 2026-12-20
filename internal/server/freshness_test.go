package server_test

import (
	"errors"
	"testing"
	"time"

	"github.com/Xeei/PersonalSpace/internal/calendar"
)

func standup() []calendar.Event {
	return []calendar.Event{{ID: "1", CalendarID: "primary", Title: "Daily standup", Start: at(9, 30), End: at(9, 45)}}
}

func planning() []calendar.Event {
	return []calendar.Event{{ID: "2", CalendarID: "primary", Title: "Sprint planning", Start: at(16, 0), End: at(17, 0)}}
}

func TestWithinAMinuteOfAnAttemptTheWidgetIsServedFromMemory(t *testing.T) {
	cal := &fakeCalendar{events: standup()}
	clock := &fakeClock{now: at(14, 12)}
	srv := startServerWith(t, serverDeps{calendar: cal, clock: clock})

	getCalendar(t, srv.URL)
	cal.set(planning(), nil)
	clock.Advance(59 * time.Second)
	env := getCalendar(t, srv.URL)

	if cal.callCount() != 1 {
		t.Errorf("Source called %d times, want 1: the second request is within a minute", cal.callCount())
	}
	if got := titles(env.Data[0].TimedEvents); len(got) != 1 || got[0] != "Daily standup" {
		t.Errorf("events = %v, want the remembered standup", got)
	}
	if !env.FetchedAt.Equal(at(14, 12)) {
		t.Errorf("fetchedAt = %v, want the first fetch at 14:12", env.FetchedAt)
	}

	clock.Advance(time.Second)
	env = getCalendar(t, srv.URL)

	if cal.callCount() != 2 {
		t.Errorf("Source called %d times, want 2: a minute has passed", cal.callCount())
	}
	if got := titles(env.Data[0].TimedEvents); len(got) != 1 || got[0] != "Sprint planning" {
		t.Errorf("events = %v, want the fresh planning", got)
	}
}

var errGoogleDown = errors.New("google: 503 backend error")

func TestFailureAfterSuccessIsStaleWithTheLastGoodInformation(t *testing.T) {
	cal := &fakeCalendar{events: standup()}
	clock := &fakeClock{now: at(14, 2)}
	srv := startServerWith(t, serverDeps{calendar: cal, clock: clock})

	getCalendar(t, srv.URL)
	cal.set(nil, errGoogleDown)
	clock.Advance(10 * time.Minute) // 14:12
	env := getCalendar(t, srv.URL)

	if env.State != "stale" {
		t.Fatalf("state = %q, want stale", env.State)
	}
	if env.FetchedAt == nil || !env.FetchedAt.Equal(at(14, 2)) {
		t.Errorf("fetchedAt = %v, want 14:02, when the shown information was fetched", env.FetchedAt)
	}
	if env.NextRetryAt == nil || !env.NextRetryAt.Equal(at(14, 13)) {
		t.Errorf("nextRetryAt = %v, want 14:13, a minute after the failed attempt", env.NextRetryAt)
	}
	if got := titles(env.Data[0].TimedEvents); len(got) != 1 || got[0] != "Daily standup" {
		t.Errorf("events = %v, want the last good standup", got)
	}
}

func TestFailureWithNothingSinceStartupIsUnavailableWithRetryTime(t *testing.T) {
	cal := &fakeCalendar{err: errGoogleDown}
	srv := startServerWith(t, serverDeps{calendar: cal, now: at(14, 12)})

	env := getCalendar(t, srv.URL)

	if env.State != "unavailable" {
		t.Fatalf("state = %q, want unavailable", env.State)
	}
	if env.NextRetryAt == nil || !env.NextRetryAt.Equal(at(14, 13)) {
		t.Errorf("nextRetryAt = %v, want 14:13", env.NextRetryAt)
	}
	if env.Data != nil || env.FetchedAt != nil {
		t.Errorf("data = %v, fetchedAt = %v, want neither", env.Data, env.FetchedAt)
	}
}

func TestAFailingSourceIsAskedAtMostOnceAMinute(t *testing.T) {
	cal := &fakeCalendar{err: errGoogleDown}
	clock := &fakeClock{now: at(14, 12)}
	srv := startServerWith(t, serverDeps{calendar: cal, clock: clock})

	for _, wait := range []time.Duration{0, 10 * time.Second, 30 * time.Second, 19 * time.Second} {
		clock.Advance(wait)
		getCalendar(t, srv.URL)
	}
	if cal.callCount() != 1 {
		t.Errorf("Source called %d times in 59 s, want 1", cal.callCount())
	}

	clock.Advance(time.Second)
	env := getCalendar(t, srv.URL)

	if cal.callCount() != 2 {
		t.Errorf("Source called %d times after a minute, want 2", cal.callCount())
	}
	if env.NextRetryAt == nil || !env.NextRetryAt.Equal(at(14, 14)) {
		t.Errorf("nextRetryAt = %v, want 14:14, a minute after the second attempt", env.NextRetryAt)
	}
}

func TestTheWidgetRecoversOnItsOwnOnceTheSourceAnswers(t *testing.T) {
	cal := &fakeCalendar{events: standup()}
	clock := &fakeClock{now: at(14, 12)}
	srv := startServerWith(t, serverDeps{calendar: cal, clock: clock})

	getCalendar(t, srv.URL)
	cal.set(nil, errGoogleDown)
	clock.Advance(time.Minute)
	if env := getCalendar(t, srv.URL); env.State != "stale" {
		t.Fatalf("state = %q, want stale while the Source fails", env.State)
	}

	cal.set(planning(), nil)
	clock.Advance(time.Minute)
	env := getCalendar(t, srv.URL)

	if env.State != "loaded" {
		t.Fatalf("state = %q, want loaded once the Source answers", env.State)
	}
	if env.NextRetryAt != nil {
		t.Errorf("nextRetryAt = %v, want none when loaded", env.NextRetryAt)
	}
	if got := titles(env.Data[0].TimedEvents); len(got) != 1 || got[0] != "Sprint planning" {
		t.Errorf("events = %v, want the fresh planning", got)
	}
	if !env.FetchedAt.Equal(at(14, 14)) {
		t.Errorf("fetchedAt = %v, want 14:14", env.FetchedAt)
	}
}
