# Notes

What was tried and decided, newest first. Never put secrets here.

## 2026-12-26: Homework page with an AI chat

- **Tried:** a `/homework` page with a list and a DeepSeek chat that asks for title, course, due date and time, priority and notes. Branch `feat/homework`, stacked on `feat/start-at-login` because both change the CLI usage and README.
- **Result:** Go and frontend tests pass; the page was checked in Chrome with canned chat replies. The chat has not yet run against the real DeepSeek model, because no API key was available.
- **Decisions:**
  - DeepSeek instead of a fixed list of questions or Claude: the owner asked for AI chat and already has a DeepSeek key.
  - `deepseek-flash`, thinking disabled, one forced tool call: DeepSeek answers 400 to a forced tool call in thinking mode, and its JSON mode can return blank content.
  - The model only drafts; the owner agrees before anything is saved. `homework.Guard` enforces it, not only the prompt.
  - The prompt lists the next 15 dates with weekdays, because models miscount "next Friday".
  - One JSON file, not SQLite: short list, no new dependency.
  - Cross-origin and foreign-host requests are refused, since this is the first endpoint that writes (ADR 0002).
