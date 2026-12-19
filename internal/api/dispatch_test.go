package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"alcovia-tools/internal/store"
)

type envelope struct {
	OK    bool            `json:"ok"`
	Data  json.RawMessage `json:"data"`
	Error struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

func newTestDispatcher(t *testing.T) *Dispatcher {
	t.Helper()
	st, err := store.New("../../data", filepath.Join(t.TempDir(), "actions_log.jsonl"))
	if err != nil {
		t.Fatalf("store.New: %v", err)
	}
	return NewDispatcher(st)
}

func dispatch(t *testing.T, d *Dispatcher, method, path, body string) (*httptest.ResponseRecorder, envelope) {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	rec := httptest.NewRecorder()
	d.ServeHTTP(rec, req)

	var env envelope
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatalf("decode envelope from %q: %v", rec.Body.String(), err)
	}
	return rec, env
}

func studentsFrom(t *testing.T, env envelope) []store.Student {
	t.Helper()
	var data struct {
		Students []store.Student `json:"students"`
	}
	if err := json.Unmarshal(env.Data, &data); err != nil {
		t.Fatalf("decode students: %v", err)
	}
	return data.Students
}

func studentIDs(students []store.Student) []string {
	ids := make([]string, len(students))
	for i, s := range students {
		ids[i] = s.ID
	}
	return ids
}

func TestListStudentsScopeByRole(t *testing.T) {
	tests := []struct {
		name   string
		caller string
		role   string
		want   []string
	}{
		{"parent sees own children", "P001", "parent", []string{"ST001"}},
		{"teen sees only self", "ST004", "teen", []string{"ST004"}},
		{"coach sees assigned students", "C02", "coach", []string{"ST003", "ST006", "ST009", "ST011", "ST014"}},
		{"parent of two children", "P004", "parent", nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			d := newTestDispatcher(t)
			body := `{"caller_id":"` + tc.caller + `","role":"` + tc.role + `","args":{}}`
			rec, env := dispatch(t, d, http.MethodPost, "/tools/list_students", body)

			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
			}
			if !env.OK {
				t.Fatalf("ok = false, error = %+v", env.Error)
			}
			got := studentIDs(studentsFrom(t, env))
			if tc.want != nil && strings.Join(got, ",") != strings.Join(tc.want, ",") {
				t.Errorf("student ids = %v, want %v", got, tc.want)
			}
			if tc.want == nil && len(got) != 2 {
				t.Errorf("student ids = %v, want 2 children", got)
			}
			for i := 1; i < len(got); i++ {
				if got[i-1] > got[i] {
					t.Errorf("students not sorted by id: %v", got)
				}
			}
		})
	}
}

func TestListStudentsNameFilter(t *testing.T) {
	d := newTestDispatcher(t)

	_, env := dispatch(t, d, http.MethodPost, "/tools/list_students",
		`{"caller_id":"P001","role":"parent","args":{"name":"  ISHAAN "}}`)
	if got := studentIDs(studentsFrom(t, env)); len(got) != 1 || got[0] != "ST001" {
		t.Errorf("filtered ids = %v, want [ST001]", got)
	}

	_, env = dispatch(t, d, http.MethodPost, "/tools/list_students",
		`{"caller_id":"P001","role":"parent","args":{"name":"nobody"}}`)
	if got := studentsFrom(t, env); len(got) != 0 {
		t.Errorf("unexpected matches: %v", studentIDs(got))
	}
}

func TestCallerIDIsCanonicalised(t *testing.T) {
	d := newTestDispatcher(t)

	rec, env := dispatch(t, d, http.MethodPost, "/tools/list_students",
		`{"caller_id":" p001 ","role":"PARENT","args":{}}`)
	if rec.Code != http.StatusOK || !env.OK {
		t.Fatalf("status = %d, env = %+v", rec.Code, env)
	}
	if got := studentIDs(studentsFrom(t, env)); len(got) != 1 || got[0] != "ST001" {
		t.Errorf("ids = %v, want [ST001]", got)
	}
}

func TestDispatchRejections(t *testing.T) {
	tests := []struct {
		name       string
		method     string
		path       string
		body       string
		wantStatus int
		wantCode   string
	}{
		{
			name: "unknown tool", method: http.MethodPost, path: "/tools/not_a_tool",
			body: `{"caller_id":"P001","role":"parent"}`, wantStatus: http.StatusNotFound, wantCode: CodeNotFound,
		},
		{
			name: "empty tool name", method: http.MethodPost, path: "/tools/",
			body: `{"caller_id":"P001","role":"parent"}`, wantStatus: http.StatusNotFound, wantCode: CodeNotFound,
		},
		{
			name: "wrong method", method: http.MethodGet, path: "/tools/list_students",
			body: ``, wantStatus: http.StatusMethodNotAllowed, wantCode: CodeInvalidRequest,
		},
		{
			name: "malformed body", method: http.MethodPost, path: "/tools/list_students",
			body: `{`, wantStatus: http.StatusBadRequest, wantCode: CodeInvalidRequest,
		},
		{
			name: "empty body", method: http.MethodPost, path: "/tools/list_students",
			body: ``, wantStatus: http.StatusBadRequest, wantCode: CodeInvalidRequest,
		},
		{
			name: "missing caller", method: http.MethodPost, path: "/tools/list_students",
			body: `{"role":"parent"}`, wantStatus: http.StatusForbidden, wantCode: CodeForbidden,
		},
		{
			name: "unknown caller", method: http.MethodPost, path: "/tools/list_students",
			body: `{"caller_id":"P999","role":"parent"}`, wantStatus: http.StatusForbidden, wantCode: CodeForbidden,
		},
		{
			name: "invalid role", method: http.MethodPost, path: "/tools/list_students",
			body: `{"caller_id":"P001","role":"admin"}`, wantStatus: http.StatusForbidden, wantCode: CodeForbidden,
		},
		{
			name: "role does not match caller", method: http.MethodPost, path: "/tools/list_students",
			body: `{"caller_id":"ST001","role":"parent"}`, wantStatus: http.StatusForbidden, wantCode: CodeForbidden,
		},
		{
			name: "name has wrong type", method: http.MethodPost, path: "/tools/list_students",
			body: `{"caller_id":"P001","role":"parent","args":{"name":42}}`, wantStatus: http.StatusBadRequest, wantCode: CodeInvalidRequest,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			d := newTestDispatcher(t)
			rec, env := dispatch(t, d, tc.method, tc.path, tc.body)

			if rec.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d: %s", rec.Code, tc.wantStatus, rec.Body.String())
			}
			if env.OK {
				t.Error("ok = true, want false")
			}
			if env.Error.Code != tc.wantCode {
				t.Errorf("error.code = %q, want %q", env.Error.Code, tc.wantCode)
			}
			if env.Error.Message == "" {
				t.Error("error.message is empty")
			}
			if len(env.Data) != 0 && string(env.Data) != "null" {
				t.Errorf("error response carried data: %s", env.Data)
			}
		})
	}
}

func TestDispatchSetsAllowHeader(t *testing.T) {
	d := newTestDispatcher(t)
	rec, _ := dispatch(t, d, http.MethodGet, "/tools/list_students", "")
	if got := rec.Header().Get("Allow"); got != http.MethodPost {
		t.Errorf("Allow = %q, want POST", got)
	}
}

func TestListStudentsDoesNotLeakPrivateFields(t *testing.T) {
	d := newTestDispatcher(t)
	rec, _ := dispatch(t, d, http.MethodPost, "/tools/list_students",
		`{"caller_id":"P004","role":"parent","args":{}}`)

	body := rec.Body.String()
	for _, forbiddenField := range []string{"phone", "+91", "parent_ids", "joined_on", "ParentIDs", "Phone"} {
		if strings.Contains(body, forbiddenField) {
			t.Errorf("response leaks %q: %s", forbiddenField, body)
		}
	}
}
