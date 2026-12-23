import { render, screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { MemoryRouter } from 'react-router';
import { afterEach, beforeEach, describe, expect, test, vi } from 'vitest';
import { Dashboard } from './Dashboard';
import { stubApi } from './test/api';

function openOverview() {
  render(
    <MemoryRouter initialEntries={['/']}>
      <Dashboard />
    </MemoryRouter>,
  );
  const overview = screen.getByRole('main', { name: 'Overview' });
  return {
    calendar: within(overview).getByRole('region', { name: 'Calendar' }),
    github: within(overview).getByRole('region', { name: 'GitHub' }),
  };
}

function event(title: string, start: string, end: string, id: string) {
  return { title, start, end, link: `https://calendar.google.com/event?eid=${id}`, isNow: false, hasEnded: false };
}

/** Eight days of Calendar data, today first; days not given are empty. */
function calendarData(days: Record<string, { allDayEvents?: unknown[]; timedEvents?: unknown[] }>) {
  return Array.from({ length: 8 }, (_, i) => {
    const date = `2026-12-${21 + i}`;
    return { date, allDayEvents: [], timedEvents: [], ...days[date] };
  });
}

const offsite = event('Team offsite', '2026-12-23T00:00:00+07:00', '2026-12-25T00:00:00+07:00', 'offsite');

const calendarLoaded = {
  state: 'loaded',
  fetchedAt: '2026-12-21T14:12:00+07:00',
  data: calendarData({
    '2026-12-21': { timedEvents: [event('Daily standup', '2026-12-21T09:30:00+07:00', '2026-12-21T09:45:00+07:00', '1')] },
    '2026-12-22': { timedEvents: [event('Planning', '2026-12-22T10:00:00+07:00', '2026-12-22T11:00:00+07:00', '2')] },
    // One all-day event over two days counts once.
    '2026-12-23': { allDayEvents: [offsite] },
    '2026-12-24': {
      allDayEvents: [offsite],
      timedEvents: [event('Retro', '2026-12-24T15:00:00+07:00', '2026-12-24T16:00:00+07:00', '3')],
    },
  }),
};

function item<Extra extends object>(repository: string, number: number, title: string, updatedAt: string, extra: Extra) {
  return { owner: 'team', repository, number, title, link: `https://github.com/team/${repository}/pull/${number}`, updatedAt, ...extra };
}

const githubLoaded = {
  state: 'loaded',
  fetchedAt: '2026-12-21T14:12:00+07:00',
  data: {
    pullRequests: [
      item('web-app', 10, 'First pull request', '2026-12-21T14:00:00+07:00', { role: 'review' }),
      item('web-app', 11, 'Second pull request', '2026-12-21T13:00:00+07:00', { role: 'mine', ciStatus: 'passing' }),
      item('web-app', 12, 'Third pull request', '2026-12-21T12:00:00+07:00', { role: 'review' }),
      item('web-app', 13, 'Fourth pull request', '2026-12-21T11:00:00+07:00', { role: 'mine', ciStatus: 'failing' }),
    ],
    assignedIssues: [
      item('web-app', 20, 'First issue', '2026-12-20T14:00:00+07:00', { projectStatuses: [{ project: 'Sprint', status: 'Todo' }] }),
      item('web-app', 21, 'Second issue', '2026-12-19T14:00:00+07:00', { projectStatuses: [] }),
      item('web-app', 22, 'Third issue', '2026-12-18T14:00:00+07:00', { projectStatuses: [] }),
    ],
    contributions: [{ date: '2026-12-21', count: 3, level: 4 }],
  },
};

describe('Overview', () => {
  beforeEach(() => {
    vi.useFakeTimers({ toFake: ['Date'] });
    vi.setSystemTime(new Date('2026-12-21T14:12:00+07:00'));
  });
  afterEach(() => {
    vi.useRealTimers();
  });

  test('shows the short Calendar and GitHub Widgets together', () => {
    stubApi({});

    const { calendar, github } = openOverview();

    expect(calendar).toBeInTheDocument();
    expect(github).toBeInTheDocument();
  });

  describe('short Calendar Widget', () => {
    test("shows today's events only, and links to the Calendar page with the week's event count", async () => {
      stubApi({ '/api/calendar': calendarLoaded });

      const { calendar } = openOverview();

      const today = await within(calendar).findByRole('region', { name: 'Today' });
      expect(within(today).getByRole('link', { name: 'Daily standup' })).toBeInTheDocument();
      expect(within(calendar).queryByRole('region', { name: 'Next 7 days' })).not.toBeInTheDocument();
      expect(within(calendar).queryByText('Planning')).not.toBeInTheDocument();
      expect(within(calendar).getByRole('link', { name: 'Next 7 days: 3 events' })).toHaveAttribute('href', '/calendar');
    });

    test('the link opens the Calendar page', async () => {
      stubApi({ '/api/calendar': calendarLoaded });
      const user = userEvent.setup();

      const { calendar } = openOverview();
      await user.click(await within(calendar).findByRole('link', { name: 'Next 7 days: 3 events' }));

      expect(screen.getByRole('main', { name: 'Calendar' })).toBeInTheDocument();
      expect(screen.getByRole('region', { name: 'Next 7 days' })).toBeInTheDocument();
    });

    test('a week with one event says "1 event"', async () => {
      stubApi({
        '/api/calendar': {
          ...calendarLoaded,
          data: calendarData({ '2026-12-22': calendarLoaded.data[1] }),
        },
      });

      const { calendar } = openOverview();

      expect(await within(calendar).findByRole('link', { name: 'Next 7 days: 1 event' })).toBeInTheDocument();
      expect(within(calendar).getByText('Free')).toBeInTheDocument();
    });

    test('shows Loading, with a plain link to the Calendar page', () => {
      stubApi({});

      const { calendar } = openOverview();

      expect(within(calendar).getByRole('status', { name: 'Loading calendar' })).toBeInTheDocument();
      expect(within(calendar).getByRole('link', { name: 'Open Calendar' })).toHaveAttribute('href', '/calendar');
    });

    test('empty says nothing is on, with no events in the week', async () => {
      stubApi({ '/api/calendar': { state: 'empty', fetchedAt: '2026-12-21T14:12:00+07:00', data: calendarData({}) } });

      const { calendar } = openOverview();

      expect(await within(calendar).findByRole('heading', { name: 'Nothing on your calendar' })).toBeInTheDocument();
      expect(within(calendar).getByRole('link', { name: 'Next 7 days: 0 events' })).toBeInTheDocument();
    });

    test('Stale keeps today under the banner', async () => {
      stubApi({
        '/api/calendar': { ...calendarLoaded, state: 'stale', fetchedAt: '2026-12-21T14:02:00+07:00', nextRetryAt: '2026-12-21T14:13:00+07:00' },
      });

      const { calendar } = openOverview();

      expect(await within(calendar).findByText(/Google Calendar couldn't be reached/)).toBeInTheDocument();
      expect(within(calendar).getByText('Stale · from 14:02')).toBeInTheDocument();
      expect(within(calendar).getByRole('link', { name: 'Daily standup' })).toBeInTheDocument();
    });

    test('Unavailable says when it will try again', async () => {
      stubApi({ '/api/calendar': { state: 'unavailable', nextRetryAt: '2026-12-21T14:13:00+07:00' } });

      const { calendar } = openOverview();

      expect(await within(calendar).findByRole('heading', { name: "Google Calendar hasn't answered yet" })).toBeInTheDocument();
      expect(within(calendar).getByRole('link', { name: 'Open Calendar' })).toBeInTheDocument();
    });

    test('not set up shows the command to run', async () => {
      stubApi({
        '/api/calendar': {
          state: 'unavailable',
          problem: { message: 'Google Calendar is not connected', command: 'personalspace auth google' },
        },
      });

      const { calendar } = openOverview();

      expect(await within(calendar).findByRole('heading', { name: 'Google Calendar is not connected' })).toBeInTheDocument();
      expect(within(calendar).getByText('personalspace auth google')).toBeInTheDocument();
      expect(within(calendar).getByText('Not set up')).toBeInTheDocument();
    });
  });

  describe('short GitHub Widget', () => {
    test('shows the first 2 items of each list with the full counts, and links to the GitHub page', async () => {
      stubApi({ '/api/github': githubLoaded });

      const { github } = openOverview();

      const prs = await within(github).findByRole('region', { name: 'Pull requests' });
      expect(within(prs).getByText('4')).toBeInTheDocument();
      const prRows = within(prs).getAllByRole('listitem');
      expect(prRows).toHaveLength(2);
      expect(prRows[0]).toHaveTextContent('First pull request');
      expect(prRows[0]).toHaveTextContent('Review');
      expect(prRows[1]).toHaveTextContent('Second pull request');
      expect(prRows[1]).toHaveTextContent('Passing');

      const issues = within(github).getByRole('region', { name: 'Issues assigned to me' });
      expect(within(issues).getByText('3')).toBeInTheDocument();
      expect(within(issues).getAllByRole('listitem')).toHaveLength(2);

      expect(within(github).getByRole('link', { name: 'Open GitHub' })).toHaveAttribute('href', '/github');
    });

    test('the link opens the GitHub page with every item', async () => {
      stubApi({ '/api/github': githubLoaded });
      const user = userEvent.setup();

      const { github } = openOverview();
      await user.click(within(github).getByRole('link', { name: 'Open GitHub' }));

      expect(screen.getByRole('main', { name: 'GitHub' })).toBeInTheDocument();
      const prs = await screen.findByRole('region', { name: 'Pull requests' });
      expect(within(prs).getAllByRole('listitem')).toHaveLength(4);
    });

    test('shows Loading', () => {
      stubApi({});

      const { github } = openOverview();

      expect(within(github).getByRole('status', { name: 'Loading GitHub' })).toBeInTheDocument();
      expect(within(github).getByRole('link', { name: 'Open GitHub' })).toBeInTheDocument();
    });

    test('empty says nothing needs me', async () => {
      stubApi({
        '/api/github': { state: 'empty', fetchedAt: '2026-12-21T14:12:00+07:00', data: { pullRequests: [], assignedIssues: [], contributions: [] } },
      });

      const { github } = openOverview();

      expect(await within(github).findByRole('heading', { name: 'Nothing needs you' })).toBeInTheDocument();
    });

    test('Stale keeps the short lists under the banner', async () => {
      stubApi({
        '/api/github': { ...githubLoaded, state: 'stale', fetchedAt: '2026-12-21T14:02:00+07:00', nextRetryAt: '2026-12-21T14:13:00+07:00' },
      });

      const { github } = openOverview();

      expect(await within(github).findByText(/GitHub couldn't be reached/)).toBeInTheDocument();
      const prs = within(github).getByRole('region', { name: 'Pull requests' });
      expect(within(prs).getAllByRole('listitem')).toHaveLength(2);
    });

    test('Unavailable says when it will try again', async () => {
      stubApi({ '/api/github': { state: 'unavailable', nextRetryAt: '2026-12-21T14:13:00+07:00' } });

      const { github } = openOverview();

      expect(await within(github).findByRole('heading', { name: "GitHub hasn't answered yet" })).toBeInTheDocument();
      expect(within(github).getByText('Retrying at 14:13')).toBeInTheDocument();
    });

    test('not set up shows the command to run', async () => {
      stubApi({
        '/api/github': {
          state: 'unavailable',
          problem: { message: 'No GitHub token for “team”', command: 'personalspace auth github --owner team' },
        },
      });

      const { github } = openOverview();

      expect(await within(github).findByRole('heading', { name: 'No GitHub token for “team”' })).toBeInTheDocument();
      expect(within(github).getByText('personalspace auth github --owner team')).toBeInTheDocument();
    });
  });
});
