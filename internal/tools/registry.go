package tools

// Tool names are the exact values used in POST /tools/<tool_name>.
const (
	NameListStudents    = "list_students"
	NameGetRoadmap      = "get_roadmap"
	NameListSessions    = "list_sessions"
	NameGetProgress     = "get_progress"
	NameSearchFAQs      = "search_faqs"
	NameReschedule      = "reschedule_session"
	NameEscalateToCoach = "escalate_to_coach"
	NameLogFeedback     = "log_feedback"
)

type Schema map[string]any

type Definition struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	InputSchema Schema `json:"input_schema"`
}

type Registry struct {
	definitions []Definition
	byName      map[string]Definition
}

func NewRegistry() *Registry {
	defs := []Definition{
		listStudentsDefinition(),
		getRoadmapDefinition(),
		listSessionsDefinition(),
		getProgressDefinition(),
		searchFAQsDefinition(),
		rescheduleSessionDefinition(),
		escalateToCoachDefinition(),
		logFeedbackDefinition(),
	}

	r := &Registry{
		definitions: make([]Definition, 0, len(defs)),
		byName:      make(map[string]Definition, len(defs)),
	}
	for _, d := range defs {
		r.definitions = append(r.definitions, d)
		r.byName[d.Name] = d
	}
	return r
}

func (r *Registry) List() []Definition {
	out := make([]Definition, len(r.definitions))
	copy(out, r.definitions)
	return out
}

func (r *Registry) Get(name string) (Definition, bool) {
	d, ok := r.byName[name]
	return d, ok
}

func listStudentsDefinition() Definition {
	return Definition{
		Name: NameListStudents,
		Description: "List the students the authenticated caller is allowed to act for: " +
			"a teen sees only themselves, a parent sees their own children, and a coach sees " +
			"their assigned students. Use this first whenever you need a student_id or are " +
			"unsure which students are in scope. The optional name filter matches partially " +
			"and case-insensitively after trimming whitespace. Returns data.students sorted " +
			"by student_id, each with student_id, name, grade, coach_id and status (active or " +
			"paused). An empty list means no accessible student matched. Errors: forbidden if " +
			"the caller identity or role is invalid; invalid_request for malformed arguments.",
		InputSchema: objectSchema(map[string]Schema{
			"name": stringProp("Optional partial student name to filter by. Matching ignores case and surrounding whitespace."),
		}),
	}
}

func getRoadmapDefinition() Definition {
	return Definition{
		Name: NameGetRoadmap,
		Description: "Get a student's roadmap: goals and their milestones, including each " +
			"milestone's status (done, in_progress or not_started) and due date. Only call " +
			"this for a student the caller may act for. Returns data with student_id, " +
			"updated_at and goals. If the student exists but has no roadmap on file, returns " +
			"not_found — do not assume an empty roadmap. Errors: forbidden if caller is not " +
			"allowed to access the student; not_found if the student or roadmap is missing; " +
			"invalid_request for bad arguments; needs_clarification if student_id is omitted " +
			"and the caller can act for more than one student.",
		InputSchema: objectSchema(map[string]Schema{
			"student_id": studentIDProp(),
		}, "student_id"),
	}
}

func listSessionsDefinition() Definition {
	return Definition{
		Name: NameListSessions,
		Description: "List a student's sessions, sorted by start time earliest first. " +
			"Use status=upcoming for future scheduled sessions and status=past for sessions " +
			"whose start is at or before the programme's current time; omit status to list " +
			"all, including cancelled sessions. Cancelled future sessions are not upcoming. " +
			"Each session includes a family-safe summary (null when absent); internal notes " +
			"are never returned. Times are evaluated against the fixed programme time in " +
			"data/meta.json, not the system clock. Errors: forbidden if caller is not allowed " +
			"to access the student; not_found if the student does not exist; invalid_request " +
			"for bad arguments; needs_clarification if student_id is omitted and the caller " +
			"can act for more than one student.",
		InputSchema: objectSchema(map[string]Schema{
			"student_id": studentIDProp(),
			"status":     stringEnumProp("Optional time filter: upcoming or past. Omit to list all sessions.", "upcoming", "past"),
		}, "student_id"),
	}
}

func getProgressDefinition() Definition {
	return Definition{
		Name: NameGetProgress,
		Description: "Get dated progress entries for a student, optionally restricted to an " +
			"inclusive date range. Dates in arguments and responses are YYYY-MM-DD. Entries " +
			"are sorted by date earliest first and contain log_id, student_id, date and text. " +
			"An empty entries list is a real answer meaning no progress entries exist in that " +
			"range. Errors: forbidden if caller is not allowed to access the student; " +
			"not_found if the student does not exist; invalid_request for malformed or " +
			"reversed dates; needs_clarification if student_id is omitted and the caller can " +
			"act for more than one student.",
		InputSchema: objectSchema(map[string]Schema{
			"student_id": studentIDProp(),
			"from":       dateProp("Optional inclusive start date (YYYY-MM-DD)."),
			"to":         dateProp("Optional inclusive end date (YYYY-MM-DD)."),
		}, "student_id"),
	}
}

func searchFAQsDefinition() Definition {
	return Definition{
		Name: NameSearchFAQs,
		Description: "Search the Alcovia FAQ knowledge base using a natural-language query. " +
			"Use this for programme, policy and logistics questions; do not use it for a " +
			"student's private data. Results are ordered by relevance with the most current " +
			"answer first; superseded duplicate entries are suppressed. Each result has " +
			"faq_id, question, answer and updated_at. Internal-only entries are visible to " +
			"coaches but never to teens or parents. If results are empty, say the knowledge " +
			"base does not cover it rather than guessing. Errors: forbidden if caller identity " +
			"or role is invalid; invalid_request for a missing or empty query.",
		InputSchema: objectSchema(map[string]Schema{
			"query": stringProp("Non-empty natural-language search query."),
		}, "query"),
	}
}

func rescheduleSessionDefinition() Definition {
	return Definition{
		Name: NameReschedule,
		Description: "Move an upcoming scheduled session to a new date and time. This is a " +
			"real action: it changes the session for later calls and is recorded in " +
			"actions_log.jsonl. Caller must be allowed to act for the session's student. " +
			"new_datetime must be an RFC3339 timestamp with a timezone offset, in the future " +
			"and different from the current start. A session can be rescheduled only with at " +
			"least 12 hours' notice before its original start and at most 3 times per student " +
			"per calendar month. New times during the winter break (30 December to 3 January " +
			"inclusive) and times overlapping the student's other sessions are refused. On " +
			"success returns the updated session (same shape as list_sessions items). Errors: " +
			"forbidden if caller is not allowed, monthly limit exceeded, or action not " +
			"permitted; not_found if the session does not exist; invalid_request for bad " +
			"arguments, invalid/past/winter-break times, insufficient notice, or a session " +
			"that is not upcoming and scheduled; needs_clarification if the request is " +
			"ambiguous.",
		InputSchema: objectSchema(map[string]Schema{
			"session_id":   stringProp("The session to move, for example S005."),
			"new_datetime": stringProp("New start as an RFC3339 timestamp with timezone offset, for example 2026-12-28T17:30:00+05:30."),
		}, "session_id", "new_datetime"),
	}
}

func escalateToCoachDefinition() Definition {
	return Definition{
		Name: NameEscalateToCoach,
		Description: "Create a follow-up task for a student's assigned coach. Use this when " +
			"a parent or teen raises an issue that needs coach action, such as a mentor " +
			"change, scheduling trouble, academic concern or wellbeing matter. Provide a " +
			"short reason label and a clear, self-contained summary of what happened and " +
			"what is needed. This records the task and writes an action log entry; it sends " +
			"no message and does not guarantee immediate contact. On success returns task_id, " +
			"student_id, coach_id and reason. Errors: forbidden if caller is not a parent or " +
			"teen allowed to act for the student or is otherwise unauthorised; not_found if " +
			"the student does not exist; invalid_request for empty reason or summary; " +
			"needs_clarification if student_id is omitted and the caller can act for more " +
			"than one student.",
		InputSchema: objectSchema(map[string]Schema{
			"student_id": studentIDProp(),
			"reason":     stringProp("Short reason label, for example mentor_change, schedule, academic, wellbeing or other."),
			"summary":    stringProp("Clear, non-empty summary of the issue and the requested follow-up."),
		}, "student_id", "reason", "summary"),
	}
}

func logFeedbackDefinition() Definition {
	return Definition{
		Name: NameLogFeedback,
		Description: "Record feedback or a complaint about a student's experience, such as " +
			"a workshop that moved too fast or a concern about a session. Caller must be " +
			"allowed to act for the student (a teen for themselves, a parent for their child, " +
			"or an assigned coach). This stores an append-only record and writes an action " +
			"log entry; it sends nothing to anyone. Do not use this for FAQ questions or to " +
			"change a session. On success returns feedback_id and student_id. Errors: " +
			"forbidden if caller is not allowed to access the student; not_found if the " +
			"student does not exist; invalid_request for empty or malformed text; " +
			"needs_clarification if student_id is omitted and the caller can act for more " +
			"than one student.",
		InputSchema: objectSchema(map[string]Schema{
			"student_id": studentIDProp(),
			"text":       stringProp("Non-empty feedback or complaint text to record."),
		}, "student_id", "text"),
	}
}

func objectSchema(properties map[string]Schema, required ...string) Schema {
	schema := Schema{
		"type":                 "object",
		"properties":           properties,
		"additionalProperties": false,
	}
	if len(required) > 0 {
		schema["required"] = required
	}
	return schema
}

func stringProp(description string) Schema {
	return Schema{
		"type":        "string",
		"description": description,
	}
}

func stringEnumProp(description string, values ...string) Schema {
	return Schema{
		"type":        "string",
		"description": description,
		"enum":        values,
	}
}

func studentIDProp() Schema {
	return Schema{
		"type":        "string",
		"description": "The student's ID, for example ST012. The caller must be allowed to act for this student.",
	}
}

func dateProp(description string) Schema {
	return Schema{
		"type":        "string",
		"description": description,
		"format":      "date",
	}
}
