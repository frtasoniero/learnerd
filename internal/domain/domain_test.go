package domain

import (
	"errors"
	"math"
	"strings"
	"testing"
	"time"
)

func TestSubjectValidate(t *testing.T) {
	tests := []struct {
		name    string
		subject Subject
		wantErr error
	}{
		{
			name:    "valid subject",
			subject: Subject{ID: "subject-1", Name: "Mathematics"},
		},
		{
			name:    "missing id",
			subject: Subject{Name: "Mathematics"},
			wantErr: ErrEmptySubjectEntityID,
		},
		{
			name:    "blank name",
			subject: Subject{ID: "subject-1", Name: "  "},
			wantErr: ErrEmptySubjectName,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			err := test.subject.Validate()
			if !errors.Is(err, test.wantErr) {
				t.Fatalf("Validate() error = %v, want %v", err, test.wantErr)
			}
		})
	}
}

func TestSubjectArchiveAndRestore(t *testing.T) {
	subject := Subject{ID: "subject-1", Name: "History"}
	archivedAt := time.Date(2026, time.August, 6, 9, 0, 0, 0, time.UTC)
	subject.Archive(archivedAt)
	if subject.Active() || subject.ArchivedAt == nil || !subject.UpdatedAt.Equal(archivedAt) {
		t.Fatalf("Archive() = %#v, want archived subject", subject)
	}
	restoredAt := archivedAt.Add(time.Hour)
	subject.Restore(restoredAt)
	if !subject.Active() || subject.ArchivedAt != nil || !subject.UpdatedAt.Equal(restoredAt) {
		t.Fatalf("Restore() = %#v, want active subject", subject)
	}
}

func TestQuestionValidate(t *testing.T) {
	validQuestion := Question{
		ID:              "question-1",
		SubjectID:       "subject-1",
		Statement:       "What is 2 + 2?",
		CorrectOptionID: "option-a",
		Options: []Option{
			{ID: "option-a", Label: "A", Text: "4"},
			{ID: "option-b", Label: "B", Text: "5"},
		},
	}
	tests := []struct {
		name     string
		question Question
		wantErr  error
	}{
		{name: "valid question", question: validQuestion},
		{
			name:     "empty statement",
			question: Question{ID: "question-1", SubjectID: "subject-1", Options: validQuestion.Options, CorrectOptionID: "option-a"},
			wantErr:  ErrEmptyQuestionStatement,
		},
		{
			name:     "only one option",
			question: Question{ID: "question-1", SubjectID: "subject-1", Statement: "Question", Options: validQuestion.Options[:1], CorrectOptionID: "option-a"},
			wantErr:  ErrTooFewOptions,
		},
		{
			name: "empty option text",
			question: Question{ID: "question-1", SubjectID: "subject-1", Statement: "Question", CorrectOptionID: "option-a", Options: []Option{
				{ID: "option-a", Label: "A", Text: ""},
				{ID: "option-b", Label: "B", Text: "Other"},
			}},
			wantErr: ErrEmptyOptionText,
		},
		{
			name:     "missing correct option",
			question: Question{ID: "question-1", SubjectID: "subject-1", Statement: "Question", CorrectOptionID: "none", Options: validQuestion.Options},
			wantErr:  ErrInvalidCorrectOption,
		},
		{
			name:     "missing question id",
			question: Question{SubjectID: "subject-1", Statement: "Question", CorrectOptionID: "option-a", Options: validQuestion.Options},
			wantErr:  ErrEmptyQuestionID,
		},
		{
			name:     "missing subject id",
			question: Question{ID: "question-1", Statement: "Question", CorrectOptionID: "option-a", Options: validQuestion.Options},
			wantErr:  ErrEmptySubjectID,
		},
		{
			name: "missing option id",
			question: Question{ID: "question-1", SubjectID: "subject-1", Statement: "Question", CorrectOptionID: "option-a", Options: []Option{
				{Label: "A", Text: "First"},
				{ID: "option-b", Label: "B", Text: "Second"},
			}},
			wantErr: ErrEmptyOptionID,
		},
		{
			name: "missing option label",
			question: Question{ID: "question-1", SubjectID: "subject-1", Statement: "Question", CorrectOptionID: "option-a", Options: []Option{
				{ID: "option-a", Text: "First"},
				{ID: "option-b", Label: "B", Text: "Second"},
			}},
			wantErr: ErrEmptyOptionLabel,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			err := test.question.Validate()
			if !errors.Is(err, test.wantErr) {
				t.Fatalf("Validate() error = %v, want %v", err, test.wantErr)
			}
		})
	}
}

func TestQuestionArchiveAndRestore(t *testing.T) {
	question := Question{}
	archivedAt := time.Date(2026, time.August, 5, 9, 0, 0, 0, time.UTC)
	question.Archive(archivedAt)
	if question.Active() || question.ArchivedAt == nil || !question.UpdatedAt.Equal(archivedAt) {
		t.Fatal("Archive() did not preserve archived state")
	}

	restoredAt := archivedAt.Add(time.Hour)
	question.Restore(restoredAt)
	if !question.Active() || !question.UpdatedAt.Equal(restoredAt) {
		t.Fatal("Restore() did not return question to active state")
	}
}

func TestExamConfigValidate(t *testing.T) {
	tests := []struct {
		name    string
		config  ExamConfig
		wantErr error
	}{
		{name: "untimed allowed", config: ExamConfig{SubjectID: "subject-1", QuestionCount: 1}},
		{name: "negative duration", config: ExamConfig{SubjectID: "subject-1", QuestionCount: 1, Duration: -time.Second}, wantErr: ErrInvalidDuration},
		{name: "empty subject", config: ExamConfig{QuestionCount: 1}, wantErr: ErrEmptySubjectID},
		{name: "zero questions", config: ExamConfig{SubjectID: "subject-1"}, wantErr: ErrInvalidQuestionCount},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			err := test.config.Validate()
			if !errors.Is(err, test.wantErr) {
				t.Fatalf("Validate() error = %v, want %v", err, test.wantErr)
			}
		})
	}
}

func TestExamAttemptFinalize(t *testing.T) {
	attempt := ExamAttempt{Questions: []QuestionSnapshot{
		{CorrectOptionID: "a", SelectedOptionID: "a"},
		{CorrectOptionID: "a", SelectedOptionID: "b"},
		{CorrectOptionID: "a"},
	}}
	completedAt := time.Date(2026, time.August, 5, 10, 0, 0, 0, time.UTC)
	attempt.Finalize(completedAt, CompletionManual)

	if attempt.CorrectAnswers != 1 || attempt.IncorrectAnswers != 1 || attempt.UnansweredQuestions != 1 {
		t.Fatalf("Finalize() totals = %d correct, %d incorrect, %d unanswered", attempt.CorrectAnswers, attempt.IncorrectAnswers, attempt.UnansweredQuestions)
	}
	if attempt.CompletionReason != CompletionManual || attempt.CompletedAt == nil || !attempt.CompletedAt.Equal(completedAt) {
		t.Fatal("Finalize() did not store completion metadata")
	}
	if math.Abs(attempt.Score()-100.0/3.0) > 1e-9 {
		t.Fatalf("Score() = %v, want %v", attempt.Score(), 100.0/3.0)
	}
}

func TestExamAttemptUtilityMethods(t *testing.T) {
	attempt := ExamAttempt{DurationSeconds: 90}
	if attempt.Duration() != 90*time.Second || attempt.Completed() || attempt.Score() != 0 {
		t.Fatalf("empty attempt utilities = duration %s completed %t score %f", attempt.Duration(), attempt.Completed(), attempt.Score())
	}
	completedAt := time.Date(2026, time.August, 6, 10, 0, 0, 0, time.UTC)
	attempt.CompletedAt = &completedAt
	attempt.Questions = []QuestionSnapshot{{}, {}}
	attempt.CorrectAnswers = 1
	if !attempt.Completed() || attempt.Score() != 50 {
		t.Fatalf("completed attempt utilities = completed %t score %f", attempt.Completed(), attempt.Score())
	}
}

func TestNewIDReturnsDistinctHexIdentifiers(t *testing.T) {
	first, err := NewID()
	if err != nil {
		t.Fatalf("NewID() first error = %v", err)
	}
	second, err := NewID()
	if err != nil {
		t.Fatalf("NewID() second error = %v", err)
	}
	if len(first) != 32 || len(second) != 32 || first == second {
		t.Fatalf("NewID() values = (%q, %q), want distinct 32-character hex values", first, second)
	}
	for _, value := range []string{first, second} {
		for _, character := range value {
			if !strings.ContainsRune("0123456789abcdef", character) {
				t.Fatalf("NewID() value %q is not lowercase hexadecimal", value)
			}
		}
	}
}
