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

export type GitHubData = {
  pullRequests: GitHubPullRequest[];
  assignedIssues: GitHubIssue[];
};
