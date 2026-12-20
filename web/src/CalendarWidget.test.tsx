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
    stubApi({ '/api/calendar': { state: 'loaded', fetchedAt: '2026-12-21T14:12:00+07:00', data: [today] } });

    const widget = openCalendarPage();

    const standup = await within(widget).findByRole('link', { name: 'Daily standup' });
    expect(standup).toHaveAttribute('href', 'https://calendar.google.com/event?eid=1');
    const rows = within(widget).getAllByRole('listitem');
    expect(rows.map((row) => row.textContent)).toEqual([
      expect.stringContaining('09:30 – 09:45'),
      expect.stringContaining('14:00 – 14:30'),
    ]);
    expect(rows[0]).toHaveTextContent('Daily standup');
    expect(rows[1]).toHaveTextContent('1:1 with manager');
    expect(within(widget).getByRole('link', { name: 'Sprint 14 ends' })).toHaveAttribute(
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
        data: [{ date: '2026-12-21', allDayEvents: [], timedEvents: [] }],
      },
    });

    const widget = openCalendarPage();

    expect(await within(widget).findByRole('heading', { name: 'Nothing on your calendar' })).toBeInTheDocument();
    expect(within(widget).getByText('No events today.')).toBeInTheDocument();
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
});
