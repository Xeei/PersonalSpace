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
};

export type CalendarDay = {
  date: string;
  allDayEvents: CalendarEvent[];
  timedEvents: CalendarEvent[];
};

export type CalendarData = CalendarDay[];
