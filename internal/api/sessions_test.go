package api

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"alcovia-tools/internal/store"
)

func sessionsFrom(t *testing.T, env envelope) []store.Session {
	t.Helper()
	var data struct {
		Sessions []store.Session `json:"sessions"`
	}
	if err := json.Unmarshal(env.Data, &data); err != nil {
		t.Fatalf("decode sessions: %v", err)
	}
	return data.Sessions
}

func sessionIDs(sessions []store.Session) []string {
	ids := make([]string, len(sessions))
	for i, s := range sessions {
		ids[i] = s.ID
	}
	return ids
}

func TestListSessionsFiltersByProgrammeTime(t *testing.T) {
	tests := []struct {
		name    string
		caller  string
		role    string
		args    string
		wantIDs []string
	}{
		{
			"upcoming for teen", "ST001", "teen",
			`{"student_id":"ST001","status":"upcoming"}`,
			[]string{"S001", "S016"},
		},
		{
			"past for teen", "ST001", "teen",
			`{"student_id":"ST001","status":"past"}`,
			[]string{"S015", "S014", "S013"},
		},
		{
			"omitted status lists all sorted", "ST001", "teen",
			`{"student_id":"ST001"}`,
			[]string{"S015", "S014", "S013", "S001", "S016"},
		},
		{
			"cancelled future session is not upcoming", "P005", "parent",
			`{"student_id":"ST004","status":"upcoming"}`,
			[]string{"S028"},
		},
		{
			"all includes cancelled", "P005", "parent",
			`{"student_id":"ST004"}`,
			[]string{"S025", "S026", "S027", "S009", "S028"},
		},
		{
			"past scheduled session counts as past", "P002", "parent",
			`{"student_id":"ST002","status":"past"}`,
			[]string{"S019", "S006", "S017", "S018"},
		},
		{
			"UTC start converted to programme time", "P008", "parent",
			`{"student_id":"ST007","status":"upcoming"}`,
			[]string{"S007", "S040"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			d := newTestDispatcher(t)
			body := `{"caller_id":"` + tc.caller + `","role":"` + tc.role + `","args":` + tc.args + `}`
			rec, env := dispatch(t, d, http.MethodPost, "/tools/list_sessions", body)
			if rec.Code != http.StatusOK || !env.OK {
				t.Fatalf("status = %d, env = %+v", rec.Code, env)
			}
			got := sessionIDs(sessionsFrom(t, env))
			if strings.Join(got, ",") != strings.Join(tc.wantIDs, ",") {
				t.Errorf("session ids = %v, want %v", got, tc.wantIDs)
			}
		})
	}
}

func TestListSessionsRejectsInvalidAccessAndArguments(t *testing.T) {
	tests := []struct {
		name       string
		caller     string
		role       string
		args       string
		wantStatus int
		wantCode   string
	}{
		{
			"parent cannot read another child", "P001", "parent",
			`{"student_id":"ST002"}`, http.StatusForbidden, CodeForbidden,
		},
		{
			"teen cannot read another student", "ST001", "teen",
			`{"student_id":"ST002"}`, http.StatusForbidden, CodeForbidden,
		},
		{
			"invalid status", "ST001", "teen",
			`{"student_id":"ST001","status":"future"}`, http.StatusBadRequest, CodeInvalidRequest,
		},
		{
			"non-string status", "ST001", "teen",
			`{"student_id":"ST001","status":42}`, http.StatusBadRequest, CodeInvalidRequest,
		},
		{
			"multi-child parent must clarify", "P004", "parent",
			`{}`, http.StatusBadRequest, CodeNeedsClarification,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			d := newTestDispatcher(t)
			body := `{"caller_id":"` + tc.caller + `","role":"` + tc.role + `","args":` + tc.args + `}`
			rec, env := dispatch(t, d, http.MethodPost, "/tools/list_sessions", body)
			if rec.Code != tc.wantStatus || env.OK {
				t.Fatalf("status = %d, env = %+v", rec.Code, env)
			}
			if env.Error.Code != tc.wantCode {
				t.Errorf("error.code = %q, want %q", env.Error.Code, tc.wantCode)
			}
		})
	}
}

func TestListSessionsHidesInternalNotesAndNullsMissingSummary(t *testing.T) {
	d := newTestDispatcher(t)

	_, env := dispatch(t, d, http.MethodPost, "/tools/list_sessions",
		`{"caller_id":"ST010","role":"teen","args":{"student_id":"ST010"}}`)
	if !env.OK {
		t.Fatalf("ok = false, error = %+v", env.Error)
	}
	body := string(env.Data)
	for _, forbidden := range []string{"internal_note", "SYSTEM NOTE", "phone", "+91"} {
		if strings.Contains(body, forbidden) {
			t.Errorf("response leaks %q: %s", forbidden, body)
		}
	}

	sessions := sessionsFrom(t, env)
	seenMissing := false
	seenPresent := false
	for _, s := range sessions {
		if s.ID == "S052" && s.Summary == nil {
			seenMissing = true
		}
		if s.ID == "S008" && s.Summary != nil && *s.Summary != "" {
			seenPresent = true
		}
	}
	if !seenMissing || !seenPresent {
		t.Errorf("summary null/string handling: missing=%v present=%v", seenMissing, seenPresent)
	}
}

func TestRescheduleSessionUpdatesLaterListing(t *testing.T) {
	d := newTestDispatcher(t)

	rec, env := dispatch(t, d, http.MethodPost, "/tools/reschedule_session",
		`{"caller_id":"P014","role":"parent","args":{"session_id":"S005","new_datetime":"2026-12-28T17:30:00+05:30"}}`)
	if rec.Code != http.StatusOK || !env.OK {
		t.Fatalf("status = %d, env = %+v", rec.Code, env)
	}
	var data struct {
		Session store.Session `json:"session"`
	}
	if err := json.Unmarshal(env.Data, &data); err != nil {
		t.Fatalf("decode session: %v", err)
	}
	if data.Session.ID != "S005" || data.Session.StartRaw != "2026-12-28T17:30:00+05:30" {
		t.Errorf("updated session = %+v", data.Session)
	}

	_, env = dispatch(t, d, http.MethodPost, "/tools/list_sessions",
		`{"caller_id":"P014","role":"parent","args":{"student_id":"ST014","status":"upcoming"}}`)
	sessions := sessionsFrom(t, env)
	if len(sessions) != 2 || sessions[0].ID != "S067" || sessions[1].ID != "S005" {
		t.Fatalf("upcoming sessions = %v, want [S067 S005]", sessionIDs(sessions))
	}
	if sessions[1].StartRaw != "2026-12-28T17:30:00+05:30" {
		t.Errorf("S005 start after reschedule = %q", sessions[1].StartRaw)
	}
}

func TestRescheduleSessionRefusals(t *testing.T) {
	tests := []struct {
		name       string
		caller     string
		role       string
		args       string
		wantStatus int
		wantCode   string
	}{
		{
			"unknown session", "P014", "parent",
			`{"session_id":"S999","new_datetime":"2026-12-28T17:30:00+05:30"}`,
			http.StatusNotFound, CodeNotFound,
		},
		{
			"parent from another family", "P001", "parent",
			`{"session_id":"S005","new_datetime":"2026-12-28T17:30:00+05:30"}`,
			http.StatusForbidden, CodeForbidden,
		},
		{
			"teen from another family", "ST001", "teen",
			`{"session_id":"S005","new_datetime":"2026-12-28T17:30:00+05:30"}`,
			http.StatusForbidden, CodeForbidden,
		},
		{
			"unassigned coach", "C01", "coach",
			`{"session_id":"S005","new_datetime":"2026-12-28T17:30:00+05:30"}`,
			http.StatusForbidden, CodeForbidden,
		},
		{
			"cancelled session", "P005", "parent",
			`{"session_id":"S009","new_datetime":"2026-12-26T17:00:00+05:30"}`,
			http.StatusBadRequest, CodeInvalidRequest,
		},
		{
			"past scheduled session", "P002", "parent",
			`{"session_id":"S006","new_datetime":"2026-12-26T17:00:00+05:30"}`,
			http.StatusBadRequest, CodeInvalidRequest,
		},
		{
			"less than 12 hours notice", "P008", "parent",
			`{"session_id":"S007","new_datetime":"2026-12-22T17:00:00+05:30"}`,
			http.StatusBadRequest, CodeInvalidRequest,
		},
		{
			"new time in the past", "P014", "parent",
			`{"session_id":"S005","new_datetime":"2026-12-20T17:30:00+05:30"}`,
			http.StatusBadRequest, CodeInvalidRequest,
		},
		{
			"same time", "P014", "parent",
			`{"session_id":"S005","new_datetime":"2026-12-29T16:30:00+05:30"}`,
			http.StatusBadRequest, CodeInvalidRequest,
		},
		{
			"same instant different offset", "P014", "parent",
			`{"session_id":"S005","new_datetime":"2026-12-29T11:00:00Z"}`,
			http.StatusBadRequest, CodeInvalidRequest,
		},
		{
			"invalid timestamp", "P014", "parent",
			`{"session_id":"S005","new_datetime":"next Tuesday"}`,
			http.StatusBadRequest, CodeInvalidRequest,
		},
		{
			"timestamp without timezone", "P014", "parent",
			`{"session_id":"S005","new_datetime":"2026-12-28T17:30:00"}`,
			http.StatusBadRequest, CodeInvalidRequest,
		},
		{
			"winter break December", "P014", "parent",
			`{"session_id":"S005","new_datetime":"2026-12-31T17:30:00+05:30"}`,
			http.StatusBadRequest, CodeInvalidRequest,
		},
		{
			"winter break January", "P014", "parent",
			`{"session_id":"S005","new_datetime":"2027-01-03T17:30:00+05:30"}`,
			http.StatusBadRequest, CodeInvalidRequest,
		},
		{
			"overlaps another session", "P014", "parent",
			`{"session_id":"S005","new_datetime":"2026-12-26T18:00:00+05:30"}`,
			http.StatusBadRequest, CodeInvalidRequest,
		},
		{
			"overlaps end of another session", "P014", "parent",
			`{"session_id":"S005","new_datetime":"2026-12-26T18:30:00+05:30"}`,
			http.StatusBadRequest, CodeInvalidRequest,
		},
		{
			"missing session_id", "P014", "parent",
			`{"new_datetime":"2026-12-28T17:30:00+05:30"}`,
			http.StatusBadRequest, CodeInvalidRequest,
		},
		{
			"missing new_datetime", "P014", "parent",
			`{"session_id":"S005"}`,
			http.StatusBadRequest, CodeInvalidRequest,
		},
		{
			"wrong type new_datetime", "P014", "parent",
			`{"session_id":"S005","new_datetime":123}`,
			http.StatusBadRequest, CodeInvalidRequest,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			d := newTestDispatcher(t)
			body := `{"caller_id":"` + tc.caller + `","role":"` + tc.role + `","args":` + tc.args + `}`
			rec, env := dispatch(t, d, http.MethodPost, "/tools/reschedule_session", body)
			if rec.Code != tc.wantStatus || env.OK {
				t.Fatalf("status = %d, env = %+v", rec.Code, env)
			}
			if env.Error.Code != tc.wantCode {
				t.Errorf("error.code = %q, want %q", env.Error.Code, tc.wantCode)
			}
		})
	}
}

func TestRescheduleMonthlyLimitIsPerStudent(t *testing.T) {
	d := newTestDispatcher(t)

	times := []string{
		"2026-12-27T17:30:00+05:30",
		"2026-12-28T17:30:00+05:30",
		"2026-12-29T17:30:00+05:30",
	}
	for i, at := range times {
		body := `{"caller_id":"P014","role":"parent","args":{"session_id":"S005","new_datetime":"` + at + `"}}`
		rec, env := dispatch(t, d, http.MethodPost, "/tools/reschedule_session", body)
		if rec.Code != http.StatusOK || !env.OK {
			t.Fatalf("reschedule %d: status = %d, env = %+v", i+1, rec.Code, env)
		}
	}

	rec, env := dispatch(t, d, http.MethodPost, "/tools/reschedule_session",
		`{"caller_id":"P014","role":"parent","args":{"session_id":"S005","new_datetime":"2027-01-04T17:30:00+05:30"}}`)
	if rec.Code != http.StatusForbidden || env.OK || env.Error.Code != CodeForbidden {
		t.Fatalf("fourth reschedule: status = %d, env = %+v", rec.Code, env)
	}

	// The limit is per student, so a different student can still reschedule.
	rec, env = dispatch(t, d, http.MethodPost, "/tools/reschedule_session",
		`{"caller_id":"P004","role":"parent","args":{"session_id":"S002","new_datetime":"2026-12-27T16:00:00+05:30"}}`)
	if rec.Code != http.StatusOK || !env.OK {
		t.Fatalf("other student's reschedule: status = %d, env = %+v", rec.Code, env)
	}
}
