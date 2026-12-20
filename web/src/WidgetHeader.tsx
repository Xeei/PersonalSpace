import type { ReactNode } from 'react';
import { formatTime } from './time';
import type { WidgetResult } from './useWidget';

/** A Widget's header: its icon and name, and how fresh its information is. */
export function WidgetHeader(props: { icon: ReactNode; title: string; result: WidgetResult<unknown> }) {
  const stale = props.result.status === 'done' && props.result.envelope.state === 'stale';
  return (
    <header className="widget-header">
      <div className="widget-header-name">
        <span className="widget-icon">{props.icon}</span>
        <h2 className="widget-title">{props.title}</h2>
      </div>
      <p className={stale ? 'widget-status widget-status-stale' : 'widget-status'}>{widgetStatus(props.result)}</p>
    </header>
  );
}

/** "Updated 14:12", "Stale · from 14:02", "Retrying at 14:13", "Not set up" or "Loading…". */
function widgetStatus(result: WidgetResult<unknown>): string {
  if (result.status === 'loading') return 'Loading…';
  const { envelope } = result;
  if (envelope.problem) return 'Not set up';
  switch (envelope.state) {
    case 'loaded':
    case 'empty':
      return envelope.fetchedAt ? `Updated ${formatTime(envelope.fetchedAt)}` : '';
    case 'stale':
      return envelope.fetchedAt ? `Stale · from ${formatTime(envelope.fetchedAt)}` : 'Stale';
    case 'unavailable':
      return envelope.nextRetryAt ? `Retrying at ${formatTime(envelope.nextRetryAt)}` : 'Unavailable';
  }
}

/** Text saying when a failing Source is asked again, or nothing if unknown. */
export function retryText(nextRetryAt: string | undefined): string {
  return nextRetryAt ? ` Retrying at ${formatTime(nextRetryAt)}.` : '';
}

/** Shown above a Stale Widget's information: where it's from and when it retries. */
export function StaleBanner(props: { source: string; fetchedAt?: string; nextRetryAt?: string }) {
  const from = props.fetchedAt ? `, so this is the information from ${formatTime(props.fetchedAt)}` : '';
  return (
    <div className="stale-banner">
      <svg aria-hidden="true" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round">
        <circle cx="12" cy="12" r="9" />
        <path d="M12 7v5l3 2" />
      </svg>
      <p>
        <strong>Stale.</strong> {props.source} couldn't be reached{from}.{retryText(props.nextRetryAt)}
      </p>
    </div>
  );
}
