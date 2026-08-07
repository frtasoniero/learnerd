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

func TestStoreThemeDefaultsAndPersists(t *testing.T) {
	ctx := context.Background()
	store, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatalf("NewStore() error = %v", err)
	}
	if theme, err := store.LoadTheme(ctx); err != nil || theme != domain.ThemeBlue {
		t.Fatalf("LoadTheme() = (%q, %v), want blue", theme, err)
	}
	if err := store.SaveTheme(ctx, domain.ThemeDracula); err != nil {
		t.Fatalf("SaveTheme() error = %v", err)
	}
	theme, err := store.LoadTheme(ctx)
	if err != nil || theme != domain.ThemeDracula {
		t.Fatalf("LoadTheme() = (%q, %v), want dracula", theme, err)
	}
}

func TestStoreAcceptsAllSupportedThemes(t *testing.T) {
	store, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatalf("NewStore() error = %v", err)
	}
	for _, theme := range []domain.Theme{domain.ThemeBlue, domain.ThemeDracula, domain.ThemeNord, domain.ThemeCatppuccin, domain.ThemeGruvbox} {
		if err := store.SaveTheme(context.Background(), theme); err != nil {
			t.Fatalf("SaveTheme(%q) error = %v", theme, err)
		}
		got, err := store.LoadTheme(context.Background())
		if err != nil || got != theme {
			t.Fatalf("LoadTheme() = (%q, %v), want %q", got, err, theme)
		}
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
	//nolint:gosec // The path uses a test-only temporary directory and the fixed subjects file name.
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

func TestNewStoreValidatesDataDirectoryAndReportsItsPath(t *testing.T) {
	if _, err := NewStore(" "); err == nil {
		t.Fatal("NewStore() blank directory error = nil, want error")
	}
	path := filepath.Join(t.TempDir(), "not-a-directory")
	if err := os.WriteFile(path, []byte("data"), 0o600); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}
	if _, err := NewStore(path); err == nil {
		t.Fatal("NewStore() file path error = nil, want error")
	}
	dir := t.TempDir()
	store, err := NewStore(dir)
	if err != nil {
		t.Fatalf("NewStore() error = %v", err)
	}
	if store.DataDir() != dir {
		t.Fatalf("DataDir() = %q, want %q", store.DataDir(), dir)
	}
}

func TestStoreUpdatesAndFindsSubjectsAndQuestions(t *testing.T) {
	ctx := context.Background()
	store, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatalf("NewStore() error = %v", err)
	}
	createdAt := time.Date(2026, time.August, 6, 9, 0, 0, 0, time.UTC)
	subject := domain.Subject{ID: "subject-1", Name: "History", Description: "Original", CreatedAt: createdAt, UpdatedAt: createdAt}
	if err := store.CreateSubject(ctx, subject); err != nil {
		t.Fatalf("CreateSubject() error = %v", err)
	}
	updatedSubject := subject
	updatedSubject.Name = "World History"
	updatedSubject.Description = "Updated"
	updatedSubject.UpdatedAt = createdAt.Add(time.Hour)
	if err := store.UpdateSubject(ctx, updatedSubject); err != nil {
		t.Fatalf("UpdateSubject() error = %v", err)
	}
	foundSubject, err := store.FindSubject(ctx, subject.ID)
	if err != nil {
		t.Fatalf("FindSubject() error = %v", err)
	}
	if foundSubject.Name != "World History" || foundSubject.CreatedAt != createdAt {
		t.Fatalf("FindSubject() = %#v, want updated subject with original creation time", foundSubject)
	}
	if _, err := store.FindSubject(ctx, "missing"); !errors.Is(err, repository.ErrNotFound) {
		t.Fatalf("FindSubject() missing error = %v, want %v", err, repository.ErrNotFound)
	}

	question := storageQuestion(subject.ID)
	if err := store.CreateQuestion(ctx, question); err != nil {
		t.Fatalf("CreateQuestion() error = %v", err)
	}
	foundQuestion, err := store.FindQuestion(ctx, question.ID)
	if err != nil {
		t.Fatalf("FindQuestion() error = %v", err)
	}
	if foundQuestion.ID != question.ID {
		t.Fatalf("FindQuestion() = %#v, want %q", foundQuestion, question.ID)
	}
	if _, err := store.FindQuestion(ctx, "missing"); !errors.Is(err, repository.ErrNotFound) {
		t.Fatalf("FindQuestion() missing error = %v, want %v", err, repository.ErrNotFound)
	}
	if err := store.CreateQuestion(ctx, question); !errors.Is(err, repository.ErrDuplicateID) {
		t.Fatalf("CreateQuestion() duplicate error = %v, want %v", err, repository.ErrDuplicateID)
	}
}

func TestStoreSaveAttemptReplacesExistingAttemptAndFindsIt(t *testing.T) {
	ctx := context.Background()
	store, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatalf("NewStore() error = %v", err)
	}
	attempt := storageAttempt()
	if err := store.SaveAttempt(ctx, attempt); err != nil {
		t.Fatalf("SaveAttempt() create error = %v", err)
	}
	attempt.Questions[0].SelectedOptionID = "option-b"
	if err := store.SaveAttempt(ctx, attempt); err != nil {
		t.Fatalf("SaveAttempt() update error = %v", err)
	}
	found, err := store.FindAttempt(ctx, attempt.ID)
	if err != nil {
		t.Fatalf("FindAttempt() error = %v", err)
	}
	if found.Questions[0].SelectedOptionID != "option-b" {
		t.Fatalf("FindAttempt() = %#v, want replacement snapshot", found)
	}
	attempts, err := store.ListAttempts(ctx)
	if err != nil {
		t.Fatalf("ListAttempts() error = %v", err)
	}
	if len(attempts) != 1 {
		t.Fatalf("ListAttempts() length = %d, want one replaced attempt", len(attempts))
	}
	if _, err := store.FindAttempt(ctx, "missing"); !errors.Is(err, repository.ErrNotFound) {
		t.Fatalf("FindAttempt() missing error = %v, want %v", err, repository.ErrNotFound)
	}
}

func TestStoreRejectsInvalidOrCancelledPersistence(t *testing.T) {
	ctx := context.Background()
	store, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatalf("NewStore() error = %v", err)
	}
	invalid := storageAttempt()
	invalid.Questions[0].Options = invalid.Questions[0].Options[:1]
	if err := store.SaveAttempt(ctx, invalid); err == nil {
		t.Fatal("SaveAttempt() invalid snapshot error = nil, want error")
	}

	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if err := store.CreateSubject(cancelled, domain.Subject{ID: "subject-1", Name: "History"}); !errors.Is(err, context.Canceled) {
		t.Fatalf("CreateSubject() cancelled error = %v, want %v", err, context.Canceled)
	}
}

func TestStoreRejectsTrailingJSONValues(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, subjectsFile), []byte("[] []"), 0o600); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}
	store, err := NewStore(dir)
	if err != nil {
		t.Fatalf("NewStore() error = %v", err)
	}
	if _, err := store.ListSubjects(context.Background()); err == nil || !strings.Contains(err.Error(), "unexpected trailing value") {
		t.Fatalf("ListSubjects() trailing JSON error = %v, want trailing-value error", err)
	}
}

func storageQuestion(subjectID string) domain.Question {
	return domain.Question{
		ID:              "question-1",
		SubjectID:       subjectID,
		Statement:       "Which planet is closest to the Sun?",
		CorrectOptionID: "option-a",
		Options: []domain.Option{
			{ID: "option-a", Label: "A", Text: "Mercury"},
			{ID: "option-b", Label: "B", Text: "Venus"},
		},
	}
}

func storageAttempt() domain.ExamAttempt {
	return domain.ExamAttempt{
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
}
