package api

import (
	"sort"
	"strings"
	"time"

	"alcovia-tools/internal/store"
)

// hListStudents lists the students the actor may act for, optionally filtered
// by a partial, case-insensitive name.
func hListStudents(st *store.Store) Handler {
	return func(a Actor, args map[string]any) (any, *ToolError) {
		nameFilter, terr := optionalString(args, "name")
		if terr != nil {
			return nil, terr
		}

		out := make([]store.Student, 0, len(a.StudentIDs))
		for _, id := range a.StudentIDs {
			s, ok := st.Student(id)
			if !ok {
				continue
			}
			if nameFilter != "" && !containsFold(s.Name, nameFilter) {
				continue
			}
			out = append(out, s)
		}
		sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })

		return map[string]any{"students": out}, nil
	}
}

// hGetRoadMap returns a student's goals and milestones. The caller must be
// allowed to act for the student; an out-of-scope student is forbidden rather
// than not_found so the response never reveals which student ids exist.
func hGetRoadMap(st *store.Store) Handler {
	return func(a Actor, args map[string]any) (any, *ToolError) {
		student, terr := studentFor(st, a, args)
		if terr != nil {
			return nil, terr
		}

		rm, ok := st.Roadmap(student.ID)
		if !ok {
			return nil, notFound("no roadmap is on file for this student")
		}
		return rm, nil
	}
}

// studentFor resolves the student_id argument, checks the actor may access that
// student, and confirms the student exists. Handlers that only need the id can
// call studentIDArg directly.
func studentFor(st *store.Store, a Actor, args map[string]any) (store.Student, *ToolError) {
	id, terr := studentIDArg(a, args)
	if terr != nil {
		return store.Student{}, terr
	}
	s, ok := st.Student(id)
	if !ok {
		return store.Student{}, notFound("student not found")
	}
	return s, nil
}

// studentIDArg reads the student_id argument and enforces that the actor may
// access that student. When student_id is omitted, an actor with exactly one
// accessible student is unambiguous and gets that student; an actor with more
// than one must be asked which student they mean.
func studentIDArg(a Actor, args map[string]any) (string, *ToolError) {
	raw, present := args["student_id"]
	if !present || raw == nil {
		switch len(a.StudentIDs) {
		case 0:
			return "", forbidden("you are not allowed to access any student")
		case 1:
			return a.StudentIDs[0], nil
		default:
			return "", clarify("student_id is required because you can act for more than one student")
		}
	}

	id, terr := requiredString(args, "student_id")
	if terr != nil {
		return "", terr
	}
	id = store.CanonicalID(id)
	if !a.CanActFor(id) {
		return "", forbidden("you are not allowed to access this student")
	}
	return id, nil
}

// dateArg reads an optional YYYY-MM-DD argument and returns it normalized.
// Absent or blank values mean "no bound" and return an empty string.
func dateArg(args map[string]any, key string) (string, *ToolError) {
	raw, terr := optionalString(args, key)
	if terr != nil {
		return "", terr
	}
	if raw == "" {
		return "", nil
	}
	t, err := time.Parse("2006-01-02", raw)
	if err != nil {
		return "", invalid("argument " + key + " must be a date in YYYY-MM-DD format")
	}
	return t.Format("2006-01-02"), nil
}

// requiredString reads a required, non-empty string argument.
func requiredString(args map[string]any, key string) (string, *ToolError) {
	raw, ok := args[key]
	if !ok || raw == nil {
		return "", invalid("argument " + key + " is required")
	}
	s, ok := raw.(string)
	if !ok {
		return "", invalid("argument " + key + " must be a string")
	}
	s = strings.TrimSpace(s)
	if s == "" {
		return "", invalid("argument " + key + " must not be empty")
	}
	return s, nil
}

// optionalString reads an optional string argument. An absent, null or
// whitespace-only value is treated as absent; a non-string value is invalid.
func optionalString(args map[string]any, key string) (string, *ToolError) {
	raw, ok := args[key]
	if !ok || raw == nil {
		return "", nil
	}
	s, ok := raw.(string)
	if !ok {
		return "", invalid("argument " + key + " must be a string")
	}
	return strings.TrimSpace(s), nil
}

// containsFold reports whether haystack contains needle, ignoring case and
// surrounding whitespace on either side.
func containsFold(haystack, needle string) bool {
	return strings.Contains(
		strings.ToLower(strings.TrimSpace(haystack)),
		strings.ToLower(strings.TrimSpace(needle)),
	)
}
