/** The common envelope every Widget endpoint returns (spec #1, API contract). */
export type Envelope<T> = {
  state: 'loaded' | 'empty' | 'stale' | 'unavailable';
  fetchedAt?: string;
  nextRetryAt?: string;
  data?: T;
  /** Present when the Source isn't set up: names the setup command to run. */
  problem?: { message: string; command: string };
};

export type CalendarEvent = {
  title: string;
  start: string;
  end: string;
  link: string;
  meetingLink?: string;
  /** Today's timed event in progress: start <= now < end. */
  isNow: boolean;
  /** Today's timed event that has ended: muted, with no Join. */
  hasEnded: boolean;
};

export type CalendarDay = {
  date: string;
  allDayEvents: CalendarEvent[];
  timedEvents: CalendarEvent[];
};

export type CalendarData = CalendarDay[];
