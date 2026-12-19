package api

import "alcovia-tools/internal/store"

// hEscalateToCoach creates a follow-up task for the student's assigned coach.
// Only a parent or teen may escalate; a coach cannot create a task for
// themselves through this tool.
func hEscalateToCoach(st *store.Store) Handler {
	return func(a Actor, args map[string]any) (any, *ToolError) {
		if a.Role == RoleCoach {
			return nil, forbidden("only a parent or teen can escalate an issue to a coach")
		}

		student, terr := studentFor(st, a, args)
		if terr != nil {
			return nil, terr
		}
		reason, terr := requiredString(args, "reason")
		if terr != nil {
			return nil, terr
		}
		summary, terr := requiredString(args, "summary")
		if terr != nil {
			return nil, terr
		}
		if student.CoachID == "" {
			return nil, notFound("no coach is assigned to this student")
		}

		task := st.CreateTask(student.ID, student.CoachID, reason, summary)
		return map[string]any{"task": task}, nil
	}
}

// hLogFeedback records feedback or a complaint for a student the caller may
// act for. It stores an append-only record and sends nothing.
func hLogFeedback(st *store.Store) Handler {
	return func(a Actor, args map[string]any) (any, *ToolError) {
		student, terr := studentFor(st, a, args)
		if terr != nil {
			return nil, terr
		}
		text, terr := requiredString(args, "text")
		if terr != nil {
			return nil, terr
		}

		feedback := st.CreateFeedback(student.ID, text)
		return map[string]any{"feedback": feedback}, nil
	}
}
