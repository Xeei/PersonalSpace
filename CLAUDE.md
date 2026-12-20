# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Commands

Toolchain: Go 1.25, Node 22 (npm). Run from the repo root.

- `make build`: builds the frontend into `internal/webui/dist/app`, then one binary at `bin/personalspace` with it bundled in
- `make test`: every Go and frontend test (`make test-go`, `make test-web` for one side)
- `make lint`: `go vet`, `gofmt` check and TypeScript typecheck
- Development, in two terminals: `make dev-server` (Go server on the configured port) and `make dev-web` (Vite dev server with instant reload; forwards `/api` to the Go server; set `PERSONALSPACE_PORT` if the config's port isn't 8765)
- One Go test: `go test ./internal/server -run TestHealthEndpointReportsOK`
- One frontend test: `npm --prefix web test -- src/Dashboard.test.tsx -t "opens on the Overview"`

Always scope Go commands to `./cmd/... ./internal/...`, never `./...`: that would walk `web/node_modules`.

## Architecture

The spec is issue #1; vocabulary is in `GLOSSARY.md`.

- `cmd/personalspace`: the CLI (`serve`). Loads config, opens the listener, serves until interrupted.
- `internal/config`: reads `~/.config/personalspace/config.toml` (TOML, never secrets). Missing file gives defaults (port 8765); a bad one is an error naming the file.
- `internal/server`: the HTTP handler. Read-only (GET/HEAD only), JSON API under `/api/`, and the built frontend for everything else, with page routes falling back to `index.html`. `Listen` binds `127.0.0.1` only (ADR 0001).
- `internal/webui`: `go:embed` of the built frontend. Without a build it serves a page saying to run `make build`.
- `web/`: Vite + React + TypeScript. `Dashboard` holds the sidebar and the routes (`/` Overview, `/calendar`, `/github`); `main.tsx` wraps it in a `BrowserRouter`. Colours and type follow the Claude Design linked from #1, light/dark from the system setting; fonts are bundled through `@fontsource`.

## Tests

Two seams, as agreed in #1:

- Seam 1, the Go HTTP API: `internal/server` tests start the real handler in memory (`httptest`) with a fake frontend `fs.FS` and call endpoints. Later, fake Sources and a fake clock plug in here.
- Seam 2, the Dashboard in the browser: Vitest + Testing Library render `<Dashboard />` in a `MemoryRouter` (jsdom).

`internal/config` also has its own tests for the config file.

## Agent skills

### Issue tracker

Issues and specs live in GitHub Issues for `Xeei/PersonalSpace`, managed through the `gh` CLI. See `docs/agents/issue-tracker.md`.

### Triage labels

Default label names for the five triage roles: `needs-triage`, `needs-info`, `ready-for-agent`, `ready-for-human`, `wontfix`. See `docs/agents/triage-labels.md`.

### Domain docs

Single-context: one `GLOSSARY.md` and `docs/adr/` at the repo root. See `docs/agents/domain.md`.
