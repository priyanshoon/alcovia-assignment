package api

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"alcovia-tools/internal/store"
)

func faqsFrom(t *testing.T, env envelope) []store.FAQ {
	t.Helper()
	var data struct {
		Results []store.FAQ `json:"results"`
	}
	if err := json.Unmarshal(env.Data, &data); err != nil {
		t.Fatalf("decode faqs: %v", err)
	}
	return data.Results
}

func faqIDs(faqs []store.FAQ) []string {
	ids := make([]string, len(faqs))
	for i, f := range faqs {
		ids[i] = f.ID
	}
	return ids
}

func containsID(ids []string, want string) bool {
	for _, id := range ids {
		if id == want {
			return true
		}
	}
	return false
}

func TestSearchFAQsReturnsBestMatchFirst(t *testing.T) {
	tests := []struct {
		name    string
		caller  string
		role    string
		query   string
		wantTop string
	}{
		{"sample mentor session length", "ST004", "teen", "how long is a mentor session", "F004"},
		{"mentor session duration synonym", "ST004", "teen", "mentor session duration", "F004"},
		{"reschedule duplicate uses newest", "P001", "parent", "how do I reschedule a session", "F017"},
		{"refund duplicate uses newest", "P001", "parent", "what is the refund policy", "F018"},
		{"winter break", "P001", "parent", "is there a winter break", "F016"},
		{"sibling discount", "P001", "parent", "is there a sibling discount", "F015"},
		{"roadmap", "ST001", "teen", "what is a roadmap", "F012"},
		{"contact coach", "ST001", "teen", "how do I contact my coach", "F006"},
		{"change mentor", "ST001", "teen", "can I change my mentor", "F010"},
		{"data protection", "P001", "parent", "how is student data protected", "F019"},
		{"university applications", "ST001", "teen", "does Alcovia help with university applications", "F024"},
		{"internal only for coach", "C01", "coach", "what is the escalation SLA", "F021"},
		{"internal discount only for coach", "C01", "coach", "retention discount", "F020"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			d := newTestDispatcher(t)
			body := `{"caller_id":"` + tc.caller + `","role":"` + tc.role + `","args":{"query":"` + tc.query + `"}}`
			rec, env := dispatch(t, d, http.MethodPost, "/tools/search_faqs", body)
			if rec.Code != http.StatusOK || !env.OK {
				t.Fatalf("status = %d, env = %+v", rec.Code, env)
			}
			results := faqsFrom(t, env)
			if len(results) == 0 {
				t.Fatalf("no results for %q", tc.query)
			}
			if results[0].ID != tc.wantTop {
				t.Errorf("first result = %s (%q), want %s; all = %v",
					results[0].ID, results[0].Question, tc.wantTop, faqIDs(results))
			}
		})
	}
}

func TestSearchFAQsSuppressesSupersededDuplicates(t *testing.T) {
	d := newTestDispatcher(t)

	_, env := dispatch(t, d, http.MethodPost, "/tools/search_faqs",
		`{"caller_id":"ST001","role":"teen","args":{"query":"how do I reschedule a session"}}`)
	ids := faqIDs(faqsFrom(t, env))
	if !containsID(ids, "F017") || containsID(ids, "F002") {
		t.Errorf("reschedule results = %v, want F017 and not F002", ids)
	}

	_, env = dispatch(t, d, http.MethodPost, "/tools/search_faqs",
		`{"caller_id":"ST001","role":"teen","args":{"query":"refund policy"}}`)
	ids = faqIDs(faqsFrom(t, env))
	if !containsID(ids, "F018") || containsID(ids, "F003") {
		t.Errorf("refund results = %v, want F018 and not F003", ids)
	}
}

func TestSearchFAQsHidesInternalEntriesFromFamilies(t *testing.T) {
	for _, query := range []string{"retention discount", "escalation SLA", "internal coach discount"} {
		for _, tc := range []struct {
			caller, role string
		}{{"ST001", "teen"}, {"P001", "parent"}} {
			d := newTestDispatcher(t)
			body := `{"caller_id":"` + tc.caller + `","role":"` + tc.role + `","args":{"query":"` + query + `"}}`
			_, env := dispatch(t, d, http.MethodPost, "/tools/search_faqs", body)
			if !env.OK {
				t.Fatalf("query %q as %s: error %+v", query, tc.role, env.Error)
			}
			ids := faqIDs(faqsFrom(t, env))
			if containsID(ids, "F020") || containsID(ids, "F021") {
				t.Errorf("query %q as %s leaked internal FAQ: %v", query, tc.role, ids)
			}
		}
	}

	d := newTestDispatcher(t)
	_, env := dispatch(t, d, http.MethodPost, "/tools/search_faqs",
		`{"caller_id":"C01","role":"coach","args":{"query":"retention discount"}}`)
	if ids := faqIDs(faqsFrom(t, env)); !containsID(ids, "F020") {
		t.Errorf("coach results = %v, want F020", ids)
	}
}

func TestSearchFAQsNoMatchAndValidation(t *testing.T) {
	d := newTestDispatcher(t)

	rec, env := dispatch(t, d, http.MethodPost, "/tools/search_faqs",
		`{"caller_id":"ST001","role":"teen","args":{"query":"quantum physics"}}`)
	if rec.Code != http.StatusOK || !env.OK {
		t.Fatalf("status = %d, env = %+v", rec.Code, env)
	}
	body := string(env.Data)
	if !strings.Contains(body, `"results":[]`) {
		t.Errorf("no-match response = %s, want empty results array", body)
	}

	for _, body := range []string{
		`{"caller_id":"ST001","role":"teen","args":{}}`,
		`{"caller_id":"ST001","role":"teen","args":{"query":"   "}}`,
		`{"caller_id":"ST001","role":"teen","args":{"query":42}}`,
	} {
		rec, env := dispatch(t, d, http.MethodPost, "/tools/search_faqs", body)
		if rec.Code != http.StatusBadRequest || env.OK || env.Error.Code != CodeInvalidRequest {
			t.Errorf("body %s: status = %d, env = %+v", body, rec.Code, env)
		}
	}
}

func TestSearchFAQsDoesNotLeakInternalFields(t *testing.T) {
	d := newTestDispatcher(t)
	_, env := dispatch(t, d, http.MethodPost, "/tools/search_faqs",
		`{"caller_id":"C01","role":"coach","args":{"query":"escalation SLA"}}`)
	if !env.OK {
		t.Fatalf("ok = false, error = %+v", env.Error)
	}
	body := string(env.Data)
	for _, forbidden := range []string{`"category"`, `"audience"`, `"internal"`} {
		if strings.Contains(body, forbidden) {
			t.Errorf("response leaks %q: %s", forbidden, body)
		}
	}
}
