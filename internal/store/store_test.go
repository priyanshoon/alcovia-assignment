package store

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const testDataDir = "../../data"

func newTestStore(t *testing.T) *Store {
	t.Helper()
	logPath := filepath.Join(t.TempDir(), "actions_log.jsonl")
	s, err := New(testDataDir, logPath)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return s
}

func TestNewLoadsAndNormalizesData(t *testing.T) {
	s := newTestStore(t)

	if got := s.Now().Format(time.RFC3339); got != "2026-12-21T10:00:00+05:30" {
		t.Errorf("Now = %q, want 2026-12-21T10:00:00+05:30", got)
	}
	if got := s.Timezone(); got != "Asia/Kolkata" {
		t.Errorf("Timezone = %q, want Asia/Kolkata", got)
	}
	if got := len(s.Students()); got != 15 {
		t.Fatalf("students = %d, want 15", got)
	}

	st011, ok := s.Student("ST011")
	if !ok {
		t.Fatal("ST011 not found")
	}
	if st011.Name != " aarav khanna" {
		t.Errorf("ST011 name = %q, want raw name preserved", st011.Name)
	}
	st013, ok := s.Student("ST013")
	if !ok || st013.Status != "paused" {
		t.Errorf("ST013 = %+v, want paused status", st013)
	}
	st008, ok := s.Student("ST008")
	if !ok || len(st008.ParentIDs) != 2 {
		t.Errorf("ST008 parents = %v, want two parents", st008.ParentIDs)
	}

	p4, ok := s.Parent("p004")
	if !ok || len(p4.StudentIDs) != 2 {
		t.Errorf("Parent P004 = %+v, want two children", p4)
	}
	c2, ok := s.Coach("C02")
	if !ok || len(c2.StudentIDs) != 5 {
		t.Errorf("Coach C02 = %+v, want five students", c2)
	}

	if _, ok := s.Roadmap("ST015"); ok {
		t.Error("ST015 should have no roadmap")
	}
	rm, ok := s.Roadmap("ST001")
	if !ok || rm.UpdatedAt != "2026-12-01" || len(rm.Goals) != 2 {
		t.Errorf("ST001 roadmap = %+v", rm)
	}
	if got := len(rm.Goals[0].Milestones); got != 4 {
		t.Errorf("ST001 goal 1 milestones = %d, want 4", got)
	}

	if got := len(s.FAQs()); got != 24 {
		t.Errorf("FAQs = %d, want 24", got)
	}
	for _, f := range s.FAQs() {
		if f.ID == "F020" && f.Audience != "internal" {
			t.Errorf("F020 audience = %q, want internal", f.Audience)
		}
	}
}

func TestSessionsAreDedupedParsedAndSorted(t *testing.T) {
	s := newTestStore(t)

	st012 := s.SessionsForStudent("ST012")
	if len(st012) != 4 {
		t.Fatalf("ST012 sessions = %d, want 4 after deduping S057", len(st012))
	}
	seenS057 := 0
	for _, sess := range st012 {
		if sess.ID == "S057" {
			seenS057++
		}
	}
	if seenS057 != 1 {
		t.Errorf("S057 occurrences = %d, want 1", seenS057)
	}
	for i := 1; i < len(st012); i++ {
		if st012[i].Start.Before(st012[i-1].Start) {
			t.Errorf("sessions not sorted at %d: %s before %s", i, st012[i].Start, st012[i-1].Start)
		}
	}

	s007, ok := s.Session("S007")
	if !ok {
		t.Fatal("S007 not found")
	}
	wantS007 := time.Date(2026, 12, 21, 11, 30, 0, 0, time.FixedZone("IST", 19800))
	if !s007.Start.Equal(wantS007) {
		t.Errorf("S007 start = %s, want %s", s007.Start, wantS007)
	}

	s006, ok := s.Session("S006")
	if !ok {
		t.Fatal("S006 not found")
	}
	if s006.Status != "scheduled" {
		t.Errorf("raw S006 status = %q, want scheduled", s006.Status)
	}
	if s006.Summary == nil || *s006.Summary != "Worked on talk structure." {
		t.Errorf("S006 summary = %v", s006.Summary)
	}
	if s006.InternalNote == "" {
		t.Error("S006 internal note was not loaded")
	}

	s009, ok := s.Session("S009")
	if !ok || s009.Status != "cancelled" {
		t.Errorf("S009 = %+v, want cancelled", s009)
	}
}

func TestProgressDatesAndIDsNormalized(t *testing.T) {
	s := newTestStore(t)

	st002 := s.ProgressForStudent("ST002")
	if len(st002) != 5 {
		t.Fatalf("ST002 progress = %d, want 5", len(st002))
	}
	wantDates := []string{
		"2026-11-16",
		"2026-11-22",
		"2026-12-07",
		"2026-12-17",
		"2026-12-18",
	}
	for i, want := range wantDates {
		if st002[i].Date != want {
			t.Errorf("ST002 entry %d date = %q, want %q", i, st002[i].Date, want)
		}
	}
	if st002[3].LogID != "L006" {
		t.Errorf("L006 normalized entry = %+v", st002[3])
	}

	st003 := s.ProgressForStudent("ST003")
	foundL010 := false
	for _, e := range st003 {
		if e.LogID == "L010" {
			foundL010 = true
			if e.StudentID != "ST003" || e.Date != "2026-11-02" {
				t.Errorf("L010 = %+v, want ST003 and 2026-11-02", e)
			}
		}
	}
	if !foundL010 {
		t.Error("L010 missing from ST003 progress")
	}

	total := 0
	for _, st := range s.Students() {
		total += len(s.ProgressForStudent(st.ID))
	}
	if total != 57 {
		t.Errorf("total progress entries = %d, want 57", total)
	}
}

func TestRescheduleMutatesAndResetRestores(t *testing.T) {
	s := newTestStore(t)

	original, ok := s.Session("S005")
	if !ok {
		t.Fatal("S005 not found")
	}
	newStart, err := time.Parse(time.RFC3339, "2026-12-28T17:30:00+05:30")
	if err != nil {
		t.Fatal(err)
	}

	updated, ok := s.RescheduleSession("S005", newStart, "2026-12-28T17:30:00+05:30")
	if !ok {
		t.Fatal("RescheduleSession returned not found")
	}
	if updated.StartRaw != "2026-12-28T17:30:00+05:30" {
		t.Errorf("updated start = %q", updated.StartRaw)
	}
	again, _ := s.Session("S005")
	if again.StartRaw != updated.StartRaw {
		t.Errorf("session lookup start = %q, want %q", again.StartRaw, updated.StartRaw)
	}
	if got := s.RescheduleCount("ST014"); got != 1 {
		t.Errorf("reschedule count = %d, want 1", got)
	}

	if got := s.CreateTask("ST014", "C02", "test", "summary").ID; got != "T-0001" {
		t.Errorf("task id = %q, want T-0001", got)
	}
	if got := s.CreateFeedback("ST014", "text").ID; got != "FB-0001" {
		t.Errorf("feedback id = %q, want FB-0001", got)
	}

	if err := s.Reset(); err != nil {
		t.Fatalf("Reset: %v", err)
	}
	restored, ok := s.Session("S005")
	if !ok {
		t.Fatal("S005 missing after reset")
	}
	if restored.StartRaw != original.StartRaw || !restored.Start.Equal(original.Start) {
		t.Errorf("S005 after reset = %+v, want original %+v", restored, original)
	}
	if got := s.RescheduleCount("ST014"); got != 0 {
		t.Errorf("reschedule count after reset = %d, want 0", got)
	}
	if got := s.CreateTask("ST014", "C02", "test", "summary").ID; got != "T-0001" {
		t.Errorf("task id after reset = %q, want T-0001", got)
	}
	if got := s.CreateFeedback("ST014", "text").ID; got != "FB-0001" {
		t.Errorf("feedback id after reset = %q, want FB-0001", got)
	}
}

func TestActionLogAppendsAndClearsOnReset(t *testing.T) {
	logPath := filepath.Join(t.TempDir(), "actions_log.jsonl")
	if err := os.WriteFile(logPath, []byte("stale\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	s, err := New(testDataDir, logPath)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if b, err := os.ReadFile(logPath); err != nil || len(b) != 0 {
		t.Fatalf("log after New = %q, err %v; want empty", b, err)
	}

	entry := ActionLogEntry{
		Timestamp: s.Now().Format(time.RFC3339),
		CallerID:  "P014",
		Role:      "parent",
		Tool:      "reschedule_session",
		Args:      map[string]any{"session_id": "S005"},
		Result:    map[string]any{"session": map[string]any{"session_id": "S005"}},
	}
	if err := s.AppendAction(entry); err != nil {
		t.Fatalf("AppendAction: %v", err)
	}

	b, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(b)), "\n")
	if len(lines) != 1 {
		t.Fatalf("log lines = %d, want 1", len(lines))
	}
	var decoded ActionLogEntry
	if err := json.Unmarshal([]byte(lines[0]), &decoded); err != nil {
		t.Fatalf("decode log line: %v", err)
	}
	if decoded.CallerID != "P014" || decoded.Tool != "reschedule_session" {
		t.Errorf("decoded log entry = %+v", decoded)
	}

	if err := s.Reset(); err != nil {
		t.Fatalf("Reset: %v", err)
	}
	if b, err := os.ReadFile(logPath); err != nil || len(b) != 0 {
		t.Fatalf("log after Reset = %q, err %v; want empty", b, err)
	}
	if err := s.AppendAction(entry); err != nil {
		t.Fatalf("AppendAction after reset: %v", err)
	}
	b, _ = os.ReadFile(logPath)
	if got := len(strings.Split(strings.TrimSpace(string(b)), "\n")); got != 1 {
		t.Errorf("log lines after reset append = %d, want 1", got)
	}
}

func TestSensitiveFieldsAreNotSerialized(t *testing.T) {
	s := newTestStore(t)

	student, _ := s.Student("ST001")
	b, err := json.Marshal(student)
	if err != nil {
		t.Fatal(err)
	}
	for _, forbidden := range []string{"phone", "+91", "parent_ids", "joined_on"} {
		if strings.Contains(string(b), forbidden) {
			t.Errorf("student JSON %s contains %q", b, forbidden)
		}
	}

	session, _ := s.Session("S006")
	b, err = json.Marshal(session)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(b), "internal_note") || strings.Contains(string(b), "Session happened") {
		t.Errorf("session JSON leaks internal note: %s", b)
	}
}

func TestNewReturnsErrorForMissingData(t *testing.T) {
	_, err := New(filepath.Join(t.TempDir(), "missing"), filepath.Join(t.TempDir(), "log"))
	if err == nil {
		t.Fatal("New with missing data dir succeeded, want error")
	}
}
