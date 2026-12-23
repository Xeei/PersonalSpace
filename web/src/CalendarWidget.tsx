import { useId } from 'react';
import { Link } from 'react-router';
import type { CalendarData, CalendarDay, CalendarEvent } from './api';
import { ArrowIcon, iconProps, RetryIcon } from './icons';
import { formatTime } from './time';
import { useWidget, type WidgetResult } from './useWidget';
import { retryText, StaleBanner, WidgetHeader } from './WidgetHeader';
import { WidgetMessage } from './WidgetMessage';

/**
 * The Calendar Widget, from Google Calendar. The full form shows today, then
 * the next 7 days; the short form, on the Overview, shows today only and
 * links to the Calendar page with the week's event count.
 */
export function CalendarWidget({ short = false }: { short?: boolean }) {
  const result = useWidget<CalendarData>('/api/calendar');
  const data = result.status === 'done' ? result.envelope.data : undefined;

  return (
    <section className="widget" aria-label="Calendar">
      <WidgetHeader icon={<CalendarIcon />} title="Calendar" result={result} />
      <CalendarBody result={result} short={short} />
      {short && (
        <Link to="/calendar" className="widget-page-link">
          {data ? `Next 7 days: ${eventCount(data.slice(1))}` : 'Open Calendar'}
          <ArrowIcon />
        </Link>
      )}
    </section>
  );
}

/** "3 events": the events in some days, counting one that covers several days once. */
function eventCount(days: CalendarDay[]): string {
  const links = new Set(days.flatMap((day) => [...day.allDayEvents, ...day.timedEvents].map((event) => event.link)));
  return links.size === 1 ? '1 event' : `${links.size} events`;
}

function CalendarBody({ result, short }: { result: WidgetResult<CalendarData>; short: boolean }) {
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
        <p>No events today or in the next 7 days.</p>
      </WidgetMessage>
    );
  }
  if (!envelope.data) {
    return (
      <WidgetMessage icon={<RetryIcon />} title="Google Calendar hasn't answered yet">
        <p>No calendar information has arrived since the Dashboard started.{retryText(envelope.nextRetryAt)}</p>
      </WidgetMessage>
    );
  }

  const [today, ...week] = envelope.data;
  return (
    <>
      {envelope.state === 'stale' && (
        <StaleBanner source="Google Calendar" fetchedAt={envelope.fetchedAt} nextRetryAt={envelope.nextRetryAt} />
      )}
      <TodaySection day={today} />
      {!short && <WeekSection days={week} />}
    </>
  );
}

function TodaySection({ day }: { day: CalendarDay }) {
  const headingId = useId();
  const isFree = day.allDayEvents.length === 0 && day.timedEvents.length === 0;
  return (
    <section className="calendar-day" aria-labelledby={headingId}>
      <h3 id={headingId} className="widget-section-title">
        Today
      </h3>
      {day.allDayEvents.length > 0 && (
        <div className="calendar-all-day">
          {day.allDayEvents.map((event) => (
            <AllDayChip key={event.link} event={event} />
          ))}
        </div>
      )}
      {day.timedEvents.length > 0 && (
        <ol className="calendar-events">
          {day.timedEvents.map((event) => (
            <TodayEvent key={event.link} event={event} />
          ))}
        </ol>
      )}
      {isFree && <span className="calendar-free">Free</span>}
    </section>
  );
}

/** One of today's events: earlier ones are muted, the current one highlighted. */
function TodayEvent({ event }: { event: CalendarEvent }) {
  const className = ['calendar-event', event.isNow && 'calendar-event-now', event.hasEnded && 'calendar-event-past']
    .filter(Boolean)
    .join(' ');
  return (
    <li className={className}>
      <span className="calendar-event-time">
        {formatTime(event.start)} – {formatTime(event.end)}
      </span>
      <div className="calendar-event-main">
        {event.isNow && <span className="calendar-event-now-label">Now</span>}
        <a className="calendar-event-title" href={event.link} target="_blank" rel="noreferrer">
          {event.title}
        </a>
      </div>
      {event.meetingLink && !event.hasEnded && (
        <a
          className={event.isNow ? 'calendar-join calendar-join-now' : 'calendar-join'}
          href={event.meetingLink}
          target="_blank"
          rel="noreferrer"
          aria-label={`Join ${event.title}`}
        >
          <VideoIcon size={14} />
          Join
        </a>
      )}
    </li>
  );
}

function WeekSection({ days }: { days: CalendarDay[] }) {
  const headingId = useId();
  return (
    <section className="calendar-week" aria-labelledby={headingId}>
      <h3 id={headingId} className="widget-section-title">
        Next 7 days
      </h3>
      <ol className="calendar-week-days">
        {days.map((day) => (
          <WeekDay key={day.date} day={day} />
        ))}
      </ol>
    </section>
  );
}

function WeekDay({ day }: { day: CalendarDay }) {
  const date = localDate(day.date);
  const isFree = day.allDayEvents.length === 0 && day.timedEvents.length === 0;
  return (
    <li className="calendar-week-day">
      <div className="calendar-week-date">
        <span className="calendar-week-dow">{weekdayFormat.format(date)}</span>
        <span className="calendar-week-daymonth">{dayMonthFormat.format(date)}</span>
      </div>
      <div className="calendar-week-events">
        {day.allDayEvents.length > 0 && (
          <div className="calendar-all-day">
            {day.allDayEvents.map((event) => (
              <AllDayChip key={event.link} event={event} showRange />
            ))}
          </div>
        )}
        {day.timedEvents.map((event) => (
          <div key={event.link} className="calendar-week-event">
            <span className="calendar-week-time">{weekTime(event, date)}</span>
            <a className="calendar-week-title" href={event.link} target="_blank" rel="noreferrer">
              {event.title}
            </a>
            {event.meetingLink && (
              <a
                className="calendar-week-join"
                href={event.meetingLink}
                target="_blank"
                rel="noreferrer"
                aria-label={`Join ${event.title}`}
              >
                <VideoIcon size={15} />
              </a>
            )}
          </div>
        ))}
        {isFree && <span className="calendar-free">Free</span>}
      </div>
    </li>
  );
}

/** An all-day event's chip; in the week, one covering several days shows its range. */
function AllDayChip({ event, showRange = false }: { event: CalendarEvent; showRange?: boolean }) {
  return (
    <a className="calendar-chip" href={event.link} target="_blank" rel="noreferrer">
      {event.title}
      {showRange && spansDays(event) && <span className="calendar-chip-sub">{dayRange(event)}</span>}
    </a>
  );
}

/**
 * A timed event's time on one day of the week: its start, or for an event
 * carried over from an earlier day, "until 12:00", or "all day" when it runs
 * through the whole day.
 */
function weekTime(event: CalendarEvent, day: Date): string {
  const dayStart = day.getTime();
  const dayEnd = new Date(day.getFullYear(), day.getMonth(), day.getDate() + 1).getTime();
  if (Date.parse(event.start) >= dayStart) return formatTime(event.start);
  if (Date.parse(event.end) >= dayEnd) return 'all day';
  return `until ${formatTime(event.end)}`;
}

/** Midnight of a "YYYY-MM-DD" date in the Mac's local time zone. */
function localDate(isoDate: string): Date {
  const [y, m, d] = isoDate.split('-').map(Number);
  return new Date(y, m - 1, d);
}

/** The last day an all-day event covers: its end is the exclusive midnight after. */
function lastDay(event: CalendarEvent): Date {
  return new Date(Date.parse(event.end) - 1);
}

function spansDays(event: CalendarEvent): boolean {
  return new Date(event.start).toDateString() !== lastDay(event).toDateString();
}

/** "Tue – Thu" for an all-day event covering several days. */
function dayRange(event: CalendarEvent): string {
  return `${weekdayFormat.format(new Date(event.start))} – ${weekdayFormat.format(lastDay(event))}`;
}

const weekdayFormat = new Intl.DateTimeFormat('en-GB', { weekday: 'short' });
const dayMonthFormat = new Intl.DateTimeFormat('en-GB', { day: 'numeric', month: 'short' });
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

function VideoIcon({ size }: { size: number }) {
  return (
    <svg width={size} height={size} {...iconProps}>
      <rect x="2" y="6" width="14" height="12" rx="2" />
      <path d="m22 8-6 4 6 4V8z" />
    </svg>
  );
}

