import { useEffect, useState } from 'react';
import type { Problem } from './api';

/** How long a chat waits before it says that DeepSeek is slow. */
export const SLOW_AFTER_MS = 6_000;

/** Appears when a reply takes long: says why nothing happens, and offers a way out. */
export function SlowNotice({ onCancel }: { onCancel: () => void }) {
  const [slow, setSlow] = useState(false);
  useEffect(() => {
    const id = setTimeout(() => setSlow(true), SLOW_AFTER_MS);
    return () => clearTimeout(id);
  }, []);
  return (
    <div className="chat-slow" role="status">
      {slow && (
        <>
          <span>DeepSeek is slow right now. Still waiting…</span>
          <button type="button" className="text-button" onClick={onCancel}>
            Cancel
          </button>
        </>
      )}
    </div>
  );
}

/** Why a message couldn't be sent, with the command that fixes it if there is one. */
export function ChatProblem({ problem }: { problem: Problem }) {
  return (
    <div className="homework-error" role="alert">
      <p>{problem.message}.</p>
      {problem.command && (
        <p>
          Run <code>{problem.command}</code> in Terminal, then send again.
        </p>
      )}
    </div>
  );
}
