package api

import (
	"strings"
	"time"

	"alcovia-tools/internal/store"
)

const (
	rescheduleNotice       = 12 * time.Hour
	maxReschedulesPerMonth = 3
)

// hListSessions lists a student's sessions, optionally filtered by time.
// "upcoming" means a scheduled session that starts after the programme's now;
// "past" means any session whose start is at or before now.
func hListSessions(st *store.Store) Handler {
	return func(a Actor, args map[string]any) (any, *ToolError) {
		student, terr := studentFor(st, a, args)
		if terr != nil {
			return nil, terr
		}

		status, terr := optionalString(args, "status")
		if terr != nil {
			return nil, terr
		}
		status = strings.ToLower(status)
		if status != "" && status != "upcoming" && status != "past" {
			return nil, invalid(`argument status must be "upcoming" or "past"`)
		}

		now := st.Now()
		sessions := st.SessionsForStudent(student.ID)
		out := make([]store.Session, 0, len(sessions))
		for _, sess := range sessions {
			switch status {
			case "upcoming":
				if sess.Start.After(now) && sess.Status == "scheduled" {
					out = append(out, sess)
				}
			case "past":
				if !sess.Start.After(now) {
					out = append(out, sess)
				}
			default:
				out = append(out, sess)
			}
		}
		return map[string]any{"sessions": out}, nil
	}
}

// hRescheduleSession moves an upcoming scheduled session after checking
// permission, notice, monthly limits, the winter break and overlapping
// sessions. The change is visible to later list_sessions calls.
func hRescheduleSession(st *store.Store) Handler {
	return func(a Actor, args map[string]any) (any, *ToolError) {
		sessionID, terr := requiredString(args, "session_id")
		if terr != nil {
			return nil, terr
		}
		newRaw, terr := requiredString(args, "new_datetime")
		if terr != nil {
			return nil, terr
		}

		sess, ok := st.Session(sessionID)
		if !ok {
			return nil, notFound("session not found")
		}
		if !a.CanActFor(sess.StudentID) {
			return nil, forbidden("you are not allowed to reschedule this session")
		}

		newStart, err := time.Parse(time.RFC3339, newRaw)
		if err != nil {
			return nil, invalid("new_datetime must be an RFC3339 timestamp with a timezone offset")
		}

		now := st.Now()
		if !newStart.After(now) {
			return nil, invalid("new_datetime must be in the future")
		}
		if newStart.Equal(sess.Start) {
			return nil, invalid("new_datetime is the same as the current start")
		}
		if sess.Status != "scheduled" || !sess.Start.After(now) {
			return nil, invalid("only upcoming scheduled sessions can be rescheduled")
		}
		if sess.Start.Sub(now) < rescheduleNotice {
			return nil, invalid("sessions need at least 12 hours' notice to reschedule")
		}
		if st.RescheduleCount(sess.StudentID) >= maxReschedulesPerMonth {
			return nil, forbidden("this student has reached the limit of 3 reschedules this month")
		}
		if isWinterBreak(newStart, st.Location()) {
			return nil, invalid("sessions cannot be scheduled during the winter break (30 December to 3 January)")
		}
		if overlapsOtherSession(st, sess, newStart) {
			return nil, invalid("new_datetime overlaps another session for this student")
		}

		updated, ok := st.RescheduleSession(sess.ID, newStart, newRaw)
		if !ok {
			return nil, notFound("session not found")
		}
		return map[string]any{"session": updated}, nil
	}
}

func isWinterBreak(t time.Time, loc *time.Location) bool {
	local := t.In(loc)
	switch local.Month() {
	case time.December:
		return local.Day() >= 30
	case time.January:
		return local.Day() <= 3
	}
	return false
}

func overlapsOtherSession(st *store.Store, target store.Session, newStart time.Time) bool {
	newEnd := newStart.Add(time.Duration(target.DurationMin) * time.Minute)
	for _, other := range st.SessionsForStudent(target.StudentID) {
		if other.ID == target.ID || other.Status == "cancelled" {
			continue
		}
		otherEnd := other.Start.Add(time.Duration(other.DurationMin) * time.Minute)
		if newStart.Before(otherEnd) && other.Start.Before(newEnd) {
			return true
		}
	}
	return false
}
