import { render, screen, within } from '@testing-library/react';
import { MemoryRouter } from 'react-router';
import { afterEach, beforeEach, describe, expect, test, vi } from 'vitest';
import { Dashboard } from './Dashboard';
import { stubApi } from './test/api';

function openGitHubPage() {
  render(
    <MemoryRouter initialEntries={['/github']}>
      <Dashboard />
    </MemoryRouter>,
  );
  return screen.getByRole('region', { name: 'GitHub' });
}

function item<Extra extends object>(
  owner: string,
  repository: string,
  number: number,
  title: string,
  updatedAt: string,
  extra: Extra = {} as Extra,
) {
  return {
    owner,
    repository,
    number,
    title,
    link: `https://github.com/${owner}/${repository}/pull/${number}`,
    updatedAt,
    ...extra,
  };
}

const loaded = {
  state: 'loaded',
  fetchedAt: '2026-12-21T14:12:00+07:00',
  data: {
    pullRequests: [
      item('xeei', 'personalspace', 3, 'Server skeleton with Freshness cache', '2026-12-21T13:52:00+07:00', { role: 'mine', ciStatus: 'passing' }),
      item('team', 'billing-service', 482, 'Add idempotency keys to the refund endpoint', '2026-12-21T12:12:00+07:00', { role: 'review' }),
      item('team', 'billing-service', 479, 'Retry webhook delivery with backoff', '2026-12-21T11:12:00+07:00', { role: 'mine', ciStatus: 'failing' }),
      item('xeei', 'spotify-gadget-api', 17, 'Cache now-playing responses for 30 seconds', '2026-12-21T09:12:00+07:00', { role: 'review' }),
      item('team', 'web-app', 1284, 'Fix time zone offset in invoice export', '2026-12-21T08:12:00+07:00', { role: 'mine', ciStatus: 'pending' }),
      item('xeei', 'notes', 9, 'Draft README', '2026-12-17T14:12:00+07:00', { role: 'mine', ciStatus: 'none' }),
    ],
    assignedIssues: [
      item('team', 'web-app', 1201, 'CSV export ignores the date filter', '2026-12-20T14:12:00+07:00', {
        projectStatuses: [{ project: 'Sprint board', status: 'In Progress' }],
      }),
      item('team', 'billing-service', 455, 'Refund emails sent twice on retry', '2026-12-19T14:12:00+07:00', {
        projectStatuses: [
          { project: 'Sprint board', status: 'Todo' },
          { project: 'Roadmap', status: 'Q1' },
        ],
      }),
      item('xeei', 'personalspace', 2, 'Design the Dashboard', '2026-12-17T14:12:00+07:00', { projectStatuses: [] }),
    ],
  },
};

describe('GitHub Widget', () => {
  beforeEach(() => {
    // Relative update times are counted from now.
    vi.useFakeTimers({ toFake: ['Date'] });
    vi.setSystemTime(new Date('2026-12-21T14:12:00+07:00'));
  });
  afterEach(() => {
    vi.useRealTimers();
  });

  test('shows pull requests and assigned issues with counts, each linked to GitHub with its repository and age', async () => {
    stubApi({ '/api/github': loaded });

    const widget = openGitHubPage();

    const prs = await within(widget).findByRole('region', { name: 'Pull requests' });
    expect(within(prs).getByText('6')).toBeInTheDocument();
    const rows = within(prs).getAllByRole('listitem');
    expect(rows).toHaveLength(6);
    expect(rows[1]).toHaveTextContent('team/billing-service · #482');
    expect(rows[1]).toHaveTextContent('2h');
    expect(within(prs).getByRole('link', { name: /Add idempotency keys to the refund endpoint/ })).toHaveAttribute(
      'href',
      'https://github.com/team/billing-service/pull/482',
    );

    const issues = within(widget).getByRole('region', { name: 'Issues assigned to me' });
    expect(within(issues).getByText('3')).toBeInTheDocument();
    const issueRows = within(issues).getAllByRole('listitem');
    expect(issueRows[0]).toHaveTextContent('team/web-app · #1201');
    expect(issueRows[0]).toHaveTextContent('1d');
  });

  test('each pull request is tagged Review or Mine, and mine show their CI status as a word', async () => {
    stubApi({ '/api/github': loaded });

    const widget = openGitHubPage();

    const prs = await within(widget).findByRole('region', { name: 'Pull requests' });
    const rows = within(prs).getAllByRole('listitem');
    expect(rows[0]).toHaveTextContent('Mine');
    expect(rows[0]).toHaveTextContent('Passing');
    expect(rows[0]).toHaveTextContent('20m');
    expect(rows[1]).toHaveTextContent('Review');
    expect(rows[1]).not.toHaveTextContent(/Passing|Failing|Pending|No checks/);
    expect(rows[2]).toHaveTextContent('Failing');
    expect(rows[4]).toHaveTextContent('Pending');
    expect(rows[5]).toHaveTextContent('No checks');
  });

  test('each assigned issue shows its project status, named by project when in several', async () => {
    stubApi({ '/api/github': loaded });

    const widget = openGitHubPage();

    const issues = await within(widget).findByRole('region', { name: 'Issues assigned to me' });
    const rows = within(issues).getAllByRole('listitem');
    expect(within(rows[0]).getByText('In Progress')).toBeInTheDocument();
    expect(within(rows[1]).getByText('Sprint board: Todo')).toBeInTheDocument();
    expect(within(rows[1]).getByText('Roadmap: Q1')).toBeInTheDocument();
    expect(rows[2]).toHaveTextContent('xeei/personalspace · #2Design the Dashboard4d');
  });

  test('with both lists empty, says nothing needs me', async () => {
    stubApi({
      '/api/github': {
        state: 'empty',
        fetchedAt: '2026-12-21T14:12:00+07:00',
        data: { pullRequests: [], assignedIssues: [] },
      },
    });

    const widget = openGitHubPage();

    expect(await within(widget).findByRole('heading', { name: 'Nothing needs you' })).toBeInTheDocument();
    expect(within(widget).getByText('No review requests, open pull requests or assigned issues.')).toBeInTheDocument();
  });

  test('an owner without a token shows Not set up with the command for that owner', async () => {
    stubApi({
      '/api/github': {
        state: 'unavailable',
        nextRetryAt: '2026-12-21T14:13:00+07:00',
        problem: { message: 'No GitHub token for “team”', command: 'personalspace auth github --owner team' },
      },
    });

    const widget = openGitHubPage();

    expect(await within(widget).findByRole('heading', { name: 'No GitHub token for “team”' })).toBeInTheDocument();
    expect(within(widget).getByText('Store a read-only token from Terminal:')).toBeInTheDocument();
    expect(within(widget).getByText('personalspace auth github --owner team')).toBeInTheDocument();
    expect(within(widget).getByText('Not set up')).toBeInTheDocument();
  });

  test('with no owners in the config file, says where to list them', async () => {
    stubApi({ '/api/github': { state: 'unavailable', problem: { message: 'No GitHub owners in the config file' } } });

    const widget = openGitHubPage();

    expect(await within(widget).findByRole('heading', { name: 'No GitHub owners in the config file' })).toBeInTheDocument();
    expect(within(widget).getByText(/~\/\.config\/personalspace\/config\.toml/)).toBeInTheDocument();
  });

  test('Stale keeps the lists and says where the information is from', async () => {
    stubApi({ '/api/github': { ...loaded, state: 'stale', fetchedAt: '2026-12-21T14:02:00+07:00', nextRetryAt: '2026-12-21T14:13:00+07:00' } });

    const widget = openGitHubPage();

    expect(
      await within(widget).findByText(/GitHub couldn't be reached, so this is the information from 14:02\. Retrying at 14:13\./),
    ).toBeInTheDocument();
    expect(within(widget).getByRole('region', { name: 'Pull requests' })).toBeInTheDocument();
  });

  test("when GitHub hasn't answered since startup, says so with the retry time", async () => {
    stubApi({ '/api/github': { state: 'unavailable', nextRetryAt: '2026-12-21T14:13:00+07:00' } });

    const widget = openGitHubPage();

    expect(await within(widget).findByRole('heading', { name: "GitHub hasn't answered yet" })).toBeInTheDocument();
    expect(
      within(widget).getByText('No GitHub information has arrived since the Dashboard started. Retrying at 14:13.'),
    ).toBeInTheDocument();
  });
});

describe('sidebar review badge', () => {
  test('the GitHub item shows how many reviews wait for me, from any page', async () => {
    stubApi({ '/api/github': loaded });
    render(
      <MemoryRouter initialEntries={['/calendar']}>
        <Dashboard />
      </MemoryRouter>,
    );

    const nav = screen.getByRole('navigation', { name: 'Pages' });
    const github = await within(nav).findByRole('link', { name: 'GitHub, 2 review requests' });
    expect(github).toHaveTextContent('2');
  });

  test('shows no badge when no reviews wait', async () => {
    stubApi({
      '/api/github': { ...loaded, data: { ...loaded.data, pullRequests: loaded.data.pullRequests.filter((pr) => pr.role !== 'review') } },
    });
    render(
      <MemoryRouter initialEntries={['/']}>
        <Dashboard />
      </MemoryRouter>,
    );

    const nav = screen.getByRole('navigation', { name: 'Pages' });
    await vi.waitFor(() => expect(fetch).toHaveBeenCalledWith('/api/github'));
    expect(within(nav).getByRole('link', { name: 'GitHub' })).toBeInTheDocument();
  });
});
