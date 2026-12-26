import { Link, NavLink } from 'react-router';
import type { GitHubData } from './api';
import { GitHubIcon, HomeworkIcon } from './icons';
import { REFRESH_INTERVAL_MS, useRefresh } from './refresh';
import { formatTime } from './time';
import { useWidget } from './useWidget';

const pages = [
  { to: '/', label: 'Overview', icon: <OverviewIcon /> },
  { to: '/calendar', label: 'Calendar', icon: <CalendarIcon /> },
  { to: '/github', label: 'GitHub', icon: <GitHubIcon /> },
  { to: '/homework', label: 'Homework', icon: <HomeworkIcon /> },
];

export function Sidebar() {
  const { refreshedAt } = useRefresh();
  const reviews = useReviewCount();
  const nextRefresh = new Date(refreshedAt.getTime() + REFRESH_INTERVAL_MS);
  return (
    <div className="sidebar">
      <Link to="/" className="sidebar-brand">
        <span className="sidebar-brand-mark">
          <svg aria-hidden="true" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2.2" strokeLinecap="round" strokeLinejoin="round">
            <rect x="3" y="3" width="7" height="7" rx="1.5" />
            <rect x="14" y="3" width="7" height="7" rx="1.5" />
            <rect x="3" y="14" width="7" height="7" rx="1.5" />
            <rect x="14" y="14" width="7" height="7" rx="1.5" />
          </svg>
        </span>
        <span className="sidebar-brand-name">PersonalSpace</span>
      </Link>
      <nav aria-label="Pages">
        <ul className="sidebar-pages">
          {pages.map((page) => (
            <li key={page.to}>
              {/* NavLink sets aria-current="page" on the link to the current page. */}
              <NavLink
                to={page.to}
                end
                className="sidebar-link"
                aria-label={page.to === '/github' && reviews > 0 ? `${page.label}, ${reviews} review requests` : undefined}
              >
                {page.icon}
                <span className="sidebar-label">{page.label}</span>
                {page.to === '/github' && reviews > 0 && (
                  <span className="count-chip sidebar-badge" aria-hidden="true">
                    {reviews}
                  </span>
                )}
              </NavLink>
            </li>
          ))}
        </ul>
      </nav>
      <p className="sidebar-refresh">
        <svg aria-hidden="true" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round">
          <path d="M21 12a9 9 0 1 1-3-6.7L21 8" />
          <path d="M21 3v5h-5" />
        </svg>
        <span>
          Refreshed {formatTime(refreshedAt)}
          <br />
          Next refresh {formatTime(nextRefresh)}
        </span>
      </p>
    </div>
  );
}

/** How many pull requests wait for my review, from the GitHub Widget's endpoint. */
function useReviewCount(): number {
  const result = useWidget<GitHubData>('/api/github');
  const prs = result.status === 'done' ? (result.envelope.data?.pullRequests ?? []) : [];
  return prs.filter((pr) => pr.role === 'review').length;
}

function OverviewIcon() {
  return (
    <svg aria-hidden="true" width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round">
      <rect x="3" y="3" width="7" height="9" rx="1.5" />
      <rect x="14" y="3" width="7" height="5" rx="1.5" />
      <rect x="14" y="12" width="7" height="9" rx="1.5" />
      <rect x="3" y="16" width="7" height="5" rx="1.5" />
    </svg>
  );
}

function CalendarIcon() {
  return (
    <svg aria-hidden="true" width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round">
      <rect x="3" y="4" width="18" height="17" rx="2" />
      <path d="M16 2v4M8 2v4M3 10h18" />
    </svg>
  );
}

