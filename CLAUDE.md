# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Commands

Toolchain: Go 1.25, Node 22 (npm). Run from the repo root.

- `make build`: builds the frontend into `internal/webui/dist/app`, then one binary at `bin/personalspace` with it bundled in
- `make test`: every Go and frontend test (`make test-go`, `make test-web` for one side)
- `make eval-chat`: 20 questions to the real DeepSeek about invented information; needs the owner's API key and costs about a cent. Run it after changing the Chat's prompt or tools
- `make lint`: `go vet`, `gofmt` check and TypeScript typecheck
- Development, in two terminals: `make dev-server` (Go server on the configured port) and `make dev-web` (Vite dev server with instant reload; forwards `/api` to the Go server; set `PERSONALSPACE_PORT` if the config's port isn't 8765)
- One Go test: `go test ./internal/server -run TestCalendarDayWithNoEventsIsEmpty`
- One frontend test: `npm --prefix web test -- src/Dashboard.test.tsx -t "opens on the Overview"`

Always scope Go commands to `./cmd/... ./internal/...`, never `./...`: that would walk `web/node_modules`.

## Architecture

The spec is issue #1; vocabulary is in `GLOSSARY.md`.

- `cmd/personalspace`: the CLI. `serve` loads config, opens the listener and serves until interrupted; `auth google [--client-file <path>]` stores the OAuth client and runs the browser sign-in; `auth github --owner <name>` reads a token with hidden input and stores it in Keychain; `auth deepseek` does the same for the DeepSeek API key. `install` / `uninstall` write and load, or unload and remove, the launchd user agent (`internal/loginitem`).
- `internal/config`: reads `~/.config/personalspace/config.toml` (TOML, never secrets). Holds `port`, `[calendar] ids`, `[github] owners` and `[homework] google_calendar` (default true). Missing file gives defaults (port 8765, calendar `primary`); a bad one is an error naming the file.
- `internal/server`: the HTTP handler. Read-only (GET/HEAD only) except for `/api/homework` (and `POST /api/chat`, which changes nothing), and closed to other websites (cross-origin requests and foreign host names are refused, ADR 0002). JSON API under `/api/`, and the built frontend for everything else, with page routes falling back to `index.html`. `Listen` binds `127.0.0.1` only (ADR 0001). Each Widget endpoint (`GET /api/calendar`, `GET /api/github`) returns the common envelope (`state`, `fetchedAt`, `nextRetryAt`, `data`, `problem`) from #1: `loaded`, `empty`, `stale` (last good data after a failed fetch) or `unavailable`.
- `internal/freshness`: the in-memory cache in front of each Source. At most one fetch per minute (`Interval`), success or failure; keeps the last good result and the retry time. The Widget's view is rebuilt from the cached raw result on every request, with the current time.
- `internal/calendar`: the Calendar Widget. The `Source` interface (the seam for fakes), `ErrNotSetUp`, and the logic that builds the Widget's view from raw events and the injected current time: 8 days (today and the next 7) in local time, each event on every day it overlaps, declined events hidden, `isNow` and `hasEnded` on today's timed events. The frontend never reads the clock for these.
- `internal/github`: the GitHub Widget. The `Source` interface (one per configured owner), `ErrNotSetUp`, and the logic that merges every owner's review requests and my pull requests into one list tagged by role, and assigned issues with their Project Status, sorted by last update; it turns each pull request's raw commit statuses and workflow runs into one CI status. It also builds my contribution graph from the owner that is a user account: every day of the past year ending today (from the injected clock), each shaded 0–4 by the quartiles of the active days. No owners, or an owner whose token is missing or refused, is a `problem`.
- `internal/githubapi`: GitHub. `Source`, the thin real adapter over the REST API (search, commit statuses, Actions workflow runs) one GraphQL search for assigned issues with their project items, and one GraphQL query for the owner's contribution calendar (only a user account has one), reading the owner's token from Keychain on every call.
- `internal/googlecal`: Google Calendar. Client-file parsing, the loopback OAuth sign-in (PKCE, `calendar.readonly` and `calendar.app.created`), `Homework` (the adapter for the Homework calendar), and `Source`, the thin real adapter over the Calendar REST API. It reads credentials from Keychain on every call, so a sign-in takes effect without a restart.
- `internal/homework`: the Homework Widget, which has no Source (ADR 0002). `Store` keeps items in `~/Library/Application Support/personalspace/homework.json`; `BuildView` sorts them and works out `isOverdue` and `daysLeft` from the injected current time. The `Assistant` interface (the seam for fakes) runs the chat; `Guard` lets a save through only for a draft the owner has seen. Endpoints: `GET`/`POST /api/homework`, `PATCH`/`DELETE /api/homework/{id}`, and `POST /api/homework/chat`, which is stateless and saves nothing: the frontend sends the conversation and draft each time, then posts the agreed draft.
- `internal/homeworksync`: the one-way copy of Homework to a Google calendar of its own (ADR 0004). `Syncer.Run` compares everything at start, after each change and every 15 minutes, and makes the calendar match; the `Calendar` interface is the seam for fakes. `GET /api/homework` returns its state as `calendarSync` (`waiting`, `synced`, `signIn`, `failed`; absent when turned off). The calendar's ID is kept in `homework.json`.
- `internal/chat`: the Chat (ADR 0003), served by `POST /api/chat`. `Reply` runs the loop: the `Model` (the seam for fakes) asks for tools, the Chat runs them and sends back the results, at most 6 rounds. `tools.go` holds `get_calendar` (up to 6 months ahead, straight from the Source, with free days and evenings counted in code), `get_github` (the Widget's cache, without organizations) and `get_homework`. What must never reach the model (links, declined events, organizations' work) is left out there, not by the prompt. The endpoint is stateless: the browser sends the conversation each time.
- `internal/deepseek`: DeepSeek's chat completions. `Model` is the Chat's. `Assistant` is the Homework chat's: it holds that prompt and forces one tool call with thinking disabled (DeepSeek refuses forced calls in thinking mode).
- `internal/loginitem`: start at login. The launchd user agent `com.github.xeei.personalspace` in `~/Library/LaunchAgents` runs `<executable> serve` at load, restarts after a crash and logs to `~/Library/Logs/personalspace.log`. `launchctl` is injected, so tests fake launchd; install and uninstall are both safe to repeat.
- `internal/secrets`: the secret store over macOS Keychain (service `personalspace`). Secrets never go in files.
- `internal/webui`: `go:embed` of the built frontend. Without a build it serves a page saying to run `make build`.
- `web/`: Vite + React + TypeScript. `Dashboard` holds the sidebar and the routes (`/` Overview, `/calendar`, `/github`, `/homework`); the Overview shows each Widget's short form (`<CalendarWidget short />`, `<GitHubWidget short />`); `main.tsx` wraps it in a `BrowserRouter`. `DashboardChat` sits beside the routes, so its conversation survives moving between pages; `chatParts.tsx` holds what it shares with the Homework chat. Each Widget fetches its own endpoint through `useWidget` (`src/api.ts` holds the envelope types) and shows its status in `WidgetHeader`. `AutoRefresh` (`src/refresh.tsx`) refetches every Widget every 5 minutes; the sidebar shows the last and next refresh, and reads `/api/github` for the review-request count (pull requests with role `review`). Colours and type follow the Claude Design linked from #1, light/dark from the system setting; fonts are bundled through `@fontsource`.

## Tests

Two seams, as agreed in #1:

- Seam 1, the Go HTTP API: `internal/server` tests start the real handler in memory (`httptest`) with a fake frontend `fs.FS`, fake Sources and a fake clock, and call endpoints. They never call Google or DeepSeek. Homework tests use the real `Store` in a temporary folder.
- Seam 2, the Dashboard in the browser: Vitest + Testing Library render `<Dashboard />` in a `MemoryRouter` (jsdom), with the API replaced by canned envelopes (`stubApi` in `web/src/test/api.ts`). Tests run in the Asia/Bangkok time zone.

`internal/config`, `internal/googlecal` (client-file parsing, and the Homework calendar against a fake HTTP API), `internal/loginitem` (against a fake `launchctl`) and `internal/deepseek` (against a fake HTTP API) also have their own small tests. Not tested automatically, by design: the real Google adapter, Keychain, the OAuth browser flow, and real launchd.

## Agent skills

### Issue tracker

Issues and specs live in GitHub Issues for `Xeei/PersonalSpace`, managed through the `gh` CLI. See `docs/agents/issue-tracker.md`.

### Triage labels

Default label names for the five triage roles: `needs-triage`, `needs-info`, `ready-for-agent`, `ready-for-human`, `wontfix`. See `docs/agents/triage-labels.md`.

### Domain docs

Single-context: one `GLOSSARY.md` and `docs/adr/` at the repo root. See `docs/agents/domain.md`.
