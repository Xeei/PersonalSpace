import { useId, type CSSProperties } from 'react';
import type { ContributionDay } from './api';

const levels = [0, 1, 2, 3, 4] as const;
const numberFormat = new Intl.NumberFormat('en-GB');
// en-US: "Sep" rather than en-GB's "Sept", so every label fits three letters.
const monthFormat = new Intl.DateTimeFormat('en-US', { month: 'short' });
const dayFormat = new Intl.DateTimeFormat('en-GB', { day: 'numeric', month: 'short', year: 'numeric' });

/**
 * My contribution graph for the past year: one cell per day, a column per
 * week from Sunday to Saturday, shaded by the level the server gives each day.
 */
export function ContributionGraph({ days }: { days: ContributionDay[] }) {
  const headingId = useId();
  const total = days.reduce((sum, day) => sum + day.count, 0);
  const summary = `${numberFormat.format(total)} ${total === 1 ? 'contribution' : 'contributions'} in the last year`;
  // Blank cells before the first day, so each column starts on a Sunday.
  const lead = localDate(days[0].date).getDay();
  const weeks = Math.ceil((lead + days.length) / 7);

  return (
    <section className="contributions" aria-labelledby={headingId}>
      <div className="contributions-header">
        <h3 id={headingId} className="widget-section-title">
          Contributions
        </h3>
        <p className="contributions-total">{summary}</p>
      </div>
      <div className="contributions-scroll">
        <div className="contributions-graph" role="img" aria-label={summary} style={{ '--weeks': weeks } as CSSProperties}>
          <div className="contributions-months" aria-hidden="true">
            {monthLabels(days, lead).map(({ week, label }) => (
              <span key={week} style={{ gridColumnStart: week + 1 }}>
                {label}
              </span>
            ))}
          </div>
          <div className="contributions-days">
            {Array.from({ length: lead }, (_, i) => (
              <span key={`lead-${i}`} />
            ))}
            {days.map((day) => (
              <span
                key={day.date}
                className={`contributions-cell contributions-level-${day.level}`}
                title={`${day.count === 0 ? 'No' : numberFormat.format(day.count)} ${day.count === 1 ? 'contribution' : 'contributions'} on ${dayFormat.format(localDate(day.date))}`}
              />
            ))}
          </div>
        </div>
      </div>
      <div className="contributions-legend" aria-hidden="true">
        Less
        {levels.map((level) => (
          <span key={level} className={`contributions-cell contributions-level-${level}`} />
        ))}
        More
      </div>
    </section>
  );
}

/**
 * The month names over the graph: each over the column holding that month's
 * first day, skipping one that would crowd the first column's label.
 */
function monthLabels(days: ContributionDay[], lead: number): { week: number; label: string }[] {
  const labels: { week: number; label: string }[] = [];
  days.forEach((day, i) => {
    const date = localDate(day.date);
    if (date.getDate() !== 1) return;
    labels.push({ week: Math.floor((lead + i) / 7), label: monthFormat.format(date) });
  });
  const first = labels[0];
  if (!first || first.week >= 3) {
    labels.unshift({ week: 0, label: monthFormat.format(localDate(days[0].date)) });
  }
  return labels;
}

/** Midnight of a "YYYY-MM-DD" date in the Mac's local time zone. */
function localDate(isoDate: string): Date {
  const [y, m, d] = isoDate.split('-').map(Number);
  return new Date(y, m - 1, d);
}
