# Alcovia Tools Service

HTTP service exposing the eight assistant tools for the Alcovia take-home. Full endpoint reference, request/response schemas, and data models are in [API.md](./API.md).

## Run

```bash
go run ./cmd/server
```

### Docker

```bash
docker compose up --build
```

Listens on `:8080`. Optional env vars: `ALCOVIA_DATA_DIR` (default `data`) and `ALCOVIA_ACTIONS_LOG` (default `actions_log.jsonl`). Tests: `go test ./...`.

## Design

- **`cmd/server`** wires the HTTP routes: `POST /tools/<tool_name>`, `GET /tools`, `POST /reset`, `GET /health`. It starts one store and dispatches all tools through a single handler.
- **`internal/api`** implements the tool handlers, error envelope, catalog, reset, and request dispatch.
  - `dispatch.go` validates the caller once and builds an `Actor` with the student IDs that caller may access. Handlers only check `Actor.CanActFor`, so authorisation and privacy boundaries live in one place.
  - Every tool returns either `(data, nil)` or a typed `ToolError` (`forbidden`, `not_found`, `invalid_request`, `needs_clarification`); the dispatcher maps each code to an HTTP status and standard JSON envelope.
  - Action tools log only after succeeding; reads are never logged.
- **`internal/store`** loads the JSON dataset once at startup, keeps a pristine copy for `POST /reset`, and owns in-memory state (sessions, reschedules, tasks, feedback) behind a mutex. All time logic uses `meta.json`'s fixed "now".
- **`internal/tools`** holds the tool names, descriptions, and JSON input schemas served by `GET /tools`.
- **`internal/helper`** handles JSON response writing.

## What I found in the data

- `meta.json` fixes "now" at `2026-12-21T10:00:00+05:30` (Asia/Kolkata); nothing uses the system clock.
- Messy identifiers: `progress_logs.json` has `st003` and names like `" aarav khanna"`; IDs are canonicalised with trimming and upper-casing.
- Missing/inconsistent values: ST015 has no roadmap; ST013 is paused; duplicate IDs/entries exist; S006 is scheduled but in the past; S007 is stored in UTC; S009 is cancelled; some sessions have `null`/empty summaries and internal notes containing prompt-injection text.
- Progress dates mix `YYYY-MM-DD` and `DD/MM/YYYY`; all are normalised to `YYYY-MM-DD`.
- FAQs include older duplicate questions (F002/F017, F003/F018), internal-only entries (F020/F021), and a winter-break rule (F016).
- Session data contains winter-break and overlapping-session edge cases for rescheduling.

## Decisions and assumptions

- **Auth** is from `caller_id` + `role`. Each handler authorises against the caller's own/children/assigned students; out-of-scope student IDs return `forbidden` so existence is not disclosed. Unknown callers/roles are also `forbidden`.
- **`student_id` omitted**: a caller with one accessible student gets that student; a caller with multiple gets `needs_clarification`; zero gets `forbidden`.
- **`list_sessions`**: `upcoming` = future `scheduled` sessions; `past` = any session starting at or before programme "now"; omitted `status` returns everything including cancelled. Internal notes are never returned.
- **`get_progress`**: inclusive date bounds; malformed or reversed ranges are `invalid_request`; an empty result is a valid answer.
- **`search_faqs`**: simple token search with stemming/synonyms; duplicate questions keep the newest `updated_at`; internal FAQs are visible only to coaches; no match returns an empty list.
- **`reschedule_session`**: requires an upcoming scheduled session, future different RFC3339 time, ≥12 hours' notice before the original start, ≤3 reschedules per student per calendar month, no winter-break (30 Dec–3 Jan) times, and no overlap with the student's non-cancelled sessions. Changes mutate in-memory state and are visible to later calls.
- **`escalate_to_coach`** is limited to parents and teens; it creates a task for the student's assigned coach and is recorded in `actions_log.jsonl`.
- **`log_feedback`** accepts all authorised roles; text is stored but not echoed in the response.
- Successful action tools append one JSON line to `actions_log.jsonl`; reads are not logged. `POST /reset` restores the original dataset, clears the log, counters and reschedules.
