// Package domain defines the application's business entities and invariants.
package domain

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"
)

// Theme identifies the color palette used by the terminal interface.
type Theme string

// Supported UI themes.
const (
	ThemeBlue       Theme = "blue"
	ThemeDracula    Theme = "dracula"
	ThemeNord       Theme = "nord"
	ThemeCatppuccin Theme = "catppuccin"
	ThemeGruvbox    Theme = "gruvbox"
)

// Valid reports whether the theme is supported.
func (t Theme) Valid() bool {
	switch t {
	case ThemeBlue, ThemeDracula, ThemeNord, ThemeCatppuccin, ThemeGruvbox:
		return true
	default:
		return false
	}
}

// Validation errors identify invalid subject, question, option, and exam data.
var (
	ErrEmptySubjectName       = errors.New("subject name cannot be empty")
	ErrEmptySubjectEntityID   = errors.New("subject id cannot be empty")
	ErrEmptySubjectID         = errors.New("subject id cannot be empty")
	ErrEmptyQuestionID        = errors.New("question id cannot be empty")
	ErrEmptyQuestionStatement = errors.New("question statement cannot be empty")
	ErrTooFewOptions          = errors.New("question must have at least two options")
	ErrEmptyOptionID          = errors.New("option id cannot be empty")
	ErrEmptyOptionLabel       = errors.New("option label cannot be empty")
	ErrEmptyOptionText        = errors.New("option text cannot be empty")
	ErrInvalidCorrectOption   = errors.New("correct option must reference an existing option")
	ErrInvalidQuestionCount   = errors.New("question count must be positive")
	ErrInvalidDuration        = errors.New("duration cannot be negative")
)

// Subject groups questions for study and exams. Names are unique case-insensitively
// across the application, a rule enforced by the subject service.
type Subject struct {
	ID          string     `json:"id"`
	Name        string     `json:"name"`
	Description string     `json:"description,omitempty"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
	ArchivedAt  *time.Time `json:"archived_at,omitempty"`
}

// Active reports whether a subject can be used in a new exam.
func (s Subject) Active() bool {
	return s.ArchivedAt == nil
}

// Validate checks the subject's locally knowable invariants.
func (s Subject) Validate() error {
	if strings.TrimSpace(s.ID) == "" {
		return ErrEmptySubjectEntityID
	}
	if strings.TrimSpace(s.Name) == "" {
		return ErrEmptySubjectName
	}
	return nil
}

// Archive marks a subject unavailable for new exams while retaining its history.
func (s *Subject) Archive(at time.Time) {
	s.ArchivedAt = &at
	s.UpdatedAt = at
}

// Restore makes an archived subject available for new exams again.
func (s *Subject) Restore(at time.Time) {
	s.ArchivedAt = nil
	s.UpdatedAt = at
}

// Option is one selectable answer in a question.
type Option struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	Text  string `json:"text"`
}

// Question belongs to one subject and has one correct answer option.
type Question struct {
	ID              string     `json:"id"`
	SubjectID       string     `json:"subject_id"`
	Statement       string     `json:"statement"`
	Options         []Option   `json:"options"`
	CorrectOptionID string     `json:"correct_option_id"`
	Explanation     string     `json:"explanation,omitempty"`
	CreatedAt       time.Time  `json:"created_at"`
	UpdatedAt       time.Time  `json:"updated_at"`
	ArchivedAt      *time.Time `json:"archived_at,omitempty"`
}

// Active reports whether a question is eligible for a new exam.
func (q Question) Active() bool {
	return q.ArchivedAt == nil
}

// Validate checks question invariants that do not require repository access.
func (q Question) Validate() error {
	if strings.TrimSpace(q.ID) == "" {
		return ErrEmptyQuestionID
	}
	if strings.TrimSpace(q.SubjectID) == "" {
		return ErrEmptySubjectID
	}
	if strings.TrimSpace(q.Statement) == "" {
		return ErrEmptyQuestionStatement
	}
	if len(q.Options) < 2 {
		return ErrTooFewOptions
	}

	optionIDs := make(map[string]struct{}, len(q.Options))
	labels := make(map[string]struct{}, len(q.Options))
	for _, option := range q.Options {
		if strings.TrimSpace(option.ID) == "" {
			return ErrEmptyOptionID
		}
		if strings.TrimSpace(option.Label) == "" {
			return ErrEmptyOptionLabel
		}
		if strings.TrimSpace(option.Text) == "" {
			return ErrEmptyOptionText
		}
		if _, exists := optionIDs[option.ID]; exists {
			return fmt.Errorf("duplicate option id %q", option.ID)
		}
		if _, exists := labels[option.Label]; exists {
			return fmt.Errorf("duplicate option label %q", option.Label)
		}
		optionIDs[option.ID] = struct{}{}
		labels[option.Label] = struct{}{}
	}
	if _, exists := optionIDs[q.CorrectOptionID]; !exists {
		return ErrInvalidCorrectOption
	}
	return nil
}

// Archive marks a question unavailable for new exams while preserving it for history.
func (q *Question) Archive(at time.Time) {
	q.ArchivedAt = &at
	q.UpdatedAt = at
}

// Restore makes an archived question eligible for new exams when its subject is active.
func (q *Question) Restore(at time.Time) {
	q.ArchivedAt = nil
	q.UpdatedAt = at
}

// ExamConfig selects the questions and time limit for a newly generated exam.
// A zero duration represents an untimed exam.
type ExamConfig struct {
	SubjectID          string        `json:"subject_id"`
	QuestionCount      int           `json:"question_count"`
	Duration           time.Duration `json:"duration"`
	RandomizeQuestions bool          `json:"randomize_questions"`
	RandomizeOptions   bool          `json:"randomize_options"`
}

// Validate checks the configuration independently of the available question count.
func (c ExamConfig) Validate() error {
	if strings.TrimSpace(c.SubjectID) == "" {
		return ErrEmptySubjectID
	}
	if c.QuestionCount <= 0 {
		return ErrInvalidQuestionCount
	}
	if c.Duration < 0 {
		return ErrInvalidDuration
	}
	return nil
}

// CompletionReason records how an exam attempt ended.
type CompletionReason string

// Completion reasons identify whether an exam ended manually or after its deadline.
const (
	CompletionManual  CompletionReason = "manual"
	CompletionExpired CompletionReason = "expired"
)

// QuestionSnapshot is an immutable record of exactly what an exam participant saw.
type QuestionSnapshot struct {
	OriginalQuestionID string   `json:"original_question_id"`
	SubjectID          string   `json:"subject_id"`
	SubjectName        string   `json:"subject_name"`
	Statement          string   `json:"statement"`
	Options            []Option `json:"options"`
	CorrectOptionID    string   `json:"correct_option_id"`
	Explanation        string   `json:"explanation,omitempty"`
	SelectedOptionID   string   `json:"selected_option_id,omitempty"`
}

// ExamAttempt records an exam and all the snapshots needed to review it later.
type ExamAttempt struct {
	ID                  string             `json:"id"`
	SubjectID           string             `json:"subject_id"`
	SubjectName         string             `json:"subject_name"`
	CreatedAt           time.Time          `json:"created_at"`
	StartedAt           time.Time          `json:"started_at"`
	CompletedAt         *time.Time         `json:"completed_at,omitempty"`
	DurationSeconds     int64              `json:"duration_seconds"`
	Deadline            *time.Time         `json:"deadline,omitempty"`
	Questions           []QuestionSnapshot `json:"questions"`
	CompletionReason    CompletionReason   `json:"completion_reason,omitempty"`
	CorrectAnswers      int                `json:"correct_answers"`
	IncorrectAnswers    int                `json:"incorrect_answers"`
	UnansweredQuestions int                `json:"unanswered_questions"`
}

// Duration returns the configured exam duration. Zero means untimed.
func (a ExamAttempt) Duration() time.Duration {
	return time.Duration(a.DurationSeconds) * time.Second
}

// Completed reports whether the attempt has been finalized.
func (a ExamAttempt) Completed() bool {
	return a.CompletedAt != nil
}

// Score returns the score percentage in the range 0 through 100.
func (a ExamAttempt) Score() float64 {
	if len(a.Questions) == 0 {
		return 0
	}
	return float64(a.CorrectAnswers) / float64(len(a.Questions)) * 100
}

// Finalize calculates score totals and records how the attempt ended.
func (a *ExamAttempt) Finalize(at time.Time, reason CompletionReason) {
	a.CompletedAt = &at
	a.CompletionReason = reason
	a.CorrectAnswers = 0
	a.IncorrectAnswers = 0
	a.UnansweredQuestions = 0
	for _, question := range a.Questions {
		switch question.SelectedOptionID {
		case "":
			a.UnansweredQuestions++
		case question.CorrectOptionID:
			a.CorrectAnswers++
		default:
			a.IncorrectAnswers++
		}
	}
}

// NewID creates a collision-resistant identifier suitable for persistent entities.
func NewID() (string, error) {
	bytes := make([]byte, 16)
	if _, err := rand.Read(bytes); err != nil {
		return "", fmt.Errorf("generate id: %w", err)
	}
	return hex.EncodeToString(bytes), nil
}
