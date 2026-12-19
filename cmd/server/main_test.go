package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"alcovia-tools/internal/store"
)

func newTestServer(t *testing.T) *http.Server {
	t.Helper()
	st, err := store.New("../../data", filepath.Join(t.TempDir(), "actions_log.jsonl"))
	if err != nil {
		t.Fatalf("store.New: %v", err)
	}
	return createServer(st)
}

func TestServerServesToolCatalogue(t *testing.T) {
	server := newTestServer(t)

	req := httptest.NewRequest(http.MethodGet, "/tools", nil)
	rec := httptest.NewRecorder()
	server.Handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}

	var resp struct {
		Tools []struct {
			Name        string         `json:"name"`
			Description string         `json:"description"`
			InputSchema map[string]any `json:"input_schema"`
		} `json:"tools"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&resp); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if len(resp.Tools) != 8 {
		t.Fatalf("got %d tools, want 8", len(resp.Tools))
	}
	for _, tool := range resp.Tools {
		if tool.Name == "" || tool.Description == "" || tool.InputSchema == nil {
			t.Errorf("incomplete tool definition: %+v", tool)
		}
	}
}

func TestServerDispatchesToolCall(t *testing.T) {
	server := newTestServer(t)

	body := `{"caller_id":"P001","role":"parent","args":{}}`
	req := httptest.NewRequest(http.MethodPost, "/tools/list_students", strings.NewReader(body))
	rec := httptest.NewRecorder()
	server.Handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d: %s", rec.Code, http.StatusOK, rec.Body.String())
	}

	var resp struct {
		OK   bool `json:"ok"`
		Data struct {
			Students []struct {
				ID string `json:"student_id"`
			} `json:"students"`
		} `json:"data"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&resp); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if !resp.OK {
		t.Error("ok = false, want true")
	}
	if len(resp.Data.Students) != 1 || resp.Data.Students[0].ID != "ST001" {
		t.Errorf("students = %+v, want [ST001]", resp.Data.Students)
	}
}

func TestServerResetsState(t *testing.T) {
	server := newTestServer(t)

	req := httptest.NewRequest(http.MethodPost, "/reset", nil)
	rec := httptest.NewRecorder()
	server.Handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d: %s", rec.Code, http.StatusOK, rec.Body.String())
	}
	var resp struct {
		OK bool `json:"ok"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&resp); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if !resp.OK {
		t.Error("ok = false, want true")
	}
}
