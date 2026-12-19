package api

import "alcovia-tools/internal/store"

// hGetProgress returns a student's dated progress entries, optionally limited
// to an inclusive YYYY-MM-DD range. An empty list is a valid answer.
func hGetProgress(st *store.Store) Handler {
	return func(a Actor, args map[string]any) (any, *ToolError) {
		student, terr := studentFor(st, a, args)
		if terr != nil {
			return nil, terr
		}

		from, terr := dateArg(args, "from")
		if terr != nil {
			return nil, terr
		}
		to, terr := dateArg(args, "to")
		if terr != nil {
			return nil, terr
		}
		if from != "" && to != "" && from > to {
			return nil, invalid("from must be on or before to")
		}

		entries := st.ProgressForStudent(student.ID)
		out := make([]store.ProgressEntry, 0, len(entries))
		for _, entry := range entries {
			if from != "" && entry.Date < from {
				continue
			}
			if to != "" && entry.Date > to {
				continue
			}
			out = append(out, entry)
		}
		return map[string]any{"entries": out}, nil
	}
}
