/** Shared attributes of the Dashboard's line icons. */
export const iconProps = {
  'aria-hidden': true,
  viewBox: '0 0 24 24',
  fill: 'none',
  stroke: 'currentColor',
  strokeWidth: 2,
  strokeLinecap: 'round',
  strokeLinejoin: 'round',
} as const;

/** A Source that hasn't answered and will be asked again. */
export function RetryIcon() {
  return (
    <svg width="20" height="20" {...iconProps}>
      <path d="M21 12a9 9 0 1 1-3-6.7L21 8" />
      <path d="M21 3v5h-5" />
    </svg>
  );
}

/** GitHub, drawn as a pull request. */
export function GitHubIcon() {
  return (
    <svg width="18" height="18" {...iconProps}>
      <circle cx="6" cy="6" r="2.5" />
      <circle cx="6" cy="18" r="2.5" />
      <circle cx="18" cy="18" r="2.5" />
      <path d="M6 8.5v7M18 15.5V9a3 3 0 0 0-3-3h-4" />
      <path d="m13 4-2 2 2 2" />
    </svg>
  );
}

export function CheckIcon({ size }: { size: number }) {
  return (
    <svg width={size} height={size} {...iconProps} strokeWidth={size < 16 ? 3 : 2.4}>
      <path d="M20 6 9 17l-5-5" />
    </svg>
  );
}

/** Homework, drawn as an open book. */
export function HomeworkIcon() {
  return (
    <svg width="18" height="18" {...iconProps}>
      <path d="M12 6c-2-1.5-5-2-9-2v14c4 0 7 .5 9 2 2-1.5 5-2 9-2V4c-4 0-7 .5-9 2ZM12 6v14" />
    </svg>
  );
}

export function ChatIcon() {
  return (
    <svg width="18" height="18" {...iconProps}>
      <path d="M21 12a8 8 0 0 1-8 8H4l2-3.5A8 8 0 1 1 21 12Z" />
    </svg>
  );
}

/** Goes to another page: ends a short Widget's link to its full page. */
export function ArrowIcon() {
  return (
    <svg width="14" height="14" {...iconProps}>
      <path d="M5 12h14M13 6l6 6-6 6" />
    </svg>
  );
}
