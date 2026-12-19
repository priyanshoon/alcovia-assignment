package tests

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"alcovia-tools/internal/api"
	"alcovia-tools/internal/store"
	"alcovia-tools/internal/tools"
)

type testServer struct {
	*httptest.Server
	logPath string
}

type envelope struct {
	OK    bool            `json:"ok"`
	Data  json.RawMessage `json:"data"`
	Error *struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

func newServer(t *testing.T) *testServer {
	t.Helper()
	logPath := filepath.Join(t.TempDir(), "actions_log.jsonl")
	st, err := store.New("../data", logPath)
	if err != nil {
		t.Fatalf("store.New: %v", err)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "ok")
	})
	mux.HandleFunc("/tools", api.CatalogHandler(tools.NewRegistry()))
	mux.Handle("/tools/", api.NewDispatcher(st))
	mux.HandleFunc("/reset", api.ResetHandler(st))

	ts := httptest.NewServer(mux)
	t.Cleanup(ts.Close)
	return &testServer{Server: ts, logPath: logPath}
}

func (s *testServer) do(t *testing.T, method, path, body string) (*http.Response, []byte) {
	t.Helper()
	req, err := http.NewRequest(method, s.URL+path, strings.NewReader(body))
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, path, err)
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	return resp, b
}

func decodeEnvelope(t *testing.T, body []byte) envelope {
	t.Helper()
	var env envelope
	if err := json.Unmarshal(body, &env); err != nil {
		t.Fatalf("decode envelope %q: %v", body, err)
	}
	return env
}

func (s *testServer) tool(t *testing.T, name, body string) (int, envelope) {
	t.Helper()
	resp, b := s.do(t, http.MethodPost, "/tools/"+name, body)
	return resp.StatusCode, decodeEnvelope(t, b)
}

func expectOK(t *testing.T, s *testServer, tool, body string) json.RawMessage {
	t.Helper()
	status, env := s.tool(t, tool, body)
	if status != http.StatusOK || !env.OK {
		t.Fatalf("%s: status=%d env=%+v", tool, status, env)
	}
	return env.Data
}

func expectError(t *testing.T, s *testServer, tool, body string, wantStatus int, wantCode string) {
	t.Helper()
	status, env := s.tool(t, tool, body)
	if status != wantStatus || env.OK || env.Error == nil || env.Error.Code != wantCode {
		t.Fatalf("%s: status=%d env=%+v, want status=%d code=%s", tool, status, env, wantStatus, wantCode)
	}
}

func TestHealth(t *testing.T) {
	s := newServer(t)
	resp, body := s.do(t, http.MethodGet, "/health", "")
	if resp.StatusCode != http.StatusOK || string(body) != "ok" {
		t.Fatalf("status=%d body=%q", resp.StatusCode, body)
	}
	if ct := resp.Header.Get("Content-Type"); !strings.HasPrefix(ct, "text/plain") {
		t.Errorf("Content-Type=%q, want text/plain", ct)
	}
}

func TestToolsCatalog(t *testing.T) {
	s := newServer(t)
	resp, body := s.do(t, http.MethodGet, "/tools", "")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status=%d body=%s", resp.StatusCode, body)
	}
	var out struct {
		Tools []struct {
			Name        string         `json:"name"`
			Description string         `json:"description"`
			InputSchema map[string]any `json:"input_schema"`
		} `json:"tools"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		t.Fatalf("decode catalog: %v", err)
	}
	seen := map[string]bool{}
	for _, tool := range out.Tools {
		seen[tool.Name] = true
		if tool.Description == "" || tool.InputSchema["type"] != "object" {
			t.Errorf("incomplete catalog entry: %+v", tool)
		}
	}
	for _, name := range []string{
		"list_students", "get_roadmap", "list_sessions", "get_progress",
		"search_faqs", "reschedule_session", "escalate_to_coach", "log_feedback",
	} {
		if !seen[name] {
			t.Errorf("catalog missing %s", name)
		}
	}

	resp, body = s.do(t, http.MethodPost, "/tools", "")
	if resp.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("POST /tools: status=%d, want 405", resp.StatusCode)
	}
	if allow := resp.Header.Get("Allow"); allow != http.MethodGet {
		t.Errorf("Allow=%q, want GET", allow)
	}
	if env := decodeEnvelope(t, body); env.OK || env.Error == nil || env.Error.Code != "invalid_request" {
		t.Errorf("POST /tools: env=%+v", env)
	}
}

func TestReset(t *testing.T) {
	s := newServer(t)

	data := expectOK(t, s, "log_feedback",
		`{"caller_id":"ST010","role":"teen","args":{"text":"First feedback"}}`)
	if !strings.Contains(string(data), `"FB-0001"`) {
		t.Fatalf("unexpected feedback: %s", data)
	}

	resp, body := s.do(t, http.MethodPost, "/reset", "")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("reset status=%d body=%s", resp.StatusCode, body)
	}
	env := decodeEnvelope(t, body)
	if !env.OK || !strings.Contains(string(env.Data), `"reset":true`) {
		t.Fatalf("reset envelope=%+v data=%s", env, env.Data)
	}
	if b, err := os.ReadFile(s.logPath); err != nil || len(b) != 0 {
		t.Errorf("action log after reset: %q err=%v", b, err)
	}

	data = expectOK(t, s, "log_feedback",
		`{"caller_id":"ST010","role":"teen","args":{"text":"After reset"}}`)
	if !strings.Contains(string(data), `"FB-0001"`) {
		t.Fatalf("counter did not reset: %s", data)
	}

	resp, body = s.do(t, http.MethodGet, "/reset", "")
	if resp.StatusCode != http.StatusMethodNotAllowed || resp.Header.Get("Allow") != http.MethodPost {
		t.Fatalf("GET /reset: status=%d Allow=%q", resp.StatusCode, resp.Header.Get("Allow"))
	}
	if env := decodeEnvelope(t, body); env.Error == nil || env.Error.Code != "invalid_request" {
		t.Errorf("GET /reset: env=%+v", env)
	}
}

func TestListStudents(t *testing.T) {
	s := newServer(t)

	data := expectOK(t, s, "list_students", `{"caller_id":"P001","role":"parent","args":{}}`)
	var out struct {
		Students []struct {
			StudentID string `json:"student_id"`
			Name      string `json:"name"`
			Grade     int    `json:"grade"`
			CoachID   string `json:"coach_id"`
			Status    string `json:"status"`
		} `json:"students"`
	}
	if err := json.Unmarshal(data, &out); err != nil {
		t.Fatalf("decode students: %v", err)
	}
	if len(out.Students) != 1 || out.Students[0].StudentID != "ST001" ||
		out.Students[0].Name != "Ishaan Verma" || out.Students[0].CoachID != "C01" {
		t.Fatalf("students=%+v", out.Students)
	}
	if strings.Contains(string(data), "phone") || strings.Contains(string(data), "parent") {
		t.Errorf("private fields leaked: %s", data)
	}

	data = expectOK(t, s, "list_students", `{"caller_id":"P004","role":"parent","args":{"name":"sethi"}}`)
	if err := json.Unmarshal(data, &out); err != nil {
		t.Fatalf("decode students: %v", err)
	}
	if len(out.Students) != 2 || out.Students[0].StudentID != "ST005" || out.Students[1].StudentID != "ST006" {
		t.Errorf("filtered students=%+v", out.Students)
	}

	data = expectOK(t, s, "list_students", `{"caller_id":"P001","role":"parent","args":{"name":"  ISH "}}`)
	if err := json.Unmarshal(data, &out); err != nil || len(out.Students) != 1 {
		t.Errorf("case/whitespace filter: err=%v students=%+v", err, out.Students)
	}

	expectError(t, s, "list_students",
		`{"caller_id":"P999","role":"parent","args":{}}`, http.StatusForbidden, "forbidden")
	expectError(t, s, "list_students",
		`{"caller_id":"P001","role":"parent","args":{"name":123}}`, http.StatusBadRequest, "invalid_request")
}

func TestGetRoadmap(t *testing.T) {
	s := newServer(t)

	data := expectOK(t, s, "get_roadmap",
		`{"caller_id":"ST001","role":"teen","args":{"student_id":"st001"}}`)
	var out struct {
		StudentID string `json:"student_id"`
		UpdatedAt string `json:"updated_at"`
		Goals     []struct {
			GoalID string `json:"goal_id"`
		} `json:"goals"`
	}
	if err := json.Unmarshal(data, &out); err != nil {
		t.Fatalf("decode roadmap: %v", err)
	}
	if out.StudentID != "ST001" || out.UpdatedAt == "" || len(out.Goals) == 0 {
		t.Errorf("roadmap=%+v", out)
	}

	// A single-student caller may omit student_id.
	data = expectOK(t, s, "get_roadmap", `{"caller_id":"P001","role":"parent"}`)
	if !strings.Contains(string(data), `"student_id":"ST001"`) {
		t.Errorf("omitted student_id roadmap=%s", data)
	}

	expectError(t, s, "get_roadmap",
		`{"caller_id":"P015","role":"parent","args":{"student_id":"ST015"}}`, http.StatusNotFound, "not_found")
	expectError(t, s, "get_roadmap",
		`{"caller_id":"P001","role":"parent","args":{"student_id":"ST002"}}`, http.StatusForbidden, "forbidden")
	expectError(t, s, "get_roadmap",
		`{"caller_id":"P004","role":"parent","args":{}}`, http.StatusBadRequest, "needs_clarification")
}

func TestListSessions(t *testing.T) {
	s := newServer(t)

	type sessionsResp struct {
		Sessions []struct {
			SessionID string  `json:"session_id"`
			StudentID string  `json:"student_id"`
			Status    string  `json:"status"`
			Start     string  `json:"start"`
			Summary   *string `json:"summary"`
		} `json:"sessions"`
	}
	get := func(body string) sessionsResp {
		t.Helper()
		data := expectOK(t, s, "list_sessions", body)
		var out sessionsResp
		if err := json.Unmarshal(data, &out); err != nil {
			t.Fatalf("decode sessions: %v", err)
		}
		return out
	}

	all := get(`{"caller_id":"ST001","role":"teen","args":{}}`)
	if len(all.Sessions) != 5 {
		t.Errorf("ST001 all sessions=%d, want 5", len(all.Sessions))
	}
	upcoming := get(`{"caller_id":"ST001","role":"teen","args":{"status":"upcoming"}}`)
	if len(upcoming.Sessions) != 2 {
		t.Errorf("ST001 upcoming=%d, want 2", len(upcoming.Sessions))
	}
	past := get(`{"caller_id":"ST001","role":"teen","args":{"status":"past"}}`)
	if len(past.Sessions) != 3 {
		t.Errorf("ST001 past=%d, want 3", len(past.Sessions))
	}

	// Future cancelled session S009 is excluded from upcoming.
	st004Upcoming := get(`{"caller_id":"P005","role":"parent","args":{"student_id":"ST004","status":"upcoming"}}`)
	if len(st004Upcoming.Sessions) != 1 || st004Upcoming.Sessions[0].SessionID != "S028" {
		t.Errorf("ST004 upcoming=%+v", st004Upcoming.Sessions)
	}

	data := expectOK(t, s, "list_sessions", `{"caller_id":"ST001","role":"teen","args":{}}`)
	if strings.Contains(string(data), "internal_note") || strings.Contains(string(data), "mentor_id") {
		t.Errorf("private fields leaked: %s", data)
	}

	expectError(t, s, "list_sessions",
		`{"caller_id":"ST001","role":"teen","args":{"status":"future"}}`, http.StatusBadRequest, "invalid_request")
	expectError(t, s, "list_sessions",
		`{"caller_id":"ST001","role":"teen","args":{"status":5}}`, http.StatusBadRequest, "invalid_request")
}

func TestGetProgress(t *testing.T) {
	s := newServer(t)

	type progressResp struct {
		Entries []struct {
			LogID     string `json:"log_id"`
			StudentID string `json:"student_id"`
			Date      string `json:"date"`
			Text      string `json:"text"`
		} `json:"entries"`
	}
	get := func(body string) progressResp {
		t.Helper()
		data := expectOK(t, s, "get_progress", body)
		var out progressResp
		if err := json.Unmarshal(data, &out); err != nil {
			t.Fatalf("decode progress: %v", err)
		}
		return out
	}

	data := expectOK(t, s, "get_progress",
		`{"caller_id":"P002","role":"parent","args":{"student_id":"ST002"}}`)
	var all progressResp
	if err := json.Unmarshal(data, &all); err != nil {
		t.Fatalf("decode progress: %v", err)
	}
	if len(all.Entries) != 5 {
		t.Fatalf("ST002 entries=%d, want 5", len(all.Entries))
	}
	if all.Entries[0].Date != "2026-11-16" || all.Entries[4].Date != "2026-12-18" {
		t.Errorf("dates not normalised/sorted: %+v", all.Entries)
	}
	hasNormalisedDate := false
	for _, e := range all.Entries {
		if e.LogID == "L006" && e.Date == "2026-12-17" {
			hasNormalisedDate = true
		}
	}
	if !hasNormalisedDate {
		t.Errorf("L006 date was not normalised to 2026-12-17: %+v", all.Entries)
	}
	if strings.Contains(string(data), "logged_by") {
		t.Errorf("logged_by leaked: %s", data)
	}

	rangeOut := get(`{"caller_id":"P002","role":"parent","args":{"student_id":"ST002","from":"2026-12-01","to":"2026-12-17"}}`)
	if len(rangeOut.Entries) != 2 || rangeOut.Entries[0].LogID != "L005" || rangeOut.Entries[1].LogID != "L006" {
		t.Errorf("range entries=%+v", rangeOut.Entries)
	}

	empty := expectOK(t, s, "get_progress",
		`{"caller_id":"P002","role":"parent","args":{"student_id":"ST002","from":"2027-01-01"}}`)
	if !strings.Contains(string(empty), `"entries":[]`) {
		t.Errorf("empty range data=%s", empty)
	}

	expectError(t, s, "get_progress",
		`{"caller_id":"P002","role":"parent","args":{"student_id":"ST002","from":"2026-12-18","to":"2026-12-01"}}`,
		http.StatusBadRequest, "invalid_request")
	expectError(t, s, "get_progress",
		`{"caller_id":"P002","role":"parent","args":{"student_id":"ST002","from":"18-12-2026"}}`,
		http.StatusBadRequest, "invalid_request")
}

func TestSearchFAQs(t *testing.T) {
	s := newServer(t)

	type faqResp struct {
		Results []struct {
			FAQID     string `json:"faq_id"`
			Question  string `json:"question"`
			Answer    string `json:"answer"`
			UpdatedAt string `json:"updated_at"`
		} `json:"results"`
	}
	get := func(body string) (faqResp, string) {
		t.Helper()
		data := expectOK(t, s, "search_faqs", body)
		var out faqResp
		if err := json.Unmarshal(data, &out); err != nil {
			t.Fatalf("decode faqs: %v", err)
		}
		return out, string(data)
	}

	out, raw := get(`{"caller_id":"ST001","role":"teen","args":{"query":"how long is a mentor session"}}`)
	if len(out.Results) == 0 || out.Results[0].FAQID != "F004" {
		t.Errorf("mentor session results=%+v", out.Results)
	}
	if strings.Contains(raw, "category") || strings.Contains(raw, "audience") {
		t.Errorf("internal FAQ fields leaked: %s", raw)
	}

	out, _ = get(`{"caller_id":"ST001","role":"teen","args":{"query":"how do I reschedule a session"}}`)
	if len(out.Results) == 0 || out.Results[0].FAQID != "F017" {
		t.Errorf("duplicate FAQ should resolve to newest F017: %+v", out.Results)
	}
	for _, r := range out.Results {
		if r.FAQID == "F002" {
			t.Errorf("superseded FAQ F002 returned: %+v", out.Results)
		}
	}

	out, _ = get(`{"caller_id":"P001","role":"parent","args":{"query":"retention discount"}}`)
	for _, r := range out.Results {
		if r.FAQID == "F020" || r.FAQID == "F021" {
			t.Errorf("internal FAQ leaked to parent: %+v", out.Results)
		}
	}
	out, _ = get(`{"caller_id":"C01","role":"coach","args":{"query":"retention discount"}}`)
	foundInternal := false
	for _, r := range out.Results {
		if r.FAQID == "F020" {
			foundInternal = true
		}
	}
	if !foundInternal {
		t.Errorf("coach did not see internal FAQ F020: %+v", out.Results)
	}

	out, _ = get(`{"caller_id":"ST001","role":"teen","args":{"query":"quantum physics"}}`)
	if len(out.Results) != 0 {
		t.Errorf("no-match results=%+v", out.Results)
	}

	expectError(t, s, "search_faqs",
		`{"caller_id":"ST001","role":"teen","args":{"query":"   "}}`, http.StatusBadRequest, "invalid_request")
	expectError(t, s, "search_faqs",
		`{"caller_id":"ST001","role":"teen","args":{"query":42}}`, http.StatusBadRequest, "invalid_request")
}

func TestRescheduleSession(t *testing.T) {
	s := newServer(t)

	data := expectOK(t, s, "reschedule_session",
		`{"caller_id":"P014","role":"parent","args":{"session_id":"S005","new_datetime":"2026-12-28T17:30:00+05:30"}}`)
	var out struct {
		Session struct {
			SessionID string `json:"session_id"`
			StudentID string `json:"student_id"`
			Start     string `json:"start"`
			Status    string `json:"status"`
		} `json:"session"`
	}
	if err := json.Unmarshal(data, &out); err != nil {
		t.Fatalf("decode reschedule: %v", err)
	}
	if out.Session.SessionID != "S005" || out.Session.StudentID != "ST014" ||
		out.Session.Start != "2026-12-28T17:30:00+05:30" {
		t.Errorf("rescheduled session=%+v", out.Session)
	}

	// Change is visible to later list_sessions calls.
	sessions := expectOK(t, s, "list_sessions",
		`{"caller_id":"P014","role":"parent","args":{"status":"upcoming"}}`)
	if !strings.Contains(string(sessions), `"start":"2026-12-28T17:30:00+05:30"`) {
		t.Errorf("list_sessions missing new start: %s", sessions)
	}

	logBytes, err := os.ReadFile(s.logPath)
	if err != nil {
		t.Fatalf("read action log: %v", err)
	}
	if lines := strings.Split(strings.TrimSpace(string(logBytes)), "\n"); len(lines) != 1 ||
		!strings.Contains(lines[0], `"tool":"reschedule_session"`) ||
		!strings.Contains(lines[0], `"timestamp":"2026-12-21T10:00:00+05:30"`) {
		t.Errorf("action log=%s", logBytes)
	}

	expectError(t, s, "reschedule_session",
		`{"caller_id":"P014","role":"parent","args":{"session_id":"S005"}}`, http.StatusBadRequest, "invalid_request")
	expectError(t, s, "reschedule_session",
		`{"caller_id":"P014","role":"parent","args":{"session_id":"S999","new_datetime":"2026-12-28T17:30:00+05:30"}}`,
		http.StatusNotFound, "not_found")
	expectError(t, s, "reschedule_session",
		`{"caller_id":"P001","role":"parent","args":{"session_id":"S005","new_datetime":"2026-12-27T10:00:00+05:30"}}`,
		http.StatusForbidden, "forbidden")
	expectError(t, s, "reschedule_session",
		`{"caller_id":"P014","role":"parent","args":{"session_id":"S005","new_datetime":"2026-12-20T10:00:00+05:30"}}`,
		http.StatusBadRequest, "invalid_request")
	expectError(t, s, "reschedule_session",
		`{"caller_id":"P014","role":"parent","args":{"session_id":"S005","new_datetime":"2026-12-31T17:00:00+05:30"}}`,
		http.StatusBadRequest, "invalid_request")
	expectError(t, s, "reschedule_session",
		`{"caller_id":"P014","role":"parent","args":{"session_id":"S005","new_datetime":"2026-12-26T18:15:00+05:30"}}`,
		http.StatusBadRequest, "invalid_request")
	expectError(t, s, "reschedule_session",
		`{"caller_id":"P005","role":"parent","args":{"session_id":"S009","new_datetime":"2026-12-27T10:00:00+05:30"}}`,
		http.StatusBadRequest, "invalid_request")

	// Monthly quota is 3; the successful call above was the first.
	expectOK(t, s, "reschedule_session",
		`{"caller_id":"P014","role":"parent","args":{"session_id":"S005","new_datetime":"2026-12-27T10:00:00+05:30"}}`)
	expectOK(t, s, "reschedule_session",
		`{"caller_id":"P014","role":"parent","args":{"session_id":"S005","new_datetime":"2026-12-27T12:00:00+05:30"}}`)
	expectError(t, s, "reschedule_session",
		`{"caller_id":"P014","role":"parent","args":{"session_id":"S005","new_datetime":"2026-12-27T14:00:00+05:30"}}`,
		http.StatusForbidden, "forbidden")
}

func TestEscalateToCoach(t *testing.T) {
	s := newServer(t)

	data := expectOK(t, s, "escalate_to_coach",
		`{"caller_id":"P009","role":"parent","args":{"student_id":"ST009","reason":"mentor_change","summary":"Parent wants a different mentor."}}`)
	var out struct {
		Task struct {
			TaskID    string `json:"task_id"`
			StudentID string `json:"student_id"`
			CoachID   string `json:"coach_id"`
			Reason    string `json:"reason"`
		} `json:"task"`
	}
	if err := json.Unmarshal(data, &out); err != nil {
		t.Fatalf("decode task: %v", err)
	}
	if out.Task.TaskID != "T-0001" || out.Task.StudentID != "ST009" ||
		out.Task.CoachID != "C02" || out.Task.Reason != "mentor_change" {
		t.Errorf("task=%+v", out.Task)
	}
	if strings.Contains(string(data), "summary") || strings.Contains(string(data), "different mentor") {
		t.Errorf("summary should not be echoed: %s", data)
	}

	// Task IDs increment sequentially.
	data = expectOK(t, s, "escalate_to_coach",
		`{"caller_id":"ST009","role":"teen","args":{"reason":"wellbeing","summary":"Teen asked for help."}}`)
	if !strings.Contains(string(data), `"task_id":"T-0002"`) {
		t.Errorf("second task=%s", data)
	}

	expectError(t, s, "escalate_to_coach",
		`{"caller_id":"C02","role":"coach","args":{"student_id":"ST009","reason":"wellbeing","summary":"Concern."}}`,
		http.StatusForbidden, "forbidden")
	expectError(t, s, "escalate_to_coach",
		`{"caller_id":"P009","role":"parent","args":{"student_id":"ST009","summary":"Concern."}}`,
		http.StatusBadRequest, "invalid_request")
	expectError(t, s, "escalate_to_coach",
		`{"caller_id":"P009","role":"parent","args":{"student_id":"ST009","reason":"wellbeing","summary":"   "}}`,
		http.StatusBadRequest, "invalid_request")
	expectError(t, s, "escalate_to_coach",
		`{"caller_id":"P004","role":"parent","args":{"reason":"wellbeing","summary":"Concern."}}`,
		http.StatusBadRequest, "needs_clarification")
	expectError(t, s, "escalate_to_coach",
		`{"caller_id":"P001","role":"parent","args":{"student_id":"ST009","reason":"wellbeing","summary":"Concern."}}`,
		http.StatusForbidden, "forbidden")
}

func TestLogFeedback(t *testing.T) {
	s := newServer(t)

	data := expectOK(t, s, "log_feedback",
		`{"caller_id":"ST010","role":"teen","args":{"text":"The last workshop was too fast."}}`)
	var out struct {
		Feedback struct {
			FeedbackID string `json:"feedback_id"`
			StudentID  string `json:"student_id"`
		} `json:"feedback"`
	}
	if err := json.Unmarshal(data, &out); err != nil {
		t.Fatalf("decode feedback: %v", err)
	}
	if out.Feedback.FeedbackID != "FB-0001" || out.Feedback.StudentID != "ST010" {
		t.Errorf("feedback=%+v", out.Feedback)
	}
	if strings.Contains(string(data), "workshop") || strings.Contains(string(data), `"text"`) {
		t.Errorf("feedback text should not be echoed: %s", data)
	}

	data = expectOK(t, s, "log_feedback",
		`{"caller_id":"C01","role":"coach","args":{"student_id":"ST001","text":"Good progress."}}`)
	if !strings.Contains(string(data), `"feedback_id":"FB-0002"`) {
		t.Errorf("second feedback=%s", data)
	}

	expectError(t, s, "log_feedback",
		`{"caller_id":"P001","role":"parent","args":{"student_id":"ST010","text":"Concern."}}`,
		http.StatusForbidden, "forbidden")
	expectError(t, s, "log_feedback",
		`{"caller_id":"ST010","role":"teen","args":{"text":"   "}}`,
		http.StatusBadRequest, "invalid_request")
	expectError(t, s, "log_feedback",
		`{"caller_id":"P004","role":"parent","args":{"text":"Concern."}}`,
		http.StatusBadRequest, "needs_clarification")
}

func TestRoutingAndRequestErrors(t *testing.T) {
	s := newServer(t)

	expectError(t, s, "unknown_tool", `{}`, http.StatusNotFound, "not_found")

	resp, body := s.do(t, http.MethodGet, "/tools/list_students", "")
	if resp.StatusCode != http.StatusMethodNotAllowed || resp.Header.Get("Allow") != http.MethodPost {
		t.Fatalf("GET /tools/list_students: status=%d Allow=%q", resp.StatusCode, resp.Header.Get("Allow"))
	}
	if env := decodeEnvelope(t, body); env.Error == nil || env.Error.Code != "invalid_request" {
		t.Errorf("wrong method env=%+v", env)
	}

	resp, body = s.do(t, http.MethodPost, "/tools/list_students", `{bad json`)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("malformed body status=%d", resp.StatusCode)
	}
	if env := decodeEnvelope(t, body); env.Error == nil || env.Error.Code != "invalid_request" {
		t.Errorf("malformed body env=%+v", env)
	}

	expectError(t, s, "list_students",
		`{"caller_id":"NOPE","role":"parent","args":{}}`, http.StatusForbidden, "forbidden")
	expectError(t, s, "list_students",
		`{"caller_id":"ST001","role":"admin","args":{}}`, http.StatusForbidden, "forbidden")
	expectError(t, s, "list_students",
		`{"role":"parent","args":{}}`, http.StatusForbidden, "forbidden")
}
