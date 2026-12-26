import { act, render, screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { MemoryRouter } from 'react-router';
import { afterEach, beforeEach, describe, expect, test, vi } from 'vitest';
import { Dashboard } from './Dashboard';
import { stubApi } from './test/api';

function renderDashboard(path = '/') {
  render(
    <MemoryRouter initialEntries={[path]}>
      <Dashboard />
    </MemoryRouter>,
  );
}

/** How many times the page asked for one endpoint. */
function callsTo(fetchMock: ReturnType<typeof stubApi>, path: string) {
  return fetchMock.mock.calls.filter(([input]) => input === path).length;
}

function sidebarLink(name: string) {
  const nav = screen.getByRole('navigation', { name: 'Pages' });
  return within(nav).getByRole('link', { name });
}

function expectCurrentPage(name: 'Overview' | 'Calendar' | 'GitHub' | 'Homework') {
  expect(screen.getByRole('main', { name })).toBeInTheDocument();
  for (const page of ['Overview', 'Calendar', 'GitHub', 'Homework']) {
    if (page === name) {
      expect(sidebarLink(page)).toHaveAttribute('aria-current', 'page');
    } else {
      expect(sidebarLink(page)).not.toHaveAttribute('aria-current');
    }
  }
}

describe('Dashboard', () => {
  beforeEach(() => {
    stubApi();
  });

  test('opens on the Overview', () => {
    renderDashboard('/');

    expectCurrentPage('Overview');
  });

  test('the sidebar moves between the pages and marks the current one', async () => {
    const user = userEvent.setup();
    renderDashboard('/');

    await user.click(sidebarLink('Calendar'));
    expectCurrentPage('Calendar');

    await user.click(sidebarLink('GitHub'));
    expectCurrentPage('GitHub');

    await user.click(sidebarLink('Homework'));
    expectCurrentPage('Homework');

    await user.click(sidebarLink('Overview'));
    expectCurrentPage('Overview');
  });

  test('opening a page address directly shows that page', () => {
    renderDashboard('/github');

    expectCurrentPage('GitHub');
  });

  test('an unknown address shows the Overview', () => {
    renderDashboard('/nowhere');

    expectCurrentPage('Overview');
  });

  describe('auto-refresh', () => {
    afterEach(() => {
      vi.useRealTimers();
    });

    test('refetches every 5 minutes and shows the last and next refresh in the sidebar', async () => {
      vi.useFakeTimers();
      vi.setSystemTime(new Date('2026-12-21T14:12:00+07:00'));
      const fetchMock = stubApi({ '/api/calendar': { state: 'unavailable', nextRetryAt: '2026-12-21T14:13:00+07:00' } });
      renderDashboard('/calendar');
      await act(() => vi.advanceTimersByTimeAsync(0));

      const sidebar = screen.getByRole('complementary');
      expect(callsTo(fetchMock, '/api/calendar')).toBe(1);
      expect(sidebar).toHaveTextContent('Refreshed 14:12');
      expect(sidebar).toHaveTextContent('Next refresh 14:17');

      await act(() => vi.advanceTimersByTimeAsync(5 * 60 * 1000));

      expect(callsTo(fetchMock, '/api/calendar')).toBe(2);
      expect(sidebar).toHaveTextContent('Refreshed 14:17');
      expect(sidebar).toHaveTextContent('Next refresh 14:22');
    });

    test('a failed Widget asks again at its retry time, not only at the next refresh', async () => {
      vi.useFakeTimers();
      vi.setSystemTime(new Date('2026-12-21T14:12:00+07:00'));
      const routes: Record<string, unknown> = {
        '/api/calendar': { state: 'unavailable', nextRetryAt: '2026-12-21T14:13:00+07:00' },
      };
      const fetchMock = stubApi(routes);
      renderDashboard('/calendar');
      await act(() => vi.advanceTimersByTimeAsync(0));
      expect(screen.getByText('Retrying at 14:13')).toBeInTheDocument();

      routes['/api/calendar'] = {
        state: 'empty',
        fetchedAt: '2026-12-21T14:13:00+07:00',
        data: Array.from({ length: 8 }, (_, i) => ({ date: `2026-12-${21 + i}`, allDayEvents: [], timedEvents: [] })),
      };
      await act(() => vi.advanceTimersByTimeAsync(60 * 1000));

      expect(callsTo(fetchMock, '/api/calendar')).toBe(2);
      expect(screen.getByText('Updated 14:13')).toBeInTheDocument();
    });
  });
});
