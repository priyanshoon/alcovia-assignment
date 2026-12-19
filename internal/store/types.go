package store

import "time"

// Student is the internal record for a student. Only the fields with JSON tags
// belong in a tool response; phone, parent links and join date stay private.
type Student struct {
	ID        string   `json:"student_id"`
	Name      string   `json:"name"`
	Grade     int      `json:"grade"`
	CoachID   string   `json:"coach_id"`
	ParentIDs []string `json:"-"`
	Status    string   `json:"status"`
	JoinedOn  string   `json:"-"`
	Phone     string   `json:"-"`
}

type Parent struct {
	ID         string
	Name       string
	StudentIDs []string
	Phone      string
	Email      string
}

type Coach struct {
	ID         string
	Name       string
	StudentIDs []string
	Email      string
}

type Milestone struct {
	ID      string `json:"milestone_id"`
	Title   string `json:"title"`
	Status  string `json:"status"`
	DueDate string `json:"due_date"`
}

type Goal struct {
	ID         string      `json:"goal_id"`
	Title      string      `json:"title"`
	Milestones []Milestone `json:"milestones"`
}

type Roadmap struct {
	StudentID string `json:"student_id"`
	UpdatedAt string `json:"updated_at"`
	Goals     []Goal `json:"goals"`
}

// Session is the stored session record. InternalNote must never be serialised
// into a tool response; Summary is nil when the family-facing field is empty.
type Session struct {
	ID           string    `json:"session_id"`
	StudentID    string    `json:"student_id"`
	MentorID     string    `json:"-"`
	MentorName   string    `json:"mentor_name"`
	Type         string    `json:"type"`
	StartRaw     string    `json:"start"`
	Start        time.Time `json:"-"`
	DurationMin  int       `json:"duration_min"`
	Status       string    `json:"status"`
	InternalNote string    `json:"-"`
	Summary      *string   `json:"summary"`
}

type ProgressEntry struct {
	LogID     string `json:"log_id"`
	StudentID string `json:"student_id"`
	Date      string `json:"date"`
	Text      string `json:"text"`
	LoggedBy  string `json:"-"`
}

type FAQ struct {
	ID        string `json:"faq_id"`
	Question  string `json:"question"`
	Answer    string `json:"answer"`
	Category  string `json:"-"`
	UpdatedAt string `json:"updated_at"`
	Audience  string `json:"-"`
}

type Task struct {
	ID        string `json:"task_id"`
	StudentID string `json:"student_id"`
	CoachID   string `json:"coach_id"`
	Reason    string `json:"reason"`
	Summary   string `json:"-"`
}

type Feedback struct {
	ID        string `json:"feedback_id"`
	StudentID string `json:"student_id"`
	Text      string `json:"-"`
}

// ActionLogEntry is one JSON line in actions_log.jsonl. It is written only
// after a successful action.
type ActionLogEntry struct {
	Timestamp string         `json:"timestamp"`
	CallerID  string         `json:"caller_id"`
	Role      string         `json:"role"`
	Tool      string         `json:"tool"`
	Args      map[string]any `json:"args"`
	Result    any            `json:"result,omitempty"`
}
