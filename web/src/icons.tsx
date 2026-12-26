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

/** Goes to another page: ends a short Widget's link to its full page. */
export function ArrowIcon() {
  return (
    <svg width="14" height="14" {...iconProps}>
      <path d="M5 12h14M13 6l6 6-6 6" />
    </svg>
  );
}
