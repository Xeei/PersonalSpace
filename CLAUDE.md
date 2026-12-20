# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Project status

The repository is empty so far: it holds only a `README.md` with the title "PersonalSpace". There is no source code, build system, tests or tooling yet, so there are no build, lint or test commands to document.

When code is added, update this file with:
- the commands to build, lint and test, including how to run a single test
- the high-level architecture: the main modules and how they fit together

## Agent skills

### Issue tracker

Issues and specs live in GitHub Issues for `Xeei/PersonalSpace`, managed through the `gh` CLI. See `docs/agents/issue-tracker.md`.

### Triage labels

Default label names for the five triage roles: `needs-triage`, `needs-info`, `ready-for-agent`, `ready-for-human`, `wontfix`. See `docs/agents/triage-labels.md`.

### Domain docs

Single-context: one `GLOSSARY.md` and `docs/adr/` at the repo root. See `docs/agents/domain.md`.
