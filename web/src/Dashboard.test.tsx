import { render, screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { MemoryRouter } from 'react-router';
import { beforeEach, describe, expect, test } from 'vitest';
import { Dashboard } from './Dashboard';
import { stubApi } from './test/api';

function renderDashboard(path = '/') {
  render(
    <MemoryRouter initialEntries={[path]}>
      <Dashboard />
    </MemoryRouter>,
  );
}

function sidebarLink(name: string) {
  const nav = screen.getByRole('navigation', { name: 'Pages' });
  return within(nav).getByRole('link', { name });
}

function expectCurrentPage(name: 'Overview' | 'Calendar' | 'GitHub') {
  expect(screen.getByRole('main', { name })).toBeInTheDocument();
  for (const page of ['Overview', 'Calendar', 'GitHub']) {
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

  test('the sidebar moves between the three pages and marks the current one', async () => {
    const user = userEvent.setup();
    renderDashboard('/');

    await user.click(sidebarLink('Calendar'));
    expectCurrentPage('Calendar');

    await user.click(sidebarLink('GitHub'));
    expectCurrentPage('GitHub');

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
});
