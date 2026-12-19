package api

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"alcovia-tools/internal/store"
)

func newDispatcherWithLog(t *testing.T) (*Dispatcher, string) {
	t.Helper()
	logPath := filepath.Join(t.TempDir(), "actions_log.jsonl")
	st, err := store.New("../../data", logPath)
	if err != nil {
		t.Fatalf("store.New: %v", err)
	}
	return NewDispatcher(st), logPath
}

func readActions(t *testing.T, path string) []store.ActionLogEntry {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read action log: %v", err)
	}
	trimmed := strings.TrimSpace(string(b))
	if trimmed == "" {
		return nil
	}
	lines := strings.Split(trimmed, "\n")
	out := make([]store.ActionLogEntry, 0, len(lines))
	for _, line := range lines {
		var entry store.ActionLogEntry
		if err := json.Unmarshal([]byte(line), &entry); err != nil {
			t.Fatalf("decode action log line %q: %v", line, err)
		}
		out = append(out, entry)
	}
	return out
}

func TestEscalateToCoachCreatesAndLogsTask(t *testing.T) {
	d, logPath := newDispatcherWithLog(t)

	rec, env := dispatch(t, d, http.MethodPost, "/tools/escalate_to_coach",
		`{"caller_id":"P009","role":"parent","args":{"student_id":"ST009","reason":"mentor_change","summary":"Parent wants a different mentor."}}`)
	if rec.Code != http.StatusOK || !env.OK {
		t.Fatalf("status = %d, env = %+v", rec.Code, env)
	}
	var data struct {
		Task store.Task `json:"task"`
	}
	if err := json.Unmarshal(env.Data, &data); err != nil {
		t.Fatalf("decode task: %v", err)
	}
	if data.Task.ID != "T-0001" || data.Task.StudentID != "ST009" ||
		data.Task.CoachID != "C02" || data.Task.Reason != "mentor_change" {
		t.Errorf("task = %+v", data.Task)
	}

	entries := readActions(t, logPath)
	if len(entries) != 1 {
		t.Fatalf("action log entries = %d, want 1", len(entries))
	}
	if entries[0].Tool != "escalate_to_coach" || entries[0].CallerID != "P009" ||
		entries[0].Role != "parent" || entries[0].Timestamp != "2026-12-21T10:00:00+05:30" {
		t.Errorf("action log entry = %+v", entries[0])
	}
}

func TestEscalateToCoachRoleAndArgumentChecks(t *testing.T) {
	tests := []struct {
		name       string
		caller     string
		role       string
		args       string
		wantStatus int
		wantCode   string
	}{
		{
			"coach cannot escalate", "C02", "coach",
			`{"student_id":"ST009","reason":"wellbeing","summary":"Concern."}`,
			http.StatusForbidden, CodeForbidden,
		},
		{
			"out of scope parent", "P001", "parent",
			`{"student_id":"ST009","reason":"mentor_change","summary":"Concern."}`,
			http.StatusForbidden, CodeForbidden,
		},
		{
			"out of scope teen", "ST001", "teen",
			`{"student_id":"ST009","reason":"mentor_change","summary":"Concern."}`,
			http.StatusForbidden, CodeForbidden,
		},
		{
			"missing reason", "P009", "parent",
			`{"student_id":"ST009","summary":"Concern."}`,
			http.StatusBadRequest, CodeInvalidRequest,
		},
		{
			"empty summary", "P009", "parent",
			`{"student_id":"ST009","reason":"mentor_change","summary":"   "}`,
			http.StatusBadRequest, CodeInvalidRequest,
		},
		{
			"multi-child parent must clarify", "P004", "parent",
			`{"reason":"mentor_change","summary":"Concern."}`,
			http.StatusBadRequest, CodeNeedsClarification,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			d, logPath := newDispatcherWithLog(t)
			body := `{"caller_id":"` + tc.caller + `","role":"` + tc.role + `","args":` + tc.args + `}`
			rec, env := dispatch(t, d, http.MethodPost, "/tools/escalate_to_coach", body)
			if rec.Code != tc.wantStatus || env.OK {
				t.Fatalf("status = %d, env = %+v", rec.Code, env)
			}
			if env.Error.Code != tc.wantCode {
				t.Errorf("error.code = %q, want %q", env.Error.Code, tc.wantCode)
			}
			if entries := readActions(t, logPath); len(entries) != 0 {
				t.Errorf("failed action was logged: %+v", entries)
			}
		})
	}

	d := newTestDispatcher(t)
	rec, env := dispatch(t, d, http.MethodPost, "/tools/escalate_to_coach",
		`{"caller_id":"ST009","role":"teen","args":{"student_id":"ST009","reason":"wellbeing","summary":"Teen asked for help."}}`)
	if rec.Code != http.StatusOK || !env.OK {
		t.Fatalf("teen escalate: status = %d, env = %+v", rec.Code, env)
	}
}

func TestLogFeedbackRecordsAndLogsFeedback(t *testing.T) {
	d, logPath := newDispatcherWithLog(t)

	rec, env := dispatch(t, d, http.MethodPost, "/tools/log_feedback",
		`{"caller_id":"ST010","role":"teen","args":{"student_id":"ST010","text":"The last workshop was too fast."}}`)
	if rec.Code != http.StatusOK || !env.OK {
		t.Fatalf("status = %d, env = %+v", rec.Code, env)
	}
	var data struct {
		Feedback store.Feedback `json:"feedback"`
	}
	if err := json.Unmarshal(env.Data, &data); err != nil {
		t.Fatalf("decode feedback: %v", err)
	}
	if data.Feedback.ID != "FB-0001" || data.Feedback.StudentID != "ST010" {
		t.Errorf("feedback = %+v", data.Feedback)
	}
	body := string(env.Data)
	if strings.Contains(body, "workshop") || strings.Contains(body, `"text"`) {
		t.Errorf("response should not include stored text: %s", body)
	}

	entries := readActions(t, logPath)
	if len(entries) != 1 || entries[0].Tool != "log_feedback" || entries[0].CallerID != "ST010" {
		t.Errorf("action log = %+v", entries)
	}
}

func TestLogFeedbackAccessAndValidation(t *testing.T) {
	tests := []struct {
		name       string
		caller     string
		role       string
		args       string
		wantStatus int
		wantCode   string
	}{
		{
			"out of scope parent", "P001", "parent",
			`{"student_id":"ST010","text":"Concern."}`,
			http.StatusForbidden, CodeForbidden,
		},
		{
			"out of scope coach", "C01", "coach",
			`{"student_id":"ST010","text":"Concern."}`,
			http.StatusForbidden, CodeForbidden,
		},
		{
			"missing text", "ST010", "teen",
			`{"student_id":"ST010"}`,
			http.StatusBadRequest, CodeInvalidRequest,
		},
		{
			"blank text", "ST010", "teen",
			`{"student_id":"ST010","text":"   "}`,
			http.StatusBadRequest, CodeInvalidRequest,
		},
		{
			"multi-child parent must clarify", "P004", "parent",
			`{"text":"Concern."}`,
			http.StatusBadRequest, CodeNeedsClarification,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			d, logPath := newDispatcherWithLog(t)
			body := `{"caller_id":"` + tc.caller + `","role":"` + tc.role + `","args":` + tc.args + `}`
			rec, env := dispatch(t, d, http.MethodPost, "/tools/log_feedback", body)
			if rec.Code != tc.wantStatus || env.OK {
				t.Fatalf("status = %d, env = %+v", rec.Code, env)
			}
			if env.Error.Code != tc.wantCode {
				t.Errorf("error.code = %q, want %q", env.Error.Code, tc.wantCode)
			}
			if entries := readActions(t, logPath); len(entries) != 0 {
				t.Errorf("failed action was logged: %+v", entries)
			}
		})
	}

	d := newTestDispatcher(t)
	rec, env := dispatch(t, d, http.MethodPost, "/tools/log_feedback",
		`{"caller_id":"C01","role":"coach","args":{"student_id":"ST001","text":"Good progress."}}`)
	if rec.Code != http.StatusOK || !env.OK {
		t.Fatalf("coach feedback: status = %d, env = %+v", rec.Code, env)
	}
}

func TestRescheduleIsLogged(t *testing.T) {
	d, logPath := newDispatcherWithLog(t)

	rec, env := dispatch(t, d, http.MethodPost, "/tools/reschedule_session",
		`{"caller_id":"P014","role":"parent","args":{"session_id":"S005","new_datetime":"2026-12-28T17:30:00+05:30"}}`)
	if rec.Code != http.StatusOK || !env.OK {
		t.Fatalf("status = %d, env = %+v", rec.Code, env)
	}
	entries := readActions(t, logPath)
	if len(entries) != 1 || entries[0].Tool != "reschedule_session" || entries[0].CallerID != "P014" {
		t.Errorf("action log = %+v", entries)
	}
}
