import { useEffect, useState } from 'react';
import { problemOf, sendJSON, type CalendarSync, type HomeworkData, type HomeworkItem } from './api';
import { CheckIcon, HomeworkIcon, iconProps, RetryIcon } from './icons';
import { formatDue } from './time';
import { useWidget, type WidgetResult } from './useWidget';
import { WidgetHeader } from './WidgetHeader';
import { WidgetMessage } from './WidgetMessage';

/** How soon to look again while a change is being copied to Google Calendar. */
export const SYNC_CHECK_MS = 2000;

/** The Homework Widget: homework still to do, soonest due first, then what's done. */
export function HomeworkWidget(props: { version: number; onChange: () => void }) {
  const [checks, setChecks] = useState(0);
  const result = useWidget<HomeworkData>('/api/homework', props.version + checks);
  const [error, setError] = useState('');

  const calendarSync = result.status === 'done' ? result.envelope.data?.calendarSync : undefined;
  useEffect(() => {
    if (calendarSync !== 'waiting') return;
    const id = setTimeout(() => setChecks((n) => n + 1), SYNC_CHECK_MS);
    return () => clearTimeout(id);
  }, [result, calendarSync]);

  async function change(method: 'PATCH' | 'DELETE', item: HomeworkItem, body?: unknown) {
    setError('');
    try {
      await sendJSON(method, `/api/homework/${item.id}`, body);
    } catch (e) {
      setError(problemOf(e).message);
    }
    props.onChange();
  }

  return (
    <section className="widget" aria-label="Homework">
      <WidgetHeader icon={<HomeworkIcon />} title="To do" result={result} />
      {error && (
        <p className="homework-error" role="alert">
          {error}
        </p>
      )}
      <HomeworkBody
        result={result}
        onDone={(item, done) => change('PATCH', item, { done })}
        onDelete={(item) => {
          if (window.confirm(`Delete “${item.title}”? This can't be undone.`)) void change('DELETE', item);
        }}
      />
      {calendarSync && <CalendarSyncNote state={calendarSync} />}
    </section>
  );
}

/** Whether homework is in Google Calendar, and what to do when it isn't. */
function CalendarSyncNote({ state }: { state: CalendarSync }) {
  return (
    <p className="homework-sync" role="status" aria-label="Google Calendar">
      {state === 'waiting' && 'Copying to Google Calendar…'}
      {state === 'synced' && 'Homework with a due date is in your Google calendar “Homework”.'}
      {state === 'signIn' && (
        <>
          Not copied to Google Calendar yet. Run <code>personalspace auth google</code> in Terminal and tick every box.
        </>
      )}
      {state === 'failed' && "Google Calendar couldn't be updated. Your homework is saved here, and the copy is tried again soon."}
    </p>
  );
}

type Actions = {
  onDone: (item: HomeworkItem, done: boolean) => void;
  onDelete: (item: HomeworkItem) => void;
};

function HomeworkBody({ result, ...actions }: { result: WidgetResult<HomeworkData> } & Actions) {
  if (result.status === 'loading') {
    return (
      <div className="skeleton" role="status" aria-label="Loading homework">
        <div className="skeleton-bar" style={{ width: '72%' }} />
        <div className="skeleton-bar" style={{ width: '54%' }} />
        <div className="skeleton-bar" style={{ width: '64%' }} />
      </div>
    );
  }
  const { data } = result.envelope;
  if (!data) {
    return (
      <WidgetMessage icon={<RetryIcon />} title="Homework couldn't be read">
        <p>The Dashboard's server isn't answering, or its homework file is damaged. The server's log says which.</p>
      </WidgetMessage>
    );
  }
  return (
    <>
      {data.open.length === 0 ? (
        <WidgetMessage icon={<CheckIcon size={20} />} accent title="No homework to do">
          <p>Tell the chat about the next one.</p>
        </WidgetMessage>
      ) : (
        <HomeworkList label="Homework to do" items={data.open} {...actions} />
      )}
      {data.done.length > 0 && (
        <details className="homework-done">
          <summary className="widget-section-title">Done ({data.done.length})</summary>
          <HomeworkList label="Homework done" items={data.done} {...actions} />
        </details>
      )}
    </>
  );
}

function HomeworkList({ label, items, onDone, onDelete }: { label: string; items: HomeworkItem[] } & Actions) {
  return (
    <ul className="homework-items" aria-label={label}>
      {items.map((item) => (
        <li key={item.id} className={item.done ? 'homework-item homework-item-done' : 'homework-item'}>
          <input
            type="checkbox"
            className="homework-check"
            aria-label={`${item.title} is done`}
            checked={item.done}
            onChange={(e) => onDone(item, e.target.checked)}
          />
          <div className="homework-item-text">
            {item.course && <span className="homework-item-course">{item.course}</span>}
            <span className="homework-item-title">{item.title}</span>
            {item.dueDate && <span className="homework-item-due">{formatDue(item)}</span>}
            {item.notes && <p className="homework-item-notes">{item.notes}</p>}
          </div>
          <div className="homework-item-tags">
            {!item.done && <DueTag item={item} />}
            {!item.done && item.priority === 'high' && <span className="tag tag-status">High priority</span>}
            {!item.done && item.priority === 'low' && <span className="tag">Low priority</span>}
          </div>
          <button type="button" className="icon-button" aria-label={`Delete ${item.title}`} onClick={() => onDelete(item)}>
            <svg width="16" height="16" {...iconProps}>
              <path d="M4 7h16M10 11v6M14 11v6M6 7l1 13h10l1-13M9 7V4h6v3" />
            </svg>
          </button>
        </li>
      ))}
    </ul>
  );
}

/** How soon open homework is due, in words; colour only adds to them. */
function DueTag({ item }: { item: HomeworkItem }) {
  if (item.isOverdue) return <span className="tag tag-overdue">Overdue</span>;
  if (item.daysLeft === undefined) return null;
  if (item.daysLeft === 0) return <span className="tag tag-soon">Today</span>;
  if (item.daysLeft === 1) return <span className="tag tag-soon">Tomorrow</span>;
  return <span className="tag">In {item.daysLeft} days</span>;
}
