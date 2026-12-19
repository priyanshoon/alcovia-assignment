package store

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
	_ "time/tzdata"
)

var dataFiles = []string{
	"meta.json",
	"students.json",
	"parents.json",
	"coaches.json",
	"roadmaps.json",
	"sessions.json",
	"progress_logs.json",
	"faqs.json",
}

type state struct {
	meta              Meta
	students          []Student
	studentsByID      map[string]Student
	parentsByID       map[string]Parent
	coachesByID       map[string]Coach
	roadmaps          map[string]Roadmap
	sessions          []Session
	sessionIndex      map[string]int
	progressByStudent map[string][]ProgressEntry
	faqs              []FAQ
	tasks             []Task
	feedbacks         []Feedback
	nextTaskSeq       int
	nextFeedbackSeq   int
	rescheduleCounts  map[string]map[string]int
}

type Meta struct {
	Now      time.Time
	Timezone string
	Location *time.Location
}

type rawMeta struct {
	Now      string `json:"now"`
	Timezone string `json:"timezone"`
}

type rawStudent struct {
	ID        string   `json:"student_id"`
	Name      string   `json:"name"`
	Grade     int      `json:"grade"`
	CoachID   string   `json:"coach_id"`
	ParentIDs []string `json:"parent_ids"`
	Status    string   `json:"status"`
	JoinedOn  string   `json:"joined_on"`
	Phone     string   `json:"phone"`
}

type rawParent struct {
	ID         string   `json:"parent_id"`
	Name       string   `json:"name"`
	StudentIDs []string `json:"student_ids"`
	Phone      string   `json:"phone"`
	Email      string   `json:"email"`
}

type rawCoach struct {
	ID         string   `json:"coach_id"`
	Name       string   `json:"name"`
	StudentIDs []string `json:"student_ids"`
	Email      string   `json:"email"`
}

type rawSession struct {
	ID               string `json:"session_id"`
	StudentID        string `json:"student_id"`
	MentorID         string `json:"mentor_id"`
	MentorName       string `json:"mentor_name"`
	Type             string `json:"type"`
	Start            string `json:"start"`
	DurationMin      int    `json:"duration_min"`
	Status           string `json:"status"`
	InternalNote     string `json:"internal_note"`
	SummaryForFamily string `json:"summary_for_family"`
}

type rawProgressEntry struct {
	LogID     string `json:"log_id"`
	StudentID string `json:"student_id"`
	Date      string `json:"date"`
	Text      string `json:"text"`
	LoggedBy  string `json:"logged_by"`
}

type rawFAQ struct {
	ID        string `json:"faq_id"`
	Question  string `json:"question"`
	Answer    string `json:"answer"`
	Category  string `json:"category"`
	UpdatedAt string `json:"updated_at"`
	Audience  string `json:"audience"`
}

func loadRawFiles(dataDir string) (map[string][]byte, error) {
	files := make(map[string][]byte, len(dataFiles))
	for _, name := range dataFiles {
		path := filepath.Join(dataDir, name)
		b, err := os.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", path, err)
		}
		files[name] = b
	}
	return files, nil
}

func decodeFile(files map[string][]byte, name string, dst any) error {
	if err := json.Unmarshal(files[name], dst); err != nil {
		return fmt.Errorf("parse %s: %w", name, err)
	}
	return nil
}

func parseState(files map[string][]byte) (*state, error) {
	st := &state{
		studentsByID:      make(map[string]Student),
		parentsByID:       make(map[string]Parent),
		coachesByID:       make(map[string]Coach),
		roadmaps:          make(map[string]Roadmap),
		sessionIndex:      make(map[string]int),
		progressByStudent: make(map[string][]ProgressEntry),
		rescheduleCounts:  make(map[string]map[string]int),
	}

	if err := loadMeta(files, st); err != nil {
		return nil, err
	}
	if err := loadStudents(files, st); err != nil {
		return nil, err
	}
	if err := loadParents(files, st); err != nil {
		return nil, err
	}
	if err := loadCoaches(files, st); err != nil {
		return nil, err
	}
	if err := loadRoadmaps(files, st); err != nil {
		return nil, err
	}
	if err := loadSessions(files, st); err != nil {
		return nil, err
	}
	if err := loadProgress(files, st); err != nil {
		return nil, err
	}
	if err := loadFAQs(files, st); err != nil {
		return nil, err
	}
	return st, nil
}

func loadMeta(files map[string][]byte, st *state) error {
	var raw rawMeta
	if err := decodeFile(files, "meta.json", &raw); err != nil {
		return err
	}
	now, err := time.Parse(time.RFC3339, strings.TrimSpace(raw.Now))
	if err != nil {
		return fmt.Errorf("parse meta.json now: %w", err)
	}
	tz := strings.TrimSpace(raw.Timezone)
	loc, err := time.LoadLocation(tz)
	if err != nil {
		_, offset := now.Zone()
		loc = time.FixedZone(tz, offset)
	}
	st.meta = Meta{
		Now:      now.In(loc),
		Timezone: tz,
		Location: loc,
	}
	return nil
}

func loadStudents(files map[string][]byte, st *state) error {
	var raw []rawStudent
	if err := decodeFile(files, "students.json", &raw); err != nil {
		return err
	}
	for _, r := range raw {
		id := canonicalID(r.ID)
		if id == "" {
			return fmt.Errorf("students.json: empty student_id")
		}
		if _, exists := st.studentsByID[id]; exists {
			return fmt.Errorf("students.json: duplicate student_id %q", id)
		}
		parentIDs := make([]string, len(r.ParentIDs))
		for i, p := range r.ParentIDs {
			parentIDs[i] = canonicalID(p)
		}
		s := Student{
			ID:        id,
			Name:      r.Name,
			Grade:     r.Grade,
			CoachID:   canonicalID(r.CoachID),
			ParentIDs: parentIDs,
			Status:    strings.TrimSpace(r.Status),
			JoinedOn:  strings.TrimSpace(r.JoinedOn),
			Phone:     r.Phone,
		}
		st.students = append(st.students, s)
		st.studentsByID[id] = s
	}
	return nil
}

func loadParents(files map[string][]byte, st *state) error {
	var raw []rawParent
	if err := decodeFile(files, "parents.json", &raw); err != nil {
		return err
	}
	for _, r := range raw {
		id := canonicalID(r.ID)
		if id == "" {
			return fmt.Errorf("parents.json: empty parent_id")
		}
		if _, exists := st.parentsByID[id]; exists {
			return fmt.Errorf("parents.json: duplicate parent_id %q", id)
		}
		children := make([]string, len(r.StudentIDs))
		for i, sid := range r.StudentIDs {
			children[i] = canonicalID(sid)
		}
		st.parentsByID[id] = Parent{
			ID:         id,
			Name:       r.Name,
			StudentIDs: children,
			Phone:      r.Phone,
			Email:      r.Email,
		}
	}
	return nil
}

func loadCoaches(files map[string][]byte, st *state) error {
	var raw []rawCoach
	if err := decodeFile(files, "coaches.json", &raw); err != nil {
		return err
	}
	for _, r := range raw {
		id := canonicalID(r.ID)
		if id == "" {
			return fmt.Errorf("coaches.json: empty coach_id")
		}
		if _, exists := st.coachesByID[id]; exists {
			return fmt.Errorf("coaches.json: duplicate coach_id %q", id)
		}
		students := make([]string, len(r.StudentIDs))
		for i, sid := range r.StudentIDs {
			students[i] = canonicalID(sid)
		}
		st.coachesByID[id] = Coach{
			ID:         id,
			Name:       r.Name,
			StudentIDs: students,
			Email:      r.Email,
		}
	}
	return nil
}

func loadRoadmaps(files map[string][]byte, st *state) error {
	var raw []Roadmap
	if err := decodeFile(files, "roadmaps.json", &raw); err != nil {
		return err
	}
	for _, rm := range raw {
		rm.StudentID = canonicalID(rm.StudentID)
		if rm.StudentID == "" {
			return fmt.Errorf("roadmaps.json: empty student_id")
		}
		var err error
		if rm.UpdatedAt, err = normalizeDate(rm.UpdatedAt); err != nil {
			return fmt.Errorf("roadmaps.json: student %s updated_at: %w", rm.StudentID, err)
		}
		for gi := range rm.Goals {
			for mi := range rm.Goals[gi].Milestones {
				d := rm.Goals[gi].Milestones[mi].DueDate
				if rm.Goals[gi].Milestones[mi].DueDate, err = normalizeDate(d); err != nil {
					return fmt.Errorf("roadmaps.json: milestone %s due_date: %w", rm.Goals[gi].Milestones[mi].ID, err)
				}
			}
		}
		st.roadmaps[rm.StudentID] = rm
	}
	return nil
}

func loadSessions(files map[string][]byte, st *state) error {
	var raw []rawSession
	if err := decodeFile(files, "sessions.json", &raw); err != nil {
		return err
	}
	for _, r := range raw {
		id := strings.TrimSpace(r.ID)
		if id == "" {
			return fmt.Errorf("sessions.json: empty session_id")
		}
		// The source contains a duplicated session row. First occurrence wins.
		if _, exists := st.sessionIndex[id]; exists {
			continue
		}
		startRaw := strings.TrimSpace(r.Start)
		start, err := time.Parse(time.RFC3339, startRaw)
		if err != nil {
			return fmt.Errorf("sessions.json: session %s start %q: %w", id, r.Start, err)
		}
		var summary *string
		if r.SummaryForFamily != "" {
			s := r.SummaryForFamily
			summary = &s
		}
		session := Session{
			ID:           id,
			StudentID:    canonicalID(r.StudentID),
			MentorID:     strings.TrimSpace(r.MentorID),
			MentorName:   r.MentorName,
			Type:         r.Type,
			StartRaw:     startRaw,
			Start:        start,
			DurationMin:  r.DurationMin,
			Status:       strings.TrimSpace(r.Status),
			InternalNote: r.InternalNote,
			Summary:      summary,
		}
		st.sessionIndex[id] = len(st.sessions)
		st.sessions = append(st.sessions, session)
	}
	return nil
}

func loadProgress(files map[string][]byte, st *state) error {
	var raw []rawProgressEntry
	if err := decodeFile(files, "progress_logs.json", &raw); err != nil {
		return err
	}
	for _, r := range raw {
		date, err := normalizeDate(r.Date)
		if err != nil {
			return fmt.Errorf("progress_logs.json: log %s date %q: %w", r.LogID, r.Date, err)
		}
		studentID := canonicalID(r.StudentID)
		entry := ProgressEntry{
			LogID:     strings.TrimSpace(r.LogID),
			StudentID: studentID,
			Date:      date,
			Text:      r.Text,
			LoggedBy:  strings.TrimSpace(r.LoggedBy),
		}
		st.progressByStudent[studentID] = append(st.progressByStudent[studentID], entry)
	}
	for studentID := range st.progressByStudent {
		entries := st.progressByStudent[studentID]
		sort.Slice(entries, func(i, j int) bool {
			if entries[i].Date != entries[j].Date {
				return entries[i].Date < entries[j].Date
			}
			return entries[i].LogID < entries[j].LogID
		})
		st.progressByStudent[studentID] = entries
	}
	return nil
}

func loadFAQs(files map[string][]byte, st *state) error {
	var raw []rawFAQ
	if err := decodeFile(files, "faqs.json", &raw); err != nil {
		return err
	}
	for _, r := range raw {
		updatedAt, err := normalizeDate(r.UpdatedAt)
		if err != nil {
			return fmt.Errorf("faqs.json: FAQ %s updated_at %q: %w", r.ID, r.UpdatedAt, err)
		}
		st.faqs = append(st.faqs, FAQ{
			ID:        strings.TrimSpace(r.ID),
			Question:  r.Question,
			Answer:    r.Answer,
			Category:  strings.TrimSpace(r.Category),
			UpdatedAt: updatedAt,
			Audience:  strings.ToLower(strings.TrimSpace(r.Audience)),
		})
	}
	return nil
}

func canonicalID(id string) string {
	return strings.ToUpper(strings.TrimSpace(id))
}

// CanonicalID normalises an identifier from a request or data file so that
// lookups are case- and whitespace-insensitive. It is the single place the
// API should use to compare caller or student ids.
func CanonicalID(id string) string {
	return canonicalID(id)
}

// normalizeDate accepts YYYY-MM-DD and the DD/MM/YYYY values present in the
// progress export, returning YYYY-MM-DD. Day-first is the documented assumption.
func normalizeDate(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	for _, layout := range []string{"2006-01-02", "02/01/2006"} {
		if t, err := time.Parse(layout, s); err == nil {
			return t.Format("2006-01-02"), nil
		}
	}
	return "", fmt.Errorf("unsupported date %q", raw)
}
