const timeFormat = new Intl.DateTimeFormat('en-GB', { hour: '2-digit', minute: '2-digit', hourCycle: 'h23' });

/** A time in the Mac's local time zone, as "09:30". */
export function formatTime(value: string | Date): string {
  return timeFormat.format(typeof value === 'string' ? new Date(value) : value);
}

/** How long ago a time was, as the GitHub Widget writes it: "now", "20m", "2h", "4d". */
export function formatAge(value: string, now: number = Date.now()): string {
  const minutes = Math.floor((now - new Date(value).getTime()) / 60_000);
  if (minutes < 1) return 'now';
  if (minutes < 60) return `${minutes}m`;
  const hours = Math.floor(minutes / 60);
  if (hours < 24) return `${hours}h`;
  return `${Math.floor(hours / 24)}d`;
}

const dateTimeFormat = new Intl.DateTimeFormat('en-GB', {
  day: 'numeric',
  month: 'short',
  hour: '2-digit',
  minute: '2-digit',
  hourCycle: 'h23',
});

/** A date and time in the Mac's local time zone, as "17 Dec, 14:12". */
export function formatDateTime(value: string): string {
  return dateTimeFormat.format(new Date(value));
}

const dueFormat = new Intl.DateTimeFormat('en-GB', { weekday: 'short', day: 'numeric', month: 'short', year: 'numeric' });

/** When homework is due, as "Fri, 25 Dec 2026, 17:00"; blank without a due date. */
export function formatDue(due: { dueDate: string; dueTime: string }): string {
  if (!due.dueDate) return '';
  // Without a zone, a date with a time is read in the Mac's own time zone.
  const day = dueFormat.format(new Date(`${due.dueDate}T00:00`));
  return due.dueTime ? `${day}, ${due.dueTime}` : day;
}
