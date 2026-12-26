import { useState } from 'react';
import { HomeworkChat } from './HomeworkChat';
import { HomeworkWidget } from './HomeworkWidget';

/** The Homework page: what's still to do, and the chat that adds to it. */
export function HomeworkPage() {
  // Goes up by one on every change, so the list is fetched again.
  const [version, setVersion] = useState(0);
  const changed = () => setVersion((v) => v + 1);
  return (
    <div className="homework-page">
      <HomeworkWidget version={version} onChange={changed} />
      <HomeworkChat onSaved={changed} />
    </div>
  );
}
