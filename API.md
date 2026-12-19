# Alcovia Tools Service — API Reference

HTTP API exposing the eight assistant tools described in `ASSIGNMENT.md`.

- **Base URL:** `http://localhost:8080`
- **Content-Type:** `application/json`
- **Current time:** all time-based logic uses the fixed programme time from `data/meta.json` (`2026-12-21T10:00:00+05:30`, Asia/Kolkata), never the system clock.
- **Stateful behaviour:** successful action tools (`reschedule_session`, `escalate_to_coach`, `log_feedback`) mutate in-memory state and append to `actions_log.jsonl`. Changes are visible to later calls until the next `POST /reset`.

---

## Table of Contents

1. [Authentication & Identity](#authentication--identity)
2. [Common Request Format](#common-request-format)
3. [Common Response Format](#common-response-format)
4. [Error Codes & HTTP Statuses](#error-codes--http-statuses)
5. [Endpoints](#endpoints)
   - [GET /health](#get-health)
   - [GET /tools](#get-tools)
   - [POST /tools/&lt;tool_name&gt;](#post-toolstool_name)
   - [POST /reset](#post-reset)
6. [Tools](#tools)
   - [list_students](#list_students)
   - [get_roadmap](#get_roadmap)
   - [list_sessions](#list_sessions)
   - [get_progress](#get_progress)
   - [search_faqs](#search_faqs)
   - [reschedule_session](#reschedule_session)
   - [escalate_to_coach](#escalate_to_coach)
   - [log_feedback](#log_feedback)
7. [Data Models](#data-models)
8. [Action Log Format](#action-log-format)
9. [Shared Rules & Edge Cases](#shared-rules--edge-cases)

---

## Authentication & Identity

There is no token/session auth. Every tool call carries the authenticated caller's identity in the request body:

| Field | Type | Description |
|---|---|---|
| `caller_id` | string | Canonical ID of the caller: a student ID (`ST001`), parent ID (`P001`), or coach ID (`C01`). Trimmed and upper-cased before lookup. |
| `role` | string | One of `teen`, `parent`, `coach` (case-insensitive). |

Caller scope:

| Role | `caller_id` must exist in | Students the caller may act for |
|---|---|---|
| `teen` | `students.json` | Only themselves (`ST...` = caller ID) |
| `parent` | `parents.json` | Their linked children (`Parent.StudentIDs`) |
| `coach` | `coaches.json` | Their assigned students (`Coach.StudentIDs`) |

Rules:

- Unknown caller IDs or roles return `forbidden` — never `not_found` — so existence of IDs is not disclosed.
- A student ID outside the caller's scope returns `forbidden` (not `not_found`), again to avoid leaking existence.
- A valid caller with an in-scope student ID that does not exist in the store returns `not_found`.

---

## Common Request Format

All tool calls use `POST /tools/<tool_name>` with this JSON body:

```json
{
  "caller_id": "P007",
  "role": "parent",
  "args": { "student_id": "ST012", "status": "upcoming" }
}
```

| Field | Type | Required | Description |
|---|---|---|---|
| `caller_id` | string | yes | Authenticated caller ID. |
| `role` | string | yes | `teen`, `parent`, or `coach`. |
| `args` | object | no | Tool-specific arguments. Omitted or `null` is treated as `{}`. |

Request body limit: 1 MiB. A malformed or non-object body returns `invalid_request` with HTTP `400`.

---

## Common Response Format

Success:

```json
{
  "ok": true,
  "data": { }
}
```

Error:

```json
{
  "ok": false,
  "error": {
    "code": "forbidden",
    "message": "you are not allowed to access this student"
  }
}
```

`error.code` is always one of the four codes below; `error.message` is a human/model-readable explanation.

---

## Error Codes & HTTP Statuses

| `error.code` | HTTP status | Meaning |
|---|---|---|
| `forbidden` | `403` | Caller identity/role unknown, student/action out of scope, or a policy limit (e.g. reschedule quota, coach escalating). |
| `not_found` | `404` | Requested tool, session, student (in scope), roadmap, or assigned coach does not exist. |
| `invalid_request` | `400` | Malformed body, missing/empty/wrong-type argument, bad date/time, reversed range, or an action that is not allowed (past/winter-break/overlap/insufficient notice). |
| `needs_clarification` | `400` | `student_id` was omitted and the caller can act for more than one student. |

Notes:

- Unknown route paths such as `POST /tools/unknown_tool` return `not_found`.
- Wrong HTTP method (e.g. `GET /tools/list_students`) returns `invalid_request` with HTTP `405` and an `Allow` header.
- `POST /reset` can additionally return HTTP `500` with code `internal_error` if the dataset cannot be re-parsed.

---

## Endpoints

### GET /health

Liveness check.

- **Request:** no body.
- **Response:** `200 OK`, `Content-Type: text/plain`, body `ok`.

```bash
curl http://localhost:8080/health
# ok
```

---

### GET /tools

Returns the tool catalogue a model reads to decide which tool to call and how. Each tool has a `name`, `description`, and JSON Schema `input_schema` for its `args`.

- **Request:** no body.
- **Response:** `200 OK`

```json
{
  "tools": [
    {
      "name": "list_students",
      "description": "List the students the authenticated caller is allowed to act for: ...",
      "input_schema": {
        "type": "object",
        "properties": {
          "name": { "type": "string", "description": "..." }
        },
        "additionalProperties": false
      }
    }
  ]
}
```

- Wrong method returns `405` `invalid_request`.

---

### POST /tools/&lt;tool_name&gt;

Dispatch one tool call. See [Tools](#tools) for each tool's arguments and response `data`.

- **Request:** [Common Request Format](#common-request-format)
- **Response:** [Common Response Format](#common-response-format)
- Valid `tool_name` values: `list_students`, `get_roadmap`, `list_sessions`, `get_progress`, `search_faqs`, `reschedule_session`, `escalate_to_coach`, `log_feedback`.

---

### POST /reset

Restores the original dataset loaded at startup, clears `actions_log.jsonl`, and resets task/feedback counters and reschedule history.

- **Request:** no body (any body is ignored).
- **Response:** `200 OK`

```json
{
  "ok": true,
  "data": { "reset": true }
}
```

- Wrong method returns `405` `invalid_request`.

---

## Tools

Every tool request body has the common envelope `{ "caller_id", "role", "args" }`. The sections below define `args` and the `data` object returned on success.

Unless stated otherwise, a tool returning a `student_id` argument:

- **Omitting `student_id`** (or passing `null`):
  - if the caller can act for exactly one student, that student is used;
  - if the caller can act for zero students, returns `forbidden`;
  - if the caller can act for more than one student, returns `needs_clarification`.
- **Passing `student_id`:** trimmed and upper-cased; must be in scope (`forbidden` otherwise) and exist (`not_found` otherwise).

### list_students

List students the caller can act for, optionally filtered by name. Read-only.

**Args**

| Arg | Type | Required | Description |
|---|---|---|---|
| `name` | string | no | Partial, case-insensitive name filter; surrounding whitespace is trimmed. An empty/whitespace-only value is treated as no filter. |

**Response `data`**

```json
{
  "students": [
    {
      "student_id": "ST001",
      "name": "Ishaan Verma",
      "grade": 8,
      "coach_id": "C01",
      "status": "active"
    }
  ]
}
```

- Sorted by `student_id` ascending.
- Empty `students` array is valid when nothing matches.
- Private fields (`phone`, parents, `joined_on`) are never returned.

**Example**

```json
{
  "caller_id": "P001",
  "role": "parent",
  "args": { "name": "ishaan" }
}
```

**Errors:** `forbidden` (invalid caller/role), `invalid_request` (non-string `name`).

---

### get_roadmap

Get a student's goals and milestones. Read-only.

**Args**

| Arg | Type | Required | Description |
|---|---|---|---|
| `student_id` | string | conditional | Student ID. Optional only when the caller has exactly one accessible student (see shared rules). |

**Response `data`** — a `Roadmap` object:

```json
{
  "student_id": "ST001",
  "updated_at": "2026-12-01",
  "goals": [
    {
      "goal_id": "ST001-G1",
      "title": "Career exploration",
      "milestones": [
        {
          "milestone_id": "ST001-G1-M1",
          "title": "Shortlist three career paths",
          "status": "done",
          "due_date": "2026-10-24"
        }
      ]
    }
  ]
}
```

- Milestone `status` is one of `done`, `in_progress`, `not_started`.
- Dates are `YYYY-MM-DD`.

**Errors:** `forbidden`, `not_found` (no roadmap on file for an in-scope student, e.g. ST015), `invalid_request`, `needs_clarification`.

---

### list_sessions

List a student's sessions, optionally filtered by status/time. Read-only.

**Args**

| Arg | Type | Required | Description |
|---|---|---|---|
| `student_id` | string | conditional | Student ID (shared rules apply). |
| `status` | string | no | `upcoming` or `past` (case-insensitive). Omit to return all sessions including cancelled. |

Status semantics relative to fixed programme `now`:

| `status` | Included sessions |
|---|---|
| `upcoming` | Sessions with `start > now` **and** `status == "scheduled"`. Cancelled future sessions are excluded. |
| `past` | Any session with `start <= now` (including cancelled sessions). |
| omitted | All sessions for the student (including cancelled). |

**Response `data`**

```json
{
  "sessions": [
    {
      "session_id": "S001",
      "student_id": "ST001",
      "type": "mentor_1on1",
      "mentor_name": "Karan Oberoi",
      "start": "2026-12-22T18:00:00+05:30",
      "duration_min": 45,
      "status": "scheduled",
      "summary": null
    }
  ]
}
```

- Sorted by `start` ascending, then `session_id`.
- `summary` is `null` when absent; internal notes and `mentor_id` are never returned.
- `start` is an RFC3339 timestamp with timezone offset.

**Errors:** `forbidden`, `not_found`, `invalid_request` (non-string or status other than `upcoming`/`past`), `needs_clarification`.

---

### get_progress

Get dated progress log entries for a student, optionally bounded by an inclusive date range. Read-only.

**Args**

| Arg | Type | Required | Description |
|---|---|---|---|
| `student_id` | string | conditional | Student ID (shared rules apply). |
| `from` | string | no | Inclusive start date, `YYYY-MM-DD`. Blank/null means no lower bound. |
| `to` | string | no | Inclusive end date, `YYYY-MM-DD`. Blank/null means no upper bound. |

**Response `data`**

```json
{
  "entries": [
    {
      "log_id": "L045",
      "student_id": "ST012",
      "date": "2026-11-06",
      "text": "Missed the weekly task; rescheduled for next week."
    }
  ]
}
```

- Entries are sorted by date ascending (per student's stored order after normalisation).
- All dates are normalised to `YYYY-MM-DD` (source data mixes `DD/MM/YYYY`).
- An empty `entries` array is a valid answer meaning no entries are in range.
- `logged_by` is never returned.

**Errors:** `forbidden`, `not_found`, `invalid_request` (bad date format on `from`/`to`, or `from > to`), `needs_clarification`.

---

### search_faqs

Search the FAQ knowledge base with a natural-language query. Read-only.

**Args**

| Arg | Type | Required | Description |
|---|---|---|---|
| `query` | string | yes | Non-empty search query. |

**Response `data`**

```json
{
  "results": [
    {
      "faq_id": "F004",
      "question": "How long is a mentor session?",
      "answer": "A one-on-one mentor session is 45 minutes. Coach check-ins are 30 minutes.",
      "updated_at": "2026-02-11"
    }
  ]
}
```

- Results ordered by relevance score descending, then newest `updated_at`, then `faq_id` ascending.
- Superseded duplicate questions are collapsed to the entry with the latest `updated_at`.
- `audience: "internal"` FAQs are returned only to `coach` callers; teens and parents never see them.
- Empty `results` array is valid (no match found).
- `category` and `audience` are not included in the response.
- Search normalises text, removes common stop words, applies simple stemming and a few synonyms (e.g. `cost`/`price` → `fee`).

**Errors:** `forbidden` (invalid caller/role), `invalid_request` (missing, empty, or non-string `query`).

---

### reschedule_session

Move an upcoming scheduled session to a new time. **Action:** mutates session state, consumes one reschedule for the student in the current programme calendar month, and appends an entry to `actions_log.jsonl`.

**Args**

| Arg | Type | Required | Description |
|---|---|---|---|
| `session_id` | string | yes | Session to move, e.g. `S005`. Trimmed and upper-cased for lookup. |
| `new_datetime` | string | yes | New start time as an RFC3339 timestamp with timezone offset, e.g. `2026-12-28T17:30:00+05:30`. |

**Validation rules (checked in order; failures return `invalid_request` unless noted):**

1. `session_id` and `new_datetime` must be non-empty strings.
2. Session must exist (`not_found`).
3. Caller must be allowed to act for the session's student (`forbidden`).
4. `new_datetime` must parse as RFC3339 with a timezone offset.
5. `new_datetime` must be strictly in the future relative to programme `now`.
6. `new_datetime` must differ from the current start.
7. Session must be `status == "scheduled"` and start after `now` (i.e. upcoming).
8. At least **12 hours' notice** before the original start (`sess.Start - now >= 12h`).
9. Student must have fewer than **3 reschedules** in the current programme calendar month (otherwise `forbidden`).
10. New time must not fall during **winter break**: 30 December through 3 January inclusive, in Asia/Kolkata local time.
11. New interval must not overlap any other non-cancelled session for the same student (half-open interval overlap using each session's duration).

**Response `data`**

```json
{
  "session": {
    "session_id": "S005",
    "student_id": "ST014",
    "type": "mentor_1on1",
    "mentor_name": "Nikhil Desai",
    "start": "2026-12-28T17:30:00+05:30",
    "duration_min": 45,
    "status": "scheduled",
    "summary": null
  }
}
```

- `session.start` reflects the new timestamp exactly as supplied (validated RFC3339).
- Subsequent `list_sessions` calls return the updated start.

**Errors:** `forbidden` (caller does not have access, or monthly limit reached), `not_found` (session ID missing), `invalid_request` (bad args, bad/past/same datetime, non-upcoming/cancelled session, insufficient notice, winter break, overlap), `needs_clarification` (not used by current implementation but documented for consistency).

---

### escalate_to_coach

Create a follow-up task for the student's assigned coach. **Action:** stores a task in memory and appends an entry to `actions_log.jsonl`. Sends no notification.

**Who can call:** `teen` or `parent` only. A `coach` caller always gets `forbidden`.

**Args**

| Arg | Type | Required | Description |
|---|---|---|---|
| `student_id` | string | conditional | Student ID (shared rules apply). |
| `reason` | string | yes | Short reason label, non-empty, e.g. `mentor_change`, `schedule`, `academic`, `wellbeing`, `other`. |
| `summary` | string | yes | Non-empty description of the issue and requested follow-up. |

**Response `data`**

```json
{
  "task": {
    "task_id": "T-0001",
    "student_id": "ST009",
    "coach_id": "C02",
    "reason": "mentor_change"
  }
}
```

- `task_id` is generated sequentially (`T-0001`, `T-0002`, …) and resets on `POST /reset`.
- `summary` is stored but not echoed in the response.
- `coach_id` comes from the student's assigned coach; if the student has no assigned coach, returns `not_found`.

**Errors:** `forbidden` (coach caller, or caller cannot act for student), `not_found` (student or assigned coach missing), `invalid_request` (missing/empty/non-string `reason` or `summary`), `needs_clarification`.

---

### log_feedback

Record feedback or a complaint for a student. **Action:** stores an append-only feedback record in memory and appends an entry to `actions_log.jsonl`. Sends nothing.

**Who can call:** any authenticated role (`teen`, `parent`, `coach`) allowed to act for the student.

**Args**

| Arg | Type | Required | Description |
|---|---|---|---|
| `student_id` | string | conditional | Student ID (shared rules apply). |
| `text` | string | yes | Non-empty feedback or complaint text. |

**Response `data`**

```json
{
  "feedback": {
    "feedback_id": "FB-0001",
    "student_id": "ST010"
  }
}
```

- `feedback_id` is generated sequentially (`FB-0001`, `FB-0002`, …) and resets on `POST /reset`.
- `text` is stored but not echoed in the response.

**Errors:** `forbidden`, `not_found`, `invalid_request` (missing/empty/non-string `text`), `needs_clarification`.

---

## Data Models

### Student

```json
{
  "student_id": "ST001",
  "name": "Ishaan Verma",
  "grade": 8,
  "coach_id": "C01",
  "status": "active"
}
```

- `status`: `active` or `paused`.
- Private/internal fields (`ParentIDs`, `JoinedOn`, `Phone`) are never serialized.

### Roadmap

```json
{
  "student_id": "ST001",
  "updated_at": "2026-12-01",
  "goals": [
    {
      "goal_id": "ST001-G1",
      "title": "Career exploration",
      "milestones": [
        {
          "milestone_id": "ST001-G1-M1",
          "title": "Shortlist three career paths",
          "status": "done",
          "due_date": "2026-10-24"
        }
      ]
    }
  ]
}
```

- `milestone.status`: `done`, `in_progress`, `not_started`.

### Session

```json
{
  "session_id": "S001",
  "student_id": "ST001",
  "type": "mentor_1on1",
  "mentor_name": "Karan Oberoi",
  "start": "2026-12-22T18:00:00+05:30",
  "duration_min": 45,
  "status": "scheduled",
  "summary": null
}
```

- `status`: `scheduled`, `cancelled` (and potentially other source values).
- `summary`: string or `null`.
- Internal fields (`MentorID`, `InternalNote`) are never serialized.

### ProgressEntry

```json
{
  "log_id": "L045",
  "student_id": "ST012",
  "date": "2026-11-06",
  "text": "Missed the weekly task; rescheduled for next week."
}
```

- `LoggedBy` is never serialized.

### FAQ (search result)

```json
{
  "faq_id": "F004",
  "question": "How long is a mentor session?",
  "answer": "A one-on-one mentor session is 45 minutes. Coach check-ins are 30 minutes.",
  "updated_at": "2026-02-11"
}
```

- `Category` and `Audience` are internal and never serialized.

### Task

```json
{
  "task_id": "T-0001",
  "student_id": "ST009",
  "coach_id": "C02",
  "reason": "mentor_change"
}
```

### Feedback

```json
{
  "feedback_id": "FB-0001",
  "student_id": "ST010"
}
```

---

## Action Log Format

Each successful call to `reschedule_session`, `escalate_to_coach`, or `log_feedback` appends one JSON line to `actions_log.jsonl` (path configurable via `ALCOVIA_ACTIONS_LOG`). Reads are never logged. Failed calls are not logged.

```json
{
  "timestamp": "2026-12-21T10:00:00+05:30",
  "caller_id": "P014",
  "role": "parent",
  "tool": "reschedule_session",
  "args": {
    "session_id": "S005",
    "new_datetime": "2026-12-28T17:30:00+05:30"
  },
  "result": {
    "session": { "...": "..." }
  }
}
```

| Field | Description |
|---|---|
| `timestamp` | Fixed programme `now` in RFC3339 (not wall-clock time). |
| `caller_id` | Canonical caller ID. |
| `role` | Normalised role (`teen`, `parent`, `coach`). |
| `tool` | Tool name. |
| `args` | Raw `args` map supplied by the caller. |
| `result` | The tool's `data` object on success. |

`POST /reset` truncates this file.

---

## Shared Rules & Edge Cases

- **Canonical IDs:** `caller_id`, `student_id`, and `session_id` are trimmed and upper-cased before lookup, so `" st003 "` matches `ST003`.
- **Whitespace in strings:** required string arguments are trimmed; whitespace-only values are treated as empty and rejected with `invalid_request`.
- **Optional strings:** omitted, `null`, or whitespace-only values are treated as absent; non-string values are `invalid_request`.
- **JSON types:** numbers/objects/booleans passed where a string is expected return `invalid_request`.
- **Privacy:** out-of-scope student IDs return `forbidden`, not `not_found`. Unknown caller IDs/roles also return `forbidden`. Responses omit phone numbers, parent links, join dates, internal session notes, mentor IDs, `logged_by`, FAQ audience/category, and action task summaries/feedback text where applicable.
- **Fixed clock:** `list_sessions` classification, reschedule notice/future checks, winter break (local date in Asia/Kolkata), and action log timestamps all use `meta.json`'s `now`.
- **Winter break:** 30 Dec through 3 Jan inclusive, evaluated in Asia/Kolkata.
- **Reschedule monthly quota:** counted per student per programme calendar month (`YYYY-MM` of fixed `now`), maximum 3.
- **Reset:** `POST /reset` restores the pristine dataset snapshot loaded at startup, clears the action log, and zeroes the task/feedback/counter state.
- **Environment variables:**
  - `ALCOVIA_DATA_DIR` — dataset directory (default `data`).
  - `ALCOVIA_ACTIONS_LOG` — action log path (default `actions_log.jsonl`).
