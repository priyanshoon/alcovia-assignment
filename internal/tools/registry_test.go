package tools

import (
	"encoding/json"
	"testing"
)

func TestRegistryContainsAllToolsInOrder(t *testing.T) {
	r := NewRegistry()
	list := r.List()

	want := []string{
		NameListStudents,
		NameGetRoadmap,
		NameListSessions,
		NameGetProgress,
		NameSearchFAQs,
		NameReschedule,
		NameEscalateToCoach,
		NameLogFeedback,
	}
	if len(list) != len(want) {
		t.Fatalf("got %d tools, want %d", len(list), len(want))
	}
	for i, name := range want {
		if list[i].Name != name {
			t.Errorf("tool %d: got name %q, want %q", i, list[i].Name, name)
		}
		if _, ok := r.Get(name); !ok {
			t.Errorf("Get(%q) not found", name)
		}
	}
	if _, ok := r.Get("not_a_tool"); ok {
		t.Error("Get(not_a_tool) unexpectedly found")
	}
}

func TestRegistryDefinitionsAreWellFormed(t *testing.T) {
	r := NewRegistry()
	for _, def := range r.List() {
		t.Run(def.Name, func(t *testing.T) {
			if len(def.Description) < 80 {
				t.Errorf("description too short for a model reader (%d chars)", len(def.Description))
			}
			if def.InputSchema["type"] != "object" {
				t.Errorf("schema type = %v, want object", def.InputSchema["type"])
			}
			if def.InputSchema["additionalProperties"] != false {
				t.Error("schema should disallow additional properties")
			}

			props, ok := def.InputSchema["properties"].(map[string]Schema)
			if !ok {
				t.Fatalf("properties has type %T, want map[string]Schema", def.InputSchema["properties"])
			}
			if len(props) == 0 {
				t.Error("schema has no properties")
			}

			required, _ := def.InputSchema["required"].([]string)
			for _, field := range required {
				if _, exists := props[field]; !exists {
					t.Errorf("required field %q is not declared in properties", field)
				}
			}

			// Ensure every definition can actually be serialised for GET /tools.
			if _, err := json.Marshal(def); err != nil {
				t.Errorf("json.Marshal failed: %v", err)
			}
		})
	}
}

func TestRegistryRequiredArguments(t *testing.T) {
	r := NewRegistry()
	cases := []struct {
		tool     string
		required []string
	}{
		{NameListStudents, []string{}},
		{NameGetRoadmap, []string{"student_id"}},
		{NameListSessions, []string{"student_id"}},
		{NameGetProgress, []string{"student_id"}},
		{NameSearchFAQs, []string{"query"}},
		{NameReschedule, []string{"session_id", "new_datetime"}},
		{NameEscalateToCoach, []string{"student_id", "reason", "summary"}},
		{NameLogFeedback, []string{"student_id", "text"}},
	}

	for _, tc := range cases {
		t.Run(tc.tool, func(t *testing.T) {
			def, ok := r.Get(tc.tool)
			if !ok {
				t.Fatalf("tool %q not found", tc.tool)
			}
			got, _ := def.InputSchema["required"].([]string)
			if len(got) != len(tc.required) {
				t.Fatalf("required = %v, want %v", got, tc.required)
			}
			for i := range tc.required {
				if got[i] != tc.required[i] {
					t.Errorf("required[%d] = %q, want %q", i, got[i], tc.required[i])
				}
			}
		})
	}
}

func TestListSessionsStatusSchema(t *testing.T) {
	r := NewRegistry()
	def, _ := r.Get(NameListSessions)
	props := def.InputSchema["properties"].(map[string]Schema)
	status := props["status"]
	if status["type"] != "string" {
		t.Fatalf("status type = %v, want string", status["type"])
	}
	enum, ok := status["enum"].([]string)
	if !ok {
		t.Fatalf("status enum has type %T, want []string", status["enum"])
	}
	if len(enum) != 2 || enum[0] != "upcoming" || enum[1] != "past" {
		t.Errorf("status enum = %v, want [upcoming past]", enum)
	}
}

func TestListReturnsCopyOfSlice(t *testing.T) {
	r := NewRegistry()
	first := r.List()
	first[0].Name = "mutated"
	if second := r.List(); second[0].Name == "mutated" {
		t.Error("List returned a slice sharing backing storage with the registry")
	}
}
