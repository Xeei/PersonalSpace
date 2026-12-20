import { useId, type ReactNode } from 'react';
import type { CIStatus, GitHubData, GitHubIssue, GitHubItem, GitHubPullRequest, Role } from './api';
import { GitHubIcon, iconProps, RetryIcon } from './icons';
import { formatAge, formatDateTime } from './time';
import { useWidget, type WidgetResult } from './useWidget';
import { retryText, StaleBanner, WidgetHeader } from './WidgetHeader';
import { WidgetMessage } from './WidgetMessage';

/** The GitHub Widget's full form: what needs me across every configured owner. */
export function GitHubWidget() {
  const result = useWidget<GitHubData>('/api/github');

  return (
    <section className="widget" aria-label="GitHub">
      <WidgetHeader icon={<GitHubIcon />} title="GitHub" result={result} />
      <GitHubBody result={result} />
    </section>
  );
}

function GitHubBody({ result }: { result: WidgetResult<GitHubData> }) {
  if (result.status === 'loading') return <LoadingSkeleton />;

  const { envelope } = result;
  if (envelope.problem) {
    return (
      <WidgetMessage icon={<KeyIcon />} title={envelope.problem.message}>
        {envelope.problem.command ? (
          <>
            <p>Store a read-only token from Terminal:</p>
            <code className="widget-command">{envelope.problem.command}</code>
          </>
        ) : (
          <p>
            List your GitHub account and each organization as <code>owners</code> under <code>[github]</code> in
            ~/.config/personalspace/config.toml.
          </p>
        )}
      </WidgetMessage>
    );
  }
  if (envelope.state === 'empty') {
    return (
      <WidgetMessage icon={<CheckIcon size={20} />} accent title="Nothing needs you">
        <p>No review requests, open pull requests or assigned issues.</p>
      </WidgetMessage>
    );
  }
  if (!envelope.data) {
    return (
      <WidgetMessage icon={<RetryIcon />} title="GitHub hasn't answered yet">
        <p>No GitHub information has arrived since the Dashboard started.{retryText(envelope.nextRetryAt)}</p>
      </WidgetMessage>
    );
  }

  const { data } = envelope;
  return (
    <>
      {envelope.state === 'stale' && (
        <StaleBanner source="GitHub" fetchedAt={envelope.fetchedAt} nextRetryAt={envelope.nextRetryAt} />
      )}
      <div className="github-lists">
        <ItemList title="Pull requests" items={data.pullRequests} tags={pullRequestTags} />
        <ItemList title="Issues assigned to me" items={data.assignedIssues} tags={issueTags} />
      </div>
    </>
  );
}

function ItemList<T extends GitHubItem>(props: { title: string; items: T[]; tags: (item: T) => ReactNode }) {
  const headingId = useId();
  return (
    <section className="github-list" aria-labelledby={headingId}>
      <div className="github-list-header">
        <h3 id={headingId} className="widget-section-title">
          {props.title}
        </h3>
        <span className="count-chip">{props.items.length}</span>
      </div>
      <ul className="github-items">
        {props.items.map((item) => (
          <li key={item.link}>
            <a className="github-item" href={item.link}>
              <span className="github-item-text">
                <span className="github-item-where">
                  {item.owner}/{item.repository} · #{item.number}
                </span>
                <span className="github-item-title">{item.title}</span>
              </span>
              <span className="github-item-tags">{props.tags(item)}</span>
              <time className="github-item-age" dateTime={item.updatedAt} title={`Updated ${formatDateTime(item.updatedAt)}`}>
                {formatAge(item.updatedAt)}
              </time>
            </a>
          </li>
        ))}
      </ul>
    </section>
  );
}

const roleLabels: Record<Role, string> = {
  review: 'Review',
  mine: 'Mine',
};

/** Why a pull request is here, and for mine, its CI status. */
function pullRequestTags(pr: GitHubPullRequest) {
  return (
    <>
      <span className="tag">{roleLabels[pr.role]}</span>
      {pr.ciStatus && <CIBadge status={pr.ciStatus} />}
    </>
  );
}

/** An issue's Status in each project, named by project when it's in several. */
function issueTags(issue: GitHubIssue) {
  const several = issue.projectStatuses.length > 1;
  return issue.projectStatuses.map(({ project, status }, i) => (
    // Two projects can share a title, so the position keeps keys apart.
    <span key={`${i}-${project}`} className="tag tag-status">
      {several ? `${project}: ${status}` : status}
    </span>
  ));
}

const ciLabels: Record<CIStatus, string> = {
  passing: 'Passing',
  failing: 'Failing',
  pending: 'Pending',
  none: 'No checks',
};

/** A pull request's CI status: colour, an icon and a word, so colour is never the only cue. */
function CIBadge({ status }: { status: CIStatus }) {
  return (
    <span className={`ci-badge ci-badge-${status}`}>
      <CIIcon status={status} />
      {ciLabels[status]}
    </span>
  );
}

function CIIcon({ status }: { status: CIStatus }) {
  switch (status) {
    case 'passing':
      return <CheckIcon size={12} />;
    case 'failing':
      return (
        <svg width="12" height="12" {...iconProps} strokeWidth={3}>
          <path d="M18 6 6 18M6 6l12 12" />
        </svg>
      );
    case 'pending':
      return (
        <svg width="12" height="12" {...iconProps} strokeWidth={3}>
          <circle cx="12" cy="12" r="8" />
          <path d="M12 8v4l2 2" />
        </svg>
      );
    case 'none':
      return (
        <svg width="12" height="12" {...iconProps} strokeWidth={3}>
          <path d="M6 12h12" />
        </svg>
      );
  }
}

function LoadingSkeleton() {
  const groups = [
    ['72%', '54%'],
    ['64%', '70%'],
    ['58%', '46%'],
  ];
  return (
    <div className="skeleton" role="status" aria-label="Loading GitHub">
      {groups.map(([a, b]) => (
        <div key={a} className="skeleton-group">
          <div className="skeleton-bar" style={{ width: 120, height: 10 }} />
          <div className="skeleton-bar" style={{ width: a }} />
          <div className="skeleton-bar" style={{ width: b }} />
        </div>
      ))}
    </div>
  );
}

function CheckIcon({ size }: { size: number }) {
  return (
    <svg width={size} height={size} {...iconProps} strokeWidth={size < 16 ? 3 : 2.4}>
      <path d="M20 6 9 17l-5-5" />
    </svg>
  );
}

function KeyIcon() {
  return (
    <svg width="20" height="20" {...iconProps}>
      <circle cx="8" cy="15" r="4" />
      <path d="m10.8 12.2 9.2-9.2M17 6l3 3M14 9l2 2" />
    </svg>
  );
}
