import { useEffect, useRef, useState, type FormEvent, type KeyboardEvent } from 'react';
import { problemOf, sendJSON, type ChatAnswer, type ChatMessage, type Problem } from './api';
import { ChatProblem, SlowNotice } from './chatParts';
import { ChatIcon, iconProps } from './icons';

type Shown = ChatMessage & { lookedAt?: string[] };

const examples = ["What's on tomorrow?", 'What homework is due next?', 'Which of my pull requests are failing?'];

/**
 * The Chat, on every page: answers questions about the calendar, GitHub and
 * homework. It sits outside the pages, so the conversation stays while I move
 * between them; a reload clears it.
 */
export function DashboardChat() {
  const [open, setOpen] = useState(false);
  const [messages, setMessages] = useState<Shown[]>([]);
  const [input, setInput] = useState('');
  const [problem, setProblem] = useState<Problem>();
  // Set while waiting for an answer; aborting it cancels the request.
  const [waiting, setWaiting] = useState<AbortController>();
  const log = useRef<HTMLDivElement>(null);
  const field = useRef<HTMLInputElement>(null);
  const toggle = useRef<HTMLButtonElement>(null);

  // Focus follows the panel: into it on opening, back to the button on closing.
  const wasOpen = useRef(false);
  useEffect(() => {
    if (open) field.current?.focus();
    else if (wasOpen.current) toggle.current?.focus();
    wasOpen.current = open;
  }, [open]);

  useEffect(() => {
    if (log.current) log.current.scrollTop = log.current.scrollHeight;
  }, [messages, waiting, problem, open]);

  async function send(text: string) {
    const content = text.trim();
    if (!content || waiting) return;
    const before = messages;
    const conversation: Shown[] = [...before, { role: 'user', content }];
    const request = new AbortController();
    setMessages(conversation);
    setInput('');
    setProblem(undefined);
    setWaiting(request);
    field.current?.focus();
    try {
      const body = { messages: conversation.slice(-30).map((m) => ({ role: m.role, content: m.content })) };
      const answer = await sendJSON<ChatAnswer>('POST', '/api/chat', body, request.signal);
      setMessages([...conversation, { role: 'assistant', content: answer.message, lookedAt: answer.lookedAt }]);
    } catch (e) {
      // Give the message back, so it can be sent again.
      setMessages(before);
      setInput(content);
      if (!request.signal.aborted) setProblem(problemOf(e));
    }
    setWaiting(undefined);
  }

  function submit(e: FormEvent) {
    e.preventDefault();
    void send(input);
  }

  function onKeyDown(e: KeyboardEvent) {
    if (e.key === 'Escape') setOpen(false);
  }

  return (
    <>
      <button
        ref={toggle}
        type="button"
        className="primary-button chat-toggle"
        aria-expanded={open}
        aria-controls="dashboard-chat"
        hidden={open}
        onClick={() => setOpen(true)}
      >
        <ChatIcon />
        Ask
      </button>
      <section id="dashboard-chat" className="widget chat-panel" aria-label="Chat" hidden={!open} onKeyDown={onKeyDown}>
        <header className="widget-header">
          <div className="widget-header-name">
            <span className="widget-icon">
              <ChatIcon />
            </span>
            <h2 className="widget-title">Ask your Dashboard</h2>
          </div>
          <div className="chat-panel-actions">
            {messages.length > 0 && (
              <button
                type="button"
                className="text-button"
                disabled={waiting !== undefined}
                onClick={() => {
                  setMessages([]);
                  setProblem(undefined);
                  field.current?.focus();
                }}
              >
                Clear
              </button>
            )}
            <button type="button" className="icon-button" aria-label="Close chat" onClick={() => setOpen(false)}>
              <svg width="18" height="18" {...iconProps}>
                <path d="M18 6 6 18M6 6l12 12" />
              </svg>
            </button>
          </div>
        </header>

        <div className="chat-log" role="log" aria-label="Messages" ref={log} tabIndex={0}>
          {messages.length === 0 && (
            <>
              <p className="chat-message chat-message-assistant">
                Ask about your calendar, homework or personal GitHub work. I can look, but not change anything.
              </p>
              <div className="chat-suggestions" role="group" aria-label="Example questions">
                {examples.map((q) => (
                  <button key={q} type="button" className="chat-suggestion" onClick={() => void send(q)}>
                    {q}
                  </button>
                ))}
              </div>
            </>
          )}
          {messages.map((m, i) => (
            <div key={i} className={`chat-turn chat-turn-${m.role}`}>
              <p className={`chat-message chat-message-${m.role}`}>{m.content}</p>
              {m.lookedAt && m.lookedAt.length > 0 && <p className="chat-looked-at">Looked at {m.lookedAt.join(', ')}</p>}
            </div>
          ))}
          {waiting && <p className="chat-message chat-message-assistant chat-busy">…</p>}
        </div>

        {waiting && <SlowNotice onCancel={() => waiting.abort()} />}
        {problem && <ChatProblem problem={problem} />}
        <form className="chat-form" onSubmit={submit}>
          <input
            ref={field}
            className="chat-input"
            aria-label="Your question"
            placeholder="Am I free Friday evening?"
            autoComplete="off"
            maxLength={2000}
            value={input}
            onChange={(e) => setInput(e.target.value)}
          />
          <button type="submit" className="primary-button" disabled={waiting !== undefined || !input.trim()}>
            Send
          </button>
        </form>
        <p className="chat-privacy">
          Your questions, and what's looked up to answer them, are sent to DeepSeek. Links and organizations' GitHub work never are.
        </p>
      </section>
    </>
  );
}
