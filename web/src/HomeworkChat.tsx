import { useEffect, useRef, useState, type FormEvent } from 'react';
import { problemOf, sendJSON, type ChatMessage, type ChatReply, type HomeworkDetails, type Problem } from './api';
import { ChatIcon } from './icons';
import { formatDue } from './time';

/** How long the chat waits before it says that DeepSeek is slow. */
export const SLOW_AFTER_MS = 6_000;

const emptyDraft: HomeworkDetails = { title: '', course: '', dueDate: '', dueTime: '', notes: '', priority: '' };

/** The Homework chat: asks about one piece of homework, shows the draft and saves it once I agree. */
export function HomeworkChat({ onSaved }: { onSaved: () => void }) {
  const [messages, setMessages] = useState<ChatMessage[]>([]);
  const [draft, setDraft] = useState(emptyDraft);
  const [confirming, setConfirming] = useState(false);
  const [suggestions, setSuggestions] = useState<string[]>([]);
  const [input, setInput] = useState('');
  const [busy, setBusy] = useState(false);
  const [problem, setProblem] = useState<Problem>();
  // Set while waiting for a reply; aborting it cancels the request.
  const [waiting, setWaiting] = useState<AbortController>();
  const log = useRef<HTMLDivElement>(null);
  const field = useRef<HTMLInputElement>(null);

  useEffect(() => {
    if (log.current) log.current.scrollTop = log.current.scrollHeight;
  }, [messages, busy, draft, problem]);

  function reset() {
    setDraft(emptyDraft);
    setConfirming(false);
    setSuggestions([]);
    setProblem(undefined);
  }

  /** Saves a draft; on failure it stays, ready to save again. */
  async function save(details: HomeworkDetails) {
    setProblem(undefined);
    setBusy(true);
    try {
      await sendJSON('POST', '/api/homework', details);
      reset();
      setMessages((m) => [...m, { role: 'assistant', content: `Saved “${details.title}”. What's next?` }]);
      onSaved();
    } catch (e) {
      setProblem(problemOf(e));
    }
    setBusy(false);
  }

  async function send(text: string) {
    const content = text.trim();
    if (!content || busy) return;
    const before = messages;
    const conversation: ChatMessage[] = [...before, { role: 'user', content }];
    setMessages(conversation);
    setInput('');
    setProblem(undefined);
    setBusy(true);
    field.current?.focus();
    const request = new AbortController();
    setWaiting(request);
    try {
      // The server passes on only the latest messages, so older ones needn't be sent.
      const body = { messages: conversation.slice(-30), draft, confirming };
      const reply = await sendJSON<ChatReply>('POST', '/api/homework/chat', body, request.signal);
      setWaiting(undefined);
      setDraft(reply.draft);
      setConfirming(reply.step !== 'ask');
      setSuggestions(reply.step === 'ask' ? reply.suggestions : []);
      if (reply.step === 'save') {
        await save(reply.draft);
        return;
      }
      setMessages([...conversation, { role: 'assistant', content: reply.message }]);
    } catch (e) {
      // Give the message back, so it can be sent again.
      setMessages(before);
      setInput(content);
      if (!request.signal.aborted) setProblem(problemOf(e));
    }
    setWaiting(undefined);
    setBusy(false);
  }

  function submit(e: FormEvent) {
    e.preventDefault();
    void send(input);
  }

  return (
    <section className="widget homework-chat" aria-label="Homework chat">
      <header className="widget-header">
        <div className="widget-header-name">
          <span className="widget-icon">
            <ChatIcon />
          </span>
          <h2 className="widget-title">Add homework</h2>
        </div>
        {messages.length > 0 && (
          <button
            type="button"
            className="text-button"
            disabled={busy}
            onClick={() => {
              reset();
              setMessages([]);
            }}
          >
            Start over
          </button>
        )}
      </header>

      <div className="chat-log" role="log" aria-label="Messages" ref={log} tabIndex={0}>
        <p className="chat-message chat-message-assistant">What homework did you get? Tell me anything you know about it.</p>
        {messages.map((m, i) => (
          <p key={i} className={`chat-message chat-message-${m.role}`}>
            {m.content}
          </p>
        ))}
        {busy && <p className="chat-message chat-message-assistant chat-busy">…</p>}
      </div>
      {waiting && <SlowNotice onCancel={() => waiting.abort()} />}

      <DraftCard draft={draft} />
      {problem && (
        <div className="homework-error" role="alert">
          <p>{problem.message}.</p>
          {problem.command && (
            <p>
              Run <code>{problem.command}</code> in Terminal, then send again.
            </p>
          )}
        </div>
      )}

      {confirming && (
        <button type="button" className="primary-button" disabled={busy} onClick={() => void save(draft)}>
          Save homework
        </button>
      )}
      {suggestions.length > 0 && (
        <div className="chat-suggestions" role="group" aria-label="Quick answers">
          {suggestions.map((s, i) => (
            <button key={i} type="button" className="chat-suggestion" disabled={busy} onClick={() => void send(s)}>
              {s}
            </button>
          ))}
        </div>
      )}
      <form className="chat-form" onSubmit={submit}>
        <input
          ref={field}
          className="chat-input"
          aria-label="Your message"
          placeholder="Physics lab report, due Friday…"
          autoComplete="off"
          maxLength={2000}
          value={input}
          onChange={(e) => setInput(e.target.value)}
        />
        <button type="submit" className="primary-button" disabled={busy || !input.trim()}>
          Send
        </button>
      </form>
      <p className="chat-privacy">Your messages and course names are sent to DeepSeek.</p>
    </section>
  );
}

/** Appears when a reply takes long: says why nothing happens, and offers a way out. */
function SlowNotice({ onCancel }: { onCancel: () => void }) {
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

/** The details collected so far, so I can check them before saving. */
function DraftCard({ draft }: { draft: HomeworkDetails }) {
  const rows = [
    ['Title', draft.title],
    ['Course', draft.course],
    ['Due', formatDue(draft)],
    ['Priority', draft.priority && draft.priority[0].toUpperCase() + draft.priority.slice(1)],
    ['Notes', draft.notes],
  ].filter(([, value]) => value);
  if (rows.length === 0) return null;
  return (
    <dl className="chat-draft" aria-label="Draft">
      {rows.map(([name, value]) => (
        <div key={name}>
          <dt>{name}</dt>
          <dd>{value}</dd>
        </div>
      ))}
    </dl>
  );
}
