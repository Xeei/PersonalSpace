# Notes

What was tried and decided, newest first. Never put secrets here.

## 2026-12-26: Homework in Google Calendar, to see it on the phone

- **Tried:** a one-way copy of Homework to a Google calendar of its own. Branch `feat/homework-google-calendar`.
- **Result:** works against fakes in tests. With the real Google, the owner signed in and the calendar was made. Its events and reminders on the phone were not checked by Claude.
- **Decisions:**
  - Own calendar with the `calendar.app.created` permission, not the main calendar: the code then can't touch the owner's other events (ADR 0004).
  - One way: two-way copying needs rules for conflicts, and nobody asked for it.
  - Compare everything each time instead of queueing changes: it also repairs failed copies and edits made on the phone.
  - Events are matched by a private property holding the Homework ID. Google doesn't document whether an event ID can be used again after deletion.
- **To check with the real Google:** that the reminder of all-day events comes at 18:00 the evening before, what error a missing permission gives, and what a deleted calendar answers (404 is assumed).

## 2026-12-26: Step 1, the Chat answers questions

- **Tried:** `POST /api/chat` with a tool loop over Calendar, GitHub and Homework, and an Ask panel on every page. Branch `feat/dashboard-chat`.
- **Result:** the first exam gave 17 of 20. The model looked only 15 days ahead, because the prompt lists 15 days; it looked at areas a question didn't need; and it called a trip day free. After fixing the prompt: 19 of 20 with a stricter check on areas, and 8 of 8 unseen questions right (one was marked wrong by a bad pattern). Replies take 1-2 s.
- **Decisions:**
  - Organizations' GitHub work is left out in code until the owner has checked with the organization. A user account is recognised by its contribution calendar.
  - The calendar tool looks 6 months ahead, not 7 days: "can I finish prep physics before term starts" needs the term date.
  - Free days and evenings are counted in code, because models miscount.
  - Thinking stays off: fast, and good enough at 19 of 20.
- **Known limits:** the exam uses invented information, one question at a time; follow-up questions and the owner's real calendar are not covered. Free evenings include days away on a trip; the model usually says so.

## 2026-12-26: Homework chat got stuck; first test with the real DeepSeek

- **Seen:** after the first answer the chat showed "…" and nothing else. Two replayed messages hit the 45 s limit.
- **Tried:** six request variants straight to DeepSeek. All answered correctly but took 5-19 s, even a plain "hi". Minutes later the same app over the same connection answered in 2 s.
- **Result:** temporary slowness between the Mac (on a phone hotspot at the time) and DeepSeek. Which side was slow is not proven. It was not CORS, the request format or a dead connection.
- **Decisions:** after 6 s the chat says DeepSeek is slow and offers Cancel; a timeout gets its own message. No automatic retry: replies that took 19 s would have been cut off and paid for twice.
- **Real chat test:** three conversations through the API, one in Thai. "Next Friday", "next Monday" (Thai) and "actually make it Monday" all gave the right date, and every save waited for a yes. Replies took 1.5-2.5 s.

## 2026-12-26: Plan for one Dashboard chat, with files (nothing built yet)

- **Goal:** one AI chat on every page that answers about Calendar, GitHub and Homework, changes Homework, and reads attached files. Diagram: https://claude.ai/artifact/3XdwWekZPoaN5Z4wGHwLSF (private to the owner).
- **Steps:**
  0. The owner tries today's Homework chat with the real DeepSeek key.
  1. Answers, with the tools `get_calendar`, `get_github` and `get_homework`. Done when at least 18 of 20 test questions are right.
  2. Homework changes through `propose_change`. This replaces the Homework chat.
  3. Files through `read_file`: PDF, JPG, PNG and iPhone photos, 25 MB each.
- **Decisions by the owner:**
  - Scope is what the Dashboard already shows. DeepSeek gets only the areas a question needs, never links. Only Homework can be changed, always after Confirm.
  - Sending a whole file to DeepSeek once, to read it, is fine. Files are mostly English, some Thai.
- **Decisions on approach:**
  - Tool calling, not a vector database: the data is short and structured, and similarity search could miss items. Vectors may come later for searching many files.
  - File text comes from DeepSeek's OCR endpoint (`POST /v1/tools/ocr`, $0.225 per 1,000 pages), because its docs say the file isn't stored and it reads scans. The text is kept on the Mac and reused.
  - At most 10 pages per question; files over 50 pages show an estimated cost first.
- **Still to do or check:** ADR 0003, because ADR 0002, the README and the chat's privacy line say Calendar and GitHub data never goes to DeepSeek. Whether DeepSeek trains on API data (its docs don't say; the terms weren't read). Whether the organization allows its repository names to be sent. How well OCR reads Thai, handwriting and graphs: test 5 real files before building step 3.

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
