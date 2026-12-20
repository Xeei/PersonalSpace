import { render, screen, within } from '@testing-library/react';
import { MemoryRouter } from 'react-router';
import { describe, expect, test } from 'vitest';
import { Dashboard } from './Dashboard';
import { stubApi } from './test/api';

function openCalendarPage() {
  render(
    <MemoryRouter initialEntries={['/calendar']}>
      <Dashboard />
    </MemoryRouter>,
  );
  return screen.getByRole('region', { name: 'Calendar' });
}

/** Eight days of Calendar data, today first; days not given are empty. */
function calendarData(days: Record<string, { allDayEvents?: unknown[]; timedEvents?: unknown[] }>) {
  return Array.from({ length: 8 }, (_, i) => {
    const date = `2026-12-${21 + i}`;
    return { date, allDayEvents: [], timedEvents: [], ...days[date] };
  });
}

const today = {
  date: '2026-12-21',
  allDayEvents: [
    {
      title: 'Sprint 14 ends',
      start: '2026-12-21T00:00:00+07:00',
      end: '2026-12-22T00:00:00+07:00',
      link: 'https://calendar.google.com/event?eid=3',
    },
  ],
  timedEvents: [
    {
      title: 'Daily standup',
      start: '2026-12-21T09:30:00+07:00',
      end: '2026-12-21T09:45:00+07:00',
      link: 'https://calendar.google.com/event?eid=1',
      meetingLink: 'https://meet.google.com/abc',
    },
    {
      title: '1:1 with manager',
      start: '2026-12-21T14:00:00+07:00',
      end: '2026-12-21T14:30:00+07:00',
      link: 'https://calendar.google.com/event?eid=2',
    },
  ],
};

describe('Calendar Widget', () => {
  test('shows Loading until the first response arrives', () => {
    stubApi({});

    const widget = openCalendarPage();

    expect(within(widget).getByRole('status', { name: 'Loading calendar' })).toBeInTheDocument();
  });

  test("shows today's events with their times, linked to Google Calendar", async () => {
    stubApi({
      '/api/calendar': {
        state: 'loaded',
        fetchedAt: '2026-12-21T14:12:00+07:00',
        data: calendarData({ '2026-12-21': today }),
      },
    });

    const widget = openCalendarPage();

    const todayRegion = await within(widget).findByRole('region', { name: 'Today' });
    const standup = within(todayRegion).getByRole('link', { name: 'Daily standup' });
    expect(standup).toHaveAttribute('href', 'https://calendar.google.com/event?eid=1');
    const rows = within(todayRegion).getAllByRole('listitem');
    expect(rows.map((row) => row.textContent)).toEqual([
      expect.stringContaining('09:30 – 09:45'),
      expect.stringContaining('14:00 – 14:30'),
    ]);
    expect(rows[0]).toHaveTextContent('Daily standup');
    expect(rows[1]).toHaveTextContent('1:1 with manager');
    expect(within(todayRegion).getByRole('link', { name: 'Sprint 14 ends' })).toHaveAttribute(
      'href',
      'https://calendar.google.com/event?eid=3',
    );
    expect(within(widget).queryByRole('status', { name: 'Loading calendar' })).not.toBeInTheDocument();
  });

  test('a day with no events shows the empty message', async () => {
    stubApi({
      '/api/calendar': {
        state: 'empty',
        fetchedAt: '2026-12-21T14:12:00+07:00',
        data: calendarData({}),
      },
    });

    const widget = openCalendarPage();

    expect(await within(widget).findByRole('heading', { name: 'Nothing on your calendar' })).toBeInTheDocument();
    expect(within(widget).getByText('No events today or in the next 7 days.')).toBeInTheDocument();
  });

  test('without a Google sign-in, shows Not set up with the command to run', async () => {
    stubApi({
      '/api/calendar': {
        state: 'unavailable',
        problem: { message: "Google Calendar isn't connected", command: 'personalspace auth google' },
      },
    });

    const widget = openCalendarPage();

    expect(await within(widget).findByRole('heading', { name: "Google Calendar isn't connected" })).toBeInTheDocument();
    expect(within(widget).getByText('personalspace auth google')).toBeInTheDocument();
  });

  test("when Google Calendar hasn't answered, says so", async () => {
    stubApi({ '/api/calendar': { state: 'unavailable' } });

    const widget = openCalendarPage();

    expect(
      await within(widget).findByRole('heading', { name: "Google Calendar hasn't answered yet" }),
    ).toBeInTheDocument();
  });

  test('marks the event in progress as Now and offers Join only for current and upcoming meetings', async () => {
    const event = (title: string, from: string, to: string, extra: object = {}) => ({
      title,
      start: `2026-12-21T${from}:00+07:00`,
      end: `2026-12-21T${to}:00+07:00`,
      link: `https://calendar.google.com/event?eid=${encodeURIComponent(title)}`,
      isNow: false,
      hasEnded: false,
      ...extra,
    });
    stubApi({
      '/api/calendar': {
        state: 'loaded',
        fetchedAt: '2026-12-21T14:12:00+07:00',
        data: calendarData({
          '2026-12-21': {
            timedEvents: [
              event('Daily standup', '09:30', '09:45', { meetingLink: 'https://meet.google.com/standup', hasEnded: true }),
              event('1:1 with manager', '14:00', '14:30', { meetingLink: 'https://meet.google.com/one', isNow: true }),
              event('Sprint planning', '16:00', '17:00', { meetingLink: 'https://meet.google.com/plan' }),
              event('Gym', '19:00', '20:00'),
            ],
          },
        }),
      },
    });

    const widget = openCalendarPage();
    const todayRegion = await within(widget).findByRole('region', { name: 'Today' });

    const rows = within(todayRegion).getAllByRole('listitem');
    expect(rows.map((row) => within(row).queryByText('Now') !== null)).toEqual([false, true, false, false]);
    expect(within(todayRegion).getByRole('link', { name: 'Join 1:1 with manager' })).toHaveAttribute(
      'href',
      'https://meet.google.com/one',
    );
    expect(within(todayRegion).getByRole('link', { name: 'Join Sprint planning' })).toHaveAttribute(
      'href',
      'https://meet.google.com/plan',
    );
    expect(within(todayRegion).queryByRole('link', { name: 'Join Daily standup' })).not.toBeInTheDocument();
    expect(within(todayRegion).queryByRole('link', { name: 'Join Gym' })).not.toBeInTheDocument();
  });

  test('shows the next 7 days, with Free on days with nothing on', async () => {
    const trip = {
      title: 'Trip: Chiang Mai',
      start: '2026-12-22T00:00:00+07:00',
      end: '2026-12-25T00:00:00+07:00',
      link: 'https://calendar.google.com/event?eid=trip',
      isNow: false,
    };
    stubApi({
      '/api/calendar': {
        state: 'loaded',
        fetchedAt: '2026-12-21T14:12:00+07:00',
        data: calendarData({
          '2026-12-22': {
            allDayEvents: [trip],
            timedEvents: [
              {
                title: 'Flight to Chiang Mai',
                start: '2026-12-22T08:15:00+07:00',
                end: '2026-12-22T09:30:00+07:00',
                link: 'https://calendar.google.com/event?eid=flight',
                isNow: false,
              },
            ],
          },
          '2026-12-23': { allDayEvents: [trip] },
          '2026-12-24': { allDayEvents: [trip] },
          '2026-12-28': {
            timedEvents: [
              {
                title: 'Daily standup',
                start: '2026-12-28T09:30:00+07:00',
                end: '2026-12-28T09:45:00+07:00',
                link: 'https://calendar.google.com/event?eid=standup28',
                meetingLink: 'https://meet.google.com/standup',
                isNow: false,
              },
            ],
          },
        }),
      },
    });

    const widget = openCalendarPage();
    const week = await within(widget).findByRole('region', { name: 'Next 7 days' });

    const days = within(week).getAllByRole('listitem');
    expect(days).toHaveLength(7);
    expect(days[0]).toHaveTextContent('Tue');
    expect(days[0]).toHaveTextContent('22 Dec');
    expect(days[0]).toHaveTextContent('Trip: Chiang Mai');
    expect(days[0]).toHaveTextContent('Tue – Thu');
    expect(days[0]).toHaveTextContent('08:15');
    expect(within(days[0]).getByRole('link', { name: 'Flight to Chiang Mai' })).toHaveAttribute(
      'href',
      'https://calendar.google.com/event?eid=flight',
    );
    expect(days[2]).toHaveTextContent('Trip: Chiang Mai');
    expect(days.map((d) => within(d).queryByText('Free') !== null)).toEqual([
      false,
      false,
      false,
      true,
      true,
      true,
      false,
    ]);
    expect(within(days[6]).getByRole('link', { name: 'Join Daily standup' })).toHaveAttribute(
      'href',
      'https://meet.google.com/standup',
    );
  });

  test('a day with nothing on shows Free, today included', async () => {
    stubApi({
      '/api/calendar': {
        state: 'loaded',
        fetchedAt: '2026-12-21T14:12:00+07:00',
        data: calendarData({ '2026-12-23': { allDayEvents: [{ title: 'Holiday', start: '2026-12-23T00:00:00+07:00', end: '2026-12-24T00:00:00+07:00', link: 'https://calendar.google.com/event?eid=h', isNow: false, hasEnded: false }] } }),
      },
    });

    const widget = openCalendarPage();
    const todayRegion = await within(widget).findByRole('region', { name: 'Today' });

    expect(within(todayRegion).getByText('Free')).toBeInTheDocument();
    expect(within(todayRegion).queryByRole('list')).not.toBeInTheDocument();
  });

  test('a timed event running through a whole later day shows as all day there', async () => {
    const conference = {
      title: 'Offsite',
      start: '2026-12-22T09:00:00+07:00',
      end: '2026-12-24T12:00:00+07:00',
      link: 'https://calendar.google.com/event?eid=offsite',
      isNow: false,
      hasEnded: false,
    };
    stubApi({
      '/api/calendar': {
        state: 'loaded',
        fetchedAt: '2026-12-21T14:12:00+07:00',
        data: calendarData({
          '2026-12-22': { timedEvents: [conference] },
          '2026-12-23': { timedEvents: [conference] },
          '2026-12-24': { timedEvents: [conference] },
        }),
      },
    });

    const widget = openCalendarPage();
    const week = await within(widget).findByRole('region', { name: 'Next 7 days' });
    const days = within(week).getAllByRole('listitem');

    expect(days[0]).toHaveTextContent('09:00Offsite');
    expect(days[1]).toHaveTextContent('all dayOffsite');
    expect(days[2]).toHaveTextContent('until 12:00Offsite');
  });

  test.each([
    ['loaded', { state: 'loaded', fetchedAt: '2026-12-21T14:12:00+07:00', data: calendarData({ '2026-12-21': today }) }, 'Updated 14:12'],
    ['empty', { state: 'empty', fetchedAt: '2026-12-21T14:12:00+07:00', data: calendarData({}) }, 'Updated 14:12'],
    ['stale', { state: 'stale', fetchedAt: '2026-12-21T14:02:00+07:00', nextRetryAt: '2026-12-21T14:13:00+07:00', data: calendarData({ '2026-12-21': today }) }, 'Stale · from 14:02'],
    ['unavailable', { state: 'unavailable', nextRetryAt: '2026-12-21T14:13:00+07:00' }, 'Retrying at 14:13'],
    ['not set up', { state: 'unavailable', nextRetryAt: '2026-12-21T14:13:00+07:00', problem: { message: "Google Calendar isn't connected", command: 'personalspace auth google' } }, 'Not set up'],
  ])('the header shows the %s status', async (_state, envelope, status) => {
    stubApi({ '/api/calendar': envelope });

    const widget = openCalendarPage();

    expect(await within(widget).findByText(status)).toBeInTheDocument();
  });

  test('the header shows Loading until the first response', () => {
    stubApi({});

    const widget = openCalendarPage();

    expect(within(widget).getByText('Loading…')).toBeInTheDocument();
  });

  test('when Stale, keeps showing the last good information under a banner saying when it is from', async () => {
    stubApi({
      '/api/calendar': {
        state: 'stale',
        fetchedAt: '2026-12-21T14:02:00+07:00',
        nextRetryAt: '2026-12-21T14:13:00+07:00',
        data: calendarData({ '2026-12-21': today }),
      },
    });

    const widget = openCalendarPage();

    expect(
      await within(widget).findByText(
        "Google Calendar couldn't be reached, so this is the information from 14:02. Retrying at 14:13.",
        { exact: false },
      ),
    ).toBeInTheDocument();
    expect(within(widget).getByRole('link', { name: 'Daily standup' })).toBeInTheDocument();
  });

  test('when Unavailable, says when it will try again', async () => {
    stubApi({ '/api/calendar': { state: 'unavailable', nextRetryAt: '2026-12-21T14:13:00+07:00' } });

    const widget = openCalendarPage();

    expect(
      await within(widget).findByText('No calendar information has arrived since the Dashboard started. Retrying at 14:13.'),
    ).toBeInTheDocument();
  });
});
