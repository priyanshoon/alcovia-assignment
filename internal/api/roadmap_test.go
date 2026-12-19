package api

import (
	"encoding/json"
	"net/http"
	"testing"
)

type roadmapData struct {
	StudentID string `json:"student_id"`
	UpdatedAt string `json:"updated_at"`
	Goals     []struct {
		GoalID     string `json:"goal_id"`
		Title      string `json:"title"`
		Milestones []struct {
			MilestoneID string `json:"milestone_id"`
			Title       string `json:"title"`
			Status      string `json:"status"`
			DueDate     string `json:"due_date"`
		} `json:"milestones"`
	} `json:"goals"`
}

func TestGetRoadmapAccessScope(t *testing.T) {
	tests := []struct {
		name       string
		caller     string
		role       string
		studentID  string
		wantStatus int
		wantCode   string
	}{
		{"teen reads own roadmap", "ST001", "teen", "ST001", http.StatusOK, ""},
		{"parent reads child's roadmap", "P001", "parent", "ST001", http.StatusOK, ""},
		{"coach reads assigned student's roadmap", "C01", "coach", "ST012", http.StatusOK, ""},
		{"parent cannot read another family", "P001", "parent", "ST002", http.StatusForbidden, CodeForbidden},
		{"teen cannot read another student", "ST004", "teen", "ST001", http.StatusForbidden, CodeForbidden},
		{"coach cannot read unassigned student", "C01", "coach", "ST003", http.StatusForbidden, CodeForbidden},
		{"unknown student is forbidden, not disclosed", "P001", "parent", "ST999", http.StatusForbidden, CodeForbidden},
		{"student without roadmap", "P015", "parent", "ST015", http.StatusNotFound, CodeNotFound},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			d := newTestDispatcher(t)
			body := `{"caller_id":"` + tc.caller + `","role":"` + tc.role +
				`","args":{"student_id":"` + tc.studentID + `"}}`
			rec, env := dispatch(t, d, http.MethodPost, "/tools/get_roadmap", body)

			if rec.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d: %s", rec.Code, tc.wantStatus, rec.Body.String())
			}
			if tc.wantCode == "" {
				if !env.OK {
					t.Fatalf("ok = false, error = %+v", env.Error)
				}
				return
			}
			if env.OK {
				t.Fatal("ok = true, want an error")
			}
			if env.Error.Code != tc.wantCode {
				t.Errorf("error.code = %q, want %q", env.Error.Code, tc.wantCode)
			}
			if env.Error.Message == "" {
				t.Error("error.message is empty")
			}
		})
	}
}

func TestGetRoadmapReturnsGoalsAndMilestones(t *testing.T) {
	d := newTestDispatcher(t)
	rec, env := dispatch(t, d, http.MethodPost, "/tools/get_roadmap",
		`{"caller_id":"ST001","role":"teen","args":{"student_id":"ST001"}}`)
	if rec.Code != http.StatusOK || !env.OK {
		t.Fatalf("status = %d, env = %+v", rec.Code, env)
	}

	var data roadmapData
	if err := json.Unmarshal(env.Data, &data); err != nil {
		t.Fatalf("decode roadmap: %v", err)
	}
	if data.StudentID != "ST001" {
		t.Errorf("student_id = %q, want ST001", data.StudentID)
	}
	if data.UpdatedAt != "2026-12-01" {
		t.Errorf("updated_at = %q, want 2026-12-01", data.UpdatedAt)
	}
	if len(data.Goals) != 2 {
		t.Fatalf("goals = %d, want 2", len(data.Goals))
	}
	if data.Goals[0].GoalID != "ST001-G1" || data.Goals[0].Title != "Career exploration" {
		t.Errorf("goal 0 = %+v", data.Goals[0])
	}
	if got := len(data.Goals[0].Milestones); got != 4 {
		t.Fatalf("goal 0 milestones = %d, want 4", got)
	}
	first := data.Goals[0].Milestones[0]
	if first.MilestoneID != "ST001-G1-M1" || first.Status != "done" || first.DueDate != "2026-10-24" {
		t.Errorf("first milestone = %+v", first)
	}
	if got := len(data.Goals[1].Milestones); got != 3 {
		t.Errorf("goal 1 milestones = %d, want 3", got)
	}
}

func TestGetRoadmapResolvesOrClarifiesStudent(t *testing.T) {
	tests := []struct {
		name       string
		caller     string
		role       string
		args       string
		wantStatus int
		wantCode   string
		wantID     string
	}{
		{"teen infers self", "ST004", "teen", `{}`, http.StatusOK, "", "ST004"},
		{"single-child parent infers child", "P001", "parent", `{}`, http.StatusOK, "", "ST001"},
		{"multi-child parent needs clarification", "P004", "parent", `{}`, http.StatusBadRequest, CodeNeedsClarification, ""},
		{"coach needs clarification", "C01", "coach", `{}`, http.StatusBadRequest, CodeNeedsClarification, ""},
		{"empty student_id is invalid", "P001", "parent", `{"student_id":"  "}`, http.StatusBadRequest, CodeInvalidRequest, ""},
		{"non-string student_id is invalid", "P001", "parent", `{"student_id":42}`, http.StatusBadRequest, CodeInvalidRequest, ""},
		{"student_id is canonicalised", "P001", "parent", `{"student_id":" st001 "}`, http.StatusOK, "", "ST001"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			d := newTestDispatcher(t)
			body := `{"caller_id":"` + tc.caller + `","role":"` + tc.role + `","args":` + tc.args + `}`
			rec, env := dispatch(t, d, http.MethodPost, "/tools/get_roadmap", body)

			if rec.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d: %s", rec.Code, tc.wantStatus, rec.Body.String())
			}
			if tc.wantCode != "" {
				if env.OK || env.Error.Code != tc.wantCode {
					t.Fatalf("env = %+v, want error code %q", env, tc.wantCode)
				}
				return
			}
			if !env.OK {
				t.Fatalf("ok = false, error = %+v", env.Error)
			}
			var data roadmapData
			if err := json.Unmarshal(env.Data, &data); err != nil {
				t.Fatalf("decode roadmap: %v", err)
			}
			if data.StudentID != tc.wantID {
				t.Errorf("student_id = %q, want %q", data.StudentID, tc.wantID)
			}
		})
	}
}
