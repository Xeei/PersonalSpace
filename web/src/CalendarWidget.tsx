import type { CalendarData, CalendarEvent } from './api';
import { useWidget, type WidgetResult } from './useWidget';
import { WidgetMessage } from './WidgetMessage';

/** The Calendar Widget's full form: today's events from Google Calendar. */
export function CalendarWidget() {
  const result = useWidget<CalendarData>('/api/calendar');

  return (
    <section className="widget" aria-label="Calendar">
      <header className="widget-header">
        <span className="widget-icon">
          <CalendarIcon />
        </span>
        <h2 className="widget-title">Calendar</h2>
      </header>
      <CalendarBody result={result} />
    </section>
  );
}

function CalendarBody({ result }: { result: WidgetResult<CalendarData> }) {
  if (result.status === 'loading') return <LoadingSkeleton />;

  const { envelope } = result;
  if (envelope.problem) {
    return (
      <WidgetMessage icon={<LinkIcon />} title={envelope.problem.message}>
        <p>Sign in once from Terminal:</p>
        <code className="widget-command">{envelope.problem.command}</code>
      </WidgetMessage>
    );
  }
  if (envelope.state === 'empty') {
    return (
      <WidgetMessage icon={<CalendarCheckIcon />} accent title="Nothing on your calendar">
        <p>No events today.</p>
      </WidgetMessage>
    );
  }
  if (!envelope.data) {
    return (
      <WidgetMessage icon={<RetryIcon />} title="Google Calendar hasn't answered yet">
        <p>No calendar information has arrived since the Dashboard started.</p>
      </WidgetMessage>
    );
  }

  const today = envelope.data[0];
  return (
    <div className="calendar-day">
      <h3 className="widget-section-title">Today</h3>
      {today.allDayEvents.length > 0 && (
        <div className="calendar-all-day">
          {today.allDayEvents.map((event) => (
            <a key={event.link} className="calendar-chip" href={event.link} target="_blank" rel="noreferrer">
              {event.title}
            </a>
          ))}
        </div>
      )}
      <ol className="calendar-events">
        {today.timedEvents.map((event) => (
          <TimedEvent key={event.link} event={event} />
        ))}
      </ol>
    </div>
  );
}

function TimedEvent({ event }: { event: CalendarEvent }) {
  return (
    <li className="calendar-event">
      <span className="calendar-event-time">
        {formatTime(event.start)} – {formatTime(event.end)}
      </span>
      <a className="calendar-event-title" href={event.link} target="_blank" rel="noreferrer">
        {event.title}
      </a>
    </li>
  );
}

const timeFormat = new Intl.DateTimeFormat('en-GB', { hour: '2-digit', minute: '2-digit', hourCycle: 'h23' });

/** A time in the Mac's local time zone, as "09:30". */
function formatTime(iso: string): string {
  return timeFormat.format(new Date(iso));
}

function LoadingSkeleton() {
  const widths = ['62%', '48%', '70%', '40%', '55%'];
  return (
    <div className="skeleton" role="status" aria-label="Loading calendar">
      <div className="skeleton-bar" style={{ width: 64, height: 10 }} />
      {widths.map((w) => (
        <div key={w} className="skeleton-row">
          <div className="skeleton-bar" style={{ width: 88 }} />
          <div className="skeleton-bar" style={{ width: w }} />
        </div>
      ))}
    </div>
  );
}

const iconProps = {
  'aria-hidden': true,
  viewBox: '0 0 24 24',
  fill: 'none',
  stroke: 'currentColor',
  strokeWidth: 2,
  strokeLinecap: 'round',
  strokeLinejoin: 'round',
} as const;

function CalendarIcon() {
  return (
    <svg width="18" height="18" {...iconProps}>
      <rect x="3" y="4" width="18" height="17" rx="2" />
      <path d="M16 2v4M8 2v4M3 10h18" />
    </svg>
  );
}

function CalendarCheckIcon() {
  return (
    <svg width="20" height="20" {...iconProps}>
      <rect x="3" y="4" width="18" height="17" rx="2" />
      <path d="M16 2v4M8 2v4M3 10h18M9 15l2 2 4-4" />
    </svg>
  );
}

function LinkIcon() {
  return (
    <svg width="20" height="20" {...iconProps}>
      <path d="M10 13a5 5 0 0 0 7.5.5l3-3a5 5 0 0 0-7-7l-1.7 1.7" />
      <path d="M14 11a5 5 0 0 0-7.5-.5l-3 3a5 5 0 0 0 7 7l1.7-1.7" />
    </svg>
  );
}

function RetryIcon() {
  return (
    <svg width="20" height="20" {...iconProps}>
      <path d="M21 12a9 9 0 1 1-3-6.7L21 8" />
      <path d="M21 3v5h-5" />
    </svg>
  );
}
