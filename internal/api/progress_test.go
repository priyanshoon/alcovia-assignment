package api

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"alcovia-tools/internal/store"
)

func progressFrom(t *testing.T, env envelope) []store.ProgressEntry {
	t.Helper()
	var data struct {
		Entries []store.ProgressEntry `json:"entries"`
	}
	if err := json.Unmarshal(env.Data, &data); err != nil {
		t.Fatalf("decode progress: %v", err)
	}
	return data.Entries
}

func logIDs(entries []store.ProgressEntry) string {
	ids := make([]string, len(entries))
	for i, e := range entries {
		ids[i] = e.LogID
	}
	return strings.Join(ids, ",")
}

func TestGetProgressDateRanges(t *testing.T) {
	tests := []struct {
		name string
		args string
		want string
	}{
		{"inclusive range", `{"student_id":"ST012","from":"2026-11-01","to":"2026-12-21"}`, "L045,L046,L047,L048"},
		{"open start", `{"student_id":"ST012","from":"2026-12-01"}`, "L046,L047,L048"},
		{"open end", `{"student_id":"ST012","to":"2026-11-30"}`, "L045"},
		{"single day", `{"student_id":"ST012","from":"2026-12-10","to":"2026-12-10"}`, "L047"},
		{"no bounds", `{"student_id":"ST012"}`, "L045,L046,L047,L048"},
		{"student with no entries", `{"student_id":"ST015"}`, ""},
		{"normalized DD/MM/YYYY source dates", `{"student_id":"ST003"}`, "L010,L009,L011,L012"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			d := newTestDispatcher(t)
			caller, role := "P012", "parent"
			if strings.Contains(tc.args, "ST015") {
				caller = "P015"
			}
			if strings.Contains(tc.args, "ST003") {
				caller, role = "C02", "coach"
			}
			body := `{"caller_id":"` + caller + `","role":"` + role + `","args":` + tc.args + `}`
			rec, env := dispatch(t, d, http.MethodPost, "/tools/get_progress", body)
			if rec.Code != http.StatusOK || !env.OK {
				t.Fatalf("status = %d, env = %+v", rec.Code, env)
			}
			if got := logIDs(progressFrom(t, env)); got != tc.want {
				t.Errorf("log ids = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestGetProgressRejectsInvalidAccessAndArguments(t *testing.T) {
	tests := []struct {
		name       string
		caller     string
		role       string
		args       string
		wantStatus int
		wantCode   string
	}{
		{
			"parent cannot read another family", "P001", "parent",
			`{"student_id":"ST012"}`, http.StatusForbidden, CodeForbidden,
		},
		{
			"teen cannot read another student", "ST001", "teen",
			`{"student_id":"ST012"}`, http.StatusForbidden, CodeForbidden,
		},
		{
			"multi-child parent must clarify", "P004", "parent",
			`{}`, http.StatusBadRequest, CodeNeedsClarification,
		},
		{
			"malformed from", "P012", "parent",
			`{"student_id":"ST012","from":"01-12-2026"}`, http.StatusBadRequest, CodeInvalidRequest,
		},
		{
			"malformed to", "P012", "parent",
			`{"student_id":"ST012","to":"2026-13-01"}`, http.StatusBadRequest, CodeInvalidRequest,
		},
		{
			"reversed range", "P012", "parent",
			`{"student_id":"ST012","from":"2026-12-15","to":"2026-12-01"}`, http.StatusBadRequest, CodeInvalidRequest,
		},
		{
			"non-string from", "P012", "parent",
			`{"student_id":"ST012","from":123}`, http.StatusBadRequest, CodeInvalidRequest,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			d := newTestDispatcher(t)
			body := `{"caller_id":"` + tc.caller + `","role":"` + tc.role + `","args":` + tc.args + `}`
			rec, env := dispatch(t, d, http.MethodPost, "/tools/get_progress", body)
			if rec.Code != tc.wantStatus || env.OK {
				t.Fatalf("status = %d, env = %+v", rec.Code, env)
			}
			if env.Error.Code != tc.wantCode {
				t.Errorf("error.code = %q, want %q", env.Error.Code, tc.wantCode)
			}
		})
	}
}

func TestGetProgressDoesNotLeakLoggedBy(t *testing.T) {
	d := newTestDispatcher(t)
	_, env := dispatch(t, d, http.MethodPost, "/tools/get_progress",
		`{"caller_id":"P012","role":"parent","args":{"student_id":"ST012"}}`)
	if !env.OK {
		t.Fatalf("ok = false, error = %+v", env.Error)
	}
	body := string(env.Data)
	for _, forbidden := range []string{"logged_by", "C01", "C02", "C03"} {
		if strings.Contains(body, forbidden) {
			t.Errorf("response leaks %q: %s", forbidden, body)
		}
	}
}
