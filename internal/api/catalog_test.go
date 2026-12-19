package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"alcovia-tools/internal/tools"
)

func TestCatalogHandlerReturnsAllTools(t *testing.T) {
	handler := CatalogHandler(tools.NewRegistry())

	req := httptest.NewRequest(http.MethodGet, "/tools", nil)
	rec := httptest.NewRecorder()
	handler(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Errorf("Content-Type = %q, want application/json", ct)
	}

	var resp catalogResponse
	if err := json.NewDecoder(rec.Body).Decode(&resp); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if len(resp.Tools) != 8 {
		t.Fatalf("got %d tools, want 8", len(resp.Tools))
	}

	byName := make(map[string]tools.Definition, len(resp.Tools))
	for _, tool := range resp.Tools {
		byName[tool.Name] = tool
		if tool.Description == "" {
			t.Errorf("tool %q has no description", tool.Name)
		}
		if tool.InputSchema["type"] != "object" {
			t.Errorf("tool %q schema type = %v, want object", tool.Name, tool.InputSchema["type"])
		}
	}

	for _, name := range []string{
		tools.NameListStudents, tools.NameGetRoadmap, tools.NameListSessions, tools.NameGetProgress,
		tools.NameSearchFAQs, tools.NameReschedule, tools.NameEscalateToCoach, tools.NameLogFeedback,
	} {
		if _, ok := byName[name]; !ok {
			t.Errorf("catalogue missing tool %q", name)
		}
	}
}

func TestCatalogHandlerRejectsNonGET(t *testing.T) {
	handler := CatalogHandler(tools.NewRegistry())

	req := httptest.NewRequest(http.MethodPost, "/tools", nil)
	rec := httptest.NewRecorder()
	handler(rec, req)

	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusMethodNotAllowed)
	}
	if allow := rec.Header().Get("Allow"); allow != http.MethodGet {
		t.Errorf("Allow = %q, want GET", allow)
	}

	var resp struct {
		OK    bool `json:"ok"`
		Error struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&resp); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if resp.OK {
		t.Error("ok = true, want false")
	}
	if resp.Error.Code != "invalid_request" {
		t.Errorf("error.code = %q, want invalid_request", resp.Error.Code)
	}
	if resp.Error.Message == "" {
		t.Error("error.message is empty")
	}
}
