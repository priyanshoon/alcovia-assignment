package store

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"
)

// Store owns the current in-memory dataset, the pristine data snapshot used by
// Reset, and the actions log. All methods are safe for concurrent use.
type Store struct {
	mu          sync.RWMutex
	state       *state
	raw         map[string][]byte
	actionsPath string
}

// New loads the dataset from dataDir and starts with an empty action log.
func New(dataDir, actionsPath string) (*Store, error) {
	if dataDir == "" {
		dataDir = "data"
	}
	if actionsPath == "" {
		actionsPath = "actions_log.jsonl"
	}

	raw, err := loadRawFiles(dataDir)
	if err != nil {
		return nil, err
	}
	s, err := parseState(raw)
	if err != nil {
		return nil, err
	}

	st := &Store{
		state:       s,
		raw:         raw,
		actionsPath: actionsPath,
	}
	if err := st.truncateActionsLog(); err != nil {
		return nil, err
	}
	return st, nil
}

// Reset restores the original dataset loaded at startup and clears the action
// log, task/feedback counters and reschedule history.
func (s *Store) Reset() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	fresh, err := parseState(s.raw)
	if err != nil {
		return err
	}
	if err := s.truncateActionsLog(); err != nil {
		return err
	}
	s.state = fresh
	return nil
}

func (s *Store) truncateActionsLog() error {
	if dir := filepath.Dir(s.actionsPath); dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("create actions log directory: %w", err)
		}
	}
	f, err := os.OpenFile(s.actionsPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return fmt.Errorf("clear actions log: %w", err)
	}
	return f.Close()
}

// AppendAction appends one successful action as a JSON line.
func (s *Store) AppendAction(entry ActionLogEntry) error {
	line, err := json.Marshal(entry)
	if err != nil {
		return fmt.Errorf("marshal action log entry: %w", err)
	}
	line = append(line, '\n')

	s.mu.Lock()
	defer s.mu.Unlock()

	f, err := os.OpenFile(s.actionsPath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return fmt.Errorf("open actions log: %w", err)
	}
	if _, err := f.Write(line); err != nil {
		f.Close()
		return fmt.Errorf("write actions log: %w", err)
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("close actions log: %w", err)
	}
	return nil
}

func (s *Store) Now() time.Time {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.state.meta.Now
}

func (s *Store) Location() *time.Location {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.state.meta.Location
}

func (s *Store) Timezone() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.state.meta.Timezone
}

func (s *Store) Students() []Student {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]Student, len(s.state.students))
	for i, st := range s.state.students {
		out[i] = cloneStudent(st)
	}
	return out
}

func (s *Store) Student(id string) (Student, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	st, ok := s.state.studentsByID[canonicalID(id)]
	if !ok {
		return Student{}, false
	}
	return cloneStudent(st), true
}

func (s *Store) Parent(id string) (Parent, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	p, ok := s.state.parentsByID[canonicalID(id)]
	if !ok {
		return Parent{}, false
	}
	p.StudentIDs = append([]string(nil), p.StudentIDs...)
	return p, true
}

func (s *Store) Coach(id string) (Coach, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	c, ok := s.state.coachesByID[canonicalID(id)]
	if !ok {
		return Coach{}, false
	}
	c.StudentIDs = append([]string(nil), c.StudentIDs...)
	return c, true
}

func (s *Store) Roadmap(studentID string) (Roadmap, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	rm, ok := s.state.roadmaps[canonicalID(studentID)]
	if !ok {
		return Roadmap{}, false
	}
	return cloneRoadmap(rm), true
}

func (s *Store) Session(sessionID string) (Session, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	idx, ok := s.state.sessionIndex[canonicalID(sessionID)]
	if !ok {
		return Session{}, false
	}
	return cloneSession(s.state.sessions[idx]), true
}

func (s *Store) SessionsForStudent(studentID string) []Session {
	id := canonicalID(studentID)
	s.mu.RLock()
	defer s.mu.RUnlock()

	out := make([]Session, 0)
	for _, sess := range s.state.sessions {
		if sess.StudentID == id {
			out = append(out, cloneSession(sess))
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if !out[i].Start.Equal(out[j].Start) {
			return out[i].Start.Before(out[j].Start)
		}
		return out[i].ID < out[j].ID
	})
	return out
}

func (s *Store) ProgressForStudent(studentID string) []ProgressEntry {
	s.mu.RLock()
	defer s.mu.RUnlock()
	entries := s.state.progressByStudent[canonicalID(studentID)]
	out := make([]ProgressEntry, len(entries))
	copy(out, entries)
	return out
}

func (s *Store) FAQs() []FAQ {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]FAQ, len(s.state.faqs))
	copy(out, s.state.faqs)
	return out
}

func (s *Store) RescheduleCount(studentID string) int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	month := s.state.meta.Now.Format("2006-01")
	return s.state.rescheduleCounts[canonicalID(studentID)][month]
}

// RescheduleSession updates a session's start and records one reschedule for
// the current programme month. Callers are responsible for policy checks.
func (s *Store) RescheduleSession(sessionID string, newStart time.Time, newStartRaw string) (Session, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	idx, ok := s.state.sessionIndex[canonicalID(sessionID)]
	if !ok {
		return Session{}, false
	}
	sess := &s.state.sessions[idx]
	sess.Start = newStart
	sess.StartRaw = newStartRaw

	month := s.state.meta.Now.Format("2006-01")
	if s.state.rescheduleCounts[sess.StudentID] == nil {
		s.state.rescheduleCounts[sess.StudentID] = make(map[string]int)
	}
	s.state.rescheduleCounts[sess.StudentID][month]++

	return cloneSession(*sess), true
}

func (s *Store) CreateTask(studentID, coachID, reason, summary string) Task {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.state.nextTaskSeq++
	task := Task{
		ID:        fmt.Sprintf("T-%04d", s.state.nextTaskSeq),
		StudentID: canonicalID(studentID),
		CoachID:   canonicalID(coachID),
		Reason:    reason,
		Summary:   summary,
	}
	s.state.tasks = append(s.state.tasks, task)
	return task
}

func (s *Store) CreateFeedback(studentID, text string) Feedback {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.state.nextFeedbackSeq++
	fb := Feedback{
		ID:        fmt.Sprintf("FB-%04d", s.state.nextFeedbackSeq),
		StudentID: canonicalID(studentID),
		Text:      text,
	}
	s.state.feedbacks = append(s.state.feedbacks, fb)
	return fb
}

func cloneStudent(st Student) Student {
	st.ParentIDs = append([]string(nil), st.ParentIDs...)
	return st
}

func cloneRoadmap(rm Roadmap) Roadmap {
	goals := make([]Goal, len(rm.Goals))
	for i, g := range rm.Goals {
		milestones := make([]Milestone, len(g.Milestones))
		copy(milestones, g.Milestones)
		g.Milestones = milestones
		goals[i] = g
	}
	rm.Goals = goals
	return rm
}

func cloneSession(sess Session) Session {
	if sess.Summary != nil {
		v := *sess.Summary
		sess.Summary = &v
	}
	return sess
}
