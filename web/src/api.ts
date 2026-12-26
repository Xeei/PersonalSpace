/** The common envelope every Widget endpoint returns (spec #1, API contract). */
export type Envelope<T> = {
  state: 'loaded' | 'empty' | 'stale' | 'unavailable';
  fetchedAt?: string;
  nextRetryAt?: string;
  data?: T;
  /** Present when the Source isn't set up: names the setup command to run, if a command fixes it. */
  problem?: { message: string; command?: string };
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

export type CIStatus = 'passing' | 'failing' | 'pending' | 'none';

export type GitHubItem = {
  owner: string;
  repository: string;
  number: number;
  title: string;
  link: string;
  updatedAt: string;
};

/** Why a pull request is in the GitHub Widget: my review is requested, or it's mine. */
export type Role = 'review' | 'mine';

export type GitHubPullRequest = GitHubItem & {
  role: Role;
  /** Set on my own pull requests only. */
  ciStatus?: CIStatus;
};

export type GitHubIssue = GitHubItem & {
  /** The issue's Status in each GitHub Project the token can read; empty when none. */
  projectStatuses: { project: string; status: string }[];
};

/** One day of my contribution graph; level is its shade, 0 (none) to 4 (busiest). */
export type ContributionDay = {
  date: string;
  count: number;
  level: 0 | 1 | 2 | 3 | 4;
};

export type GitHubData = {
  pullRequests: GitHubPullRequest[];
  assignedIssues: GitHubIssue[];
  /** Every day of the past year, oldest first, ending today; empty when no owner is a user account. */
  contributions: ContributionDay[];
};

export type Priority = 'low' | 'normal' | 'high';

/** What is noted about one piece of homework; in a draft any detail can be blank. */
export type HomeworkDetails = {
  title: string;
  course: string;
  /** A day in the Mac's time zone, "2026-12-31". */
  dueDate: string;
  /** "17:00"; blank means the end of the due date. */
  dueTime: string;
  notes: string;
  priority: Priority | '';
};

export type HomeworkItem = HomeworkDetails & {
  id: string;
  done: boolean;
  isOverdue: boolean;
  /** Calendar days from today to the due date; absent without one. */
  daysLeft?: number;
};

export type HomeworkData = {
  /** Still to do, soonest due first. */
  open: HomeworkItem[];
  /** Finished, newest first. */
  done: HomeworkItem[];
  /** How the copy in Google Calendar stands; absent when that is turned off. */
  calendarSync?: CalendarSync;
};

/** waiting: a change is being copied; signIn: the owner has to sign in to Google; failed: it is tried again later. */
export type CalendarSync = 'waiting' | 'synced' | 'signIn' | 'failed';

export type ChatMessage = { role: 'user' | 'assistant'; content: string };

/** The Chat's answer to a question. */
export type ChatAnswer = {
  message: string;
  /** The areas whose information was used: "Calendar", "GitHub", "Homework". */
  lookedAt: string[];
};

/** The Homework chat's next message with the updated draft. */
export type ChatReply = {
  message: string;
  draft: HomeworkDetails;
  /** ask: a detail is missing; confirm: it asks whether to save; save: the owner agreed. */
  step: 'ask' | 'confirm' | 'save';
  suggestions: string[];
};

export type Problem = NonNullable<Envelope<never>['problem']>;

/** A request the Dashboard's server refused or couldn't carry out. */
export class ApiError extends Error {
  constructor(readonly problem: Problem) {
    super(problem.message);
  }
}

/** Sends a change to the Dashboard's server; every failure is an ApiError. */
export async function sendJSON<T>(method: 'POST' | 'PATCH' | 'DELETE', path: string, body?: unknown, signal?: AbortSignal): Promise<T> {
  let res: Response;
  try {
    res = await fetch(path, {
      method,
      headers: { 'Content-Type': 'application/json' },
      body: body === undefined ? undefined : JSON.stringify(body),
      signal,
    });
  } catch {
    throw new ApiError({ message: "The Dashboard's server can't be reached" });
  }
  const answer = await res.json().catch(() => undefined);
  if (!res.ok) throw new ApiError(answer?.problem ?? { message: `The Dashboard's server answered ${res.status}` });
  return answer as T;
}

/** The problem to show for a failed sendJSON. */
export function problemOf(error: unknown): Problem {
  return error instanceof ApiError ? error.problem : { message: 'Something went wrong' };
}
