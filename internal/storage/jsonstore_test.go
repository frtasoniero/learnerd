package storage

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/frtasoniero/learnerd/internal/domain"
	"github.com/frtasoniero/learnerd/internal/repository"
)

func TestStoreCreateAndReloadSubjects(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	store, err := NewStore(dir)
	if err != nil {
		t.Fatalf("NewStore() error = %v", err)
	}
	subject := domain.Subject{ID: "subject-1", Name: "Mathematics", CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC()}
	if err := store.CreateSubject(ctx, subject); err != nil {
		t.Fatalf("CreateSubject() error = %v", err)
	}

	reloadedStore, err := NewStore(dir)
	if err != nil {
		t.Fatalf("NewStore() reload error = %v", err)
	}
	subjects, err := reloadedStore.ListSubjects(ctx)
	if err != nil {
		t.Fatalf("ListSubjects() error = %v", err)
	}
	if len(subjects) != 1 || subjects[0].Name != subject.Name || subjects[0].ID != subject.ID {
		t.Fatalf("ListSubjects() = %#v, want persisted subject", subjects)
	}

	err = store.CreateSubject(ctx, domain.Subject{ID: "subject-2", Name: " mathematics "})
	if !errors.Is(err, repository.ErrDuplicateSubjectName) {
		t.Fatalf("CreateSubject() duplicate error = %v, want %v", err, repository.ErrDuplicateSubjectName)
	}
}

func TestStoreUpdateQuestionAndArchiveWithoutDeletion(t *testing.T) {
	ctx := context.Background()
	store, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatalf("NewStore() error = %v", err)
	}
	if err := store.CreateSubject(ctx, domain.Subject{ID: "subject-1", Name: "Science"}); err != nil {
		t.Fatalf("CreateSubject() error = %v", err)
	}
	question := domain.Question{
		ID:              "question-1",
		SubjectID:       "subject-1",
		Statement:       "Which planet is closest to the Sun?",
		CorrectOptionID: "option-a",
		Options: []domain.Option{
			{ID: "option-a", Label: "A", Text: "Mercury"},
			{ID: "option-b", Label: "B", Text: "Venus"},
		},
	}
	if err := store.CreateQuestion(ctx, question); err != nil {
		t.Fatalf("CreateQuestion() error = %v", err)
	}
	question.Statement = "Which planet orbits closest to the Sun?"
	question.Archive(time.Date(2026, time.August, 5, 12, 0, 0, 0, time.UTC))
	if err := store.UpdateQuestion(ctx, question); err != nil {
		t.Fatalf("UpdateQuestion() error = %v", err)
	}
	questions, err := store.ListQuestions(ctx)
	if err != nil {
		t.Fatalf("ListQuestions() error = %v", err)
	}
	if len(questions) != 1 || questions[0].Active() || !strings.Contains(questions[0].Statement, "orbits") {
		t.Fatalf("ListQuestions() = %#v, want archived edited question", questions)
	}
}

func TestStoreSaveAttemptPreservesSnapshot(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	store, err := NewStore(dir)
	if err != nil {
		t.Fatalf("NewStore() error = %v", err)
	}
	attempt := domain.ExamAttempt{
		ID:          "attempt-1",
		SubjectID:   "subject-1",
		SubjectName: "Science",
		Questions: []domain.QuestionSnapshot{{
			OriginalQuestionID: "question-1",
			Statement:          "What is H2O?",
			CorrectOptionID:    "option-a",
			Options: []domain.Option{
				{ID: "option-a", Label: "A", Text: "Water"},
				{ID: "option-b", Label: "B", Text: "Oxygen"},
			},
		}},
	}
	if err := store.SaveAttempt(ctx, attempt); err != nil {
		t.Fatalf("SaveAttempt() error = %v", err)
	}
	reloaded, err := NewStore(dir)
	if err != nil {
		t.Fatalf("NewStore() reload error = %v", err)
	}
	attempts, err := reloaded.ListAttempts(ctx)
	if err != nil {
		t.Fatalf("ListAttempts() error = %v", err)
	}
	if len(attempts) != 1 || attempts[0].Questions[0].Statement != "What is H2O?" {
		t.Fatalf("ListAttempts() = %#v, want persisted snapshot", attempts)
	}
}

func TestStoreRejectsMalformedData(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, subjectsFile), []byte("{"), 0o600); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}
	store, err := NewStore(dir)
	if err != nil {
		t.Fatalf("NewStore() error = %v", err)
	}
	if _, err := store.ListSubjects(context.Background()); err == nil {
		t.Fatal("ListSubjects() error = nil, want malformed data error")
	}
}

func TestStoreWritesValidJSONAtomically(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	store, err := NewStore(dir)
	if err != nil {
		t.Fatalf("NewStore() error = %v", err)
	}
	if err := store.CreateSubject(ctx, domain.Subject{ID: "subject-1", Name: "History"}); err != nil {
		t.Fatalf("CreateSubject() error = %v", err)
	}
	data, err := os.ReadFile(filepath.Join(dir, subjectsFile))
	if err != nil {
		t.Fatalf("ReadFile() error = %v", err)
	}
	if !json.Valid(data) {
		t.Fatal("subjects file is not valid JSON")
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("ReadDir() error = %v", err)
	}
	for _, entry := range entries {
		if strings.HasSuffix(entry.Name(), ".tmp") {
			t.Fatalf("temporary file %q was not cleaned up", entry.Name())
		}
	}
}
