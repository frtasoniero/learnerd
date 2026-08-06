package service

import (
	"context"
	"errors"
	"fmt"
	"math/rand"
	"testing"
	"time"

	"github.com/frtasoniero/learnerd/internal/domain"
	"github.com/frtasoniero/learnerd/internal/storage"
)

type fixedClock struct {
	now time.Time
}

func (c *fixedClock) Now() time.Time {
	return c.now
}

func TestServiceCreateAttemptExcludesArchivedQuestions(t *testing.T) {
	ctx := context.Background()
	service, _ := newTestService(t, time.Date(2026, time.August, 5, 9, 0, 0, 0, time.UTC), 42)
	subject, err := service.CreateSubject(ctx, "Science", "")
	if err != nil {
		t.Fatalf("CreateSubject() error = %v", err)
	}
	for index := 1; index <= 3; index++ {
		if _, err := createTestQuestion(ctx, service, subject.ID, index); err != nil {
			t.Fatalf("CreateQuestion() error = %v", err)
		}
	}
	archived, err := createTestQuestion(ctx, service, subject.ID, 4)
	if err != nil {
		t.Fatalf("CreateQuestion() archived fixture error = %v", err)
	}
	if _, err := service.ArchiveQuestion(ctx, archived.ID); err != nil {
		t.Fatalf("ArchiveQuestion() error = %v", err)
	}

	attempt, err := service.CreateAttempt(ctx, domain.ExamConfig{SubjectID: subject.ID, QuestionCount: 3, RandomizeQuestions: true, RandomizeOptions: true})
	if err != nil {
		t.Fatalf("CreateAttempt() error = %v", err)
	}
	if len(attempt.Questions) != 3 {
		t.Fatalf("CreateAttempt() question count = %d, want 3", len(attempt.Questions))
	}
	seen := make(map[string]struct{}, len(attempt.Questions))
	for _, question := range attempt.Questions {
		if question.OriginalQuestionID == archived.ID || question.SubjectID != subject.ID {
			t.Fatalf("CreateAttempt() selected ineligible snapshot %#v", question)
		}
		if _, exists := seen[question.OriginalQuestionID]; exists {
			t.Fatalf("CreateAttempt() duplicated question %q", question.OriginalQuestionID)
		}
		seen[question.OriginalQuestionID] = struct{}{}
	}
}

func TestServiceCreateAttemptRejectsTooManyQuestions(t *testing.T) {
	ctx := context.Background()
	service, _ := newTestService(t, time.Now().UTC(), 1)
	subject, err := service.CreateSubject(ctx, "History", "")
	if err != nil {
		t.Fatalf("CreateSubject() error = %v", err)
	}
	if _, err := createTestQuestion(ctx, service, subject.ID, 1); err != nil {
		t.Fatalf("CreateQuestion() error = %v", err)
	}
	_, err = service.CreateAttempt(ctx, domain.ExamConfig{SubjectID: subject.ID, QuestionCount: 2})
	if !errors.Is(err, ErrInsufficientQuestions) {
		t.Fatalf("CreateAttempt() error = %v, want %v", err, ErrInsufficientQuestions)
	}
}

func TestServiceQuestionsFiltersArchiveStateAndText(t *testing.T) {
	ctx := context.Background()
	service, _ := newTestService(t, time.Now().UTC(), 3)
	subject, err := service.CreateSubject(ctx, "Geography", "")
	if err != nil {
		t.Fatalf("CreateSubject() error = %v", err)
	}
	active, err := createTestQuestion(ctx, service, subject.ID, 1)
	if err != nil {
		t.Fatalf("CreateQuestion() active fixture error = %v", err)
	}
	archived, err := createTestQuestion(ctx, service, subject.ID, 2)
	if err != nil {
		t.Fatalf("CreateQuestion() archived fixture error = %v", err)
	}
	if _, err := service.ArchiveQuestion(ctx, archived.ID); err != nil {
		t.Fatalf("ArchiveQuestion() error = %v", err)
	}

	questions, err := service.Questions(ctx, subject.ID, "question 1", false)
	if err != nil {
		t.Fatalf("Questions() active error = %v", err)
	}
	if len(questions) != 1 || questions[0].ID != active.ID {
		t.Fatalf("Questions() active = %#v, want %q", questions, active.ID)
	}
	questions, err = service.Questions(ctx, subject.ID, "", true)
	if err != nil {
		t.Fatalf("Questions() archived error = %v", err)
	}
	if len(questions) != 1 || questions[0].ID != archived.ID {
		t.Fatalf("Questions() archived = %#v, want %q", questions, archived.ID)
	}
}

func TestServiceAnswerSelectionAndScoringAfterOptionShuffle(t *testing.T) {
	ctx := context.Background()
	service, clock := newTestService(t, time.Date(2026, time.August, 5, 9, 0, 0, 0, time.UTC), 7)
	subject, err := service.CreateSubject(ctx, "Mathematics", "")
	if err != nil {
		t.Fatalf("CreateSubject() error = %v", err)
	}
	if _, err := createTestQuestion(ctx, service, subject.ID, 1); err != nil {
		t.Fatalf("CreateQuestion() error = %v", err)
	}
	attempt, err := service.CreateAttempt(ctx, domain.ExamConfig{SubjectID: subject.ID, QuestionCount: 1, Duration: 5 * time.Minute, RandomizeOptions: true})
	if err != nil {
		t.Fatalf("CreateAttempt() error = %v", err)
	}
	if attempt.Deadline == nil {
		t.Fatal("CreateAttempt() missing deadline for timed exam")
	}
	attempt, err = service.SelectAnswer(ctx, attempt.ID, 0, attempt.Questions[0].CorrectOptionID)
	if err != nil {
		t.Fatalf("SelectAnswer() error = %v", err)
	}
	clock.now = clock.now.Add(2 * time.Minute)
	completed, err := service.FinalizeAttempt(ctx, attempt.ID, domain.CompletionManual)
	if err != nil {
		t.Fatalf("FinalizeAttempt() error = %v", err)
	}
	if completed.CorrectAnswers != 1 || completed.Score() != 100 || completed.CompletionReason != domain.CompletionManual {
		t.Fatalf("FinalizeAttempt() = %#v, want one correct manual completion", completed)
	}
}

func TestServiceRemainingAndExpiration(t *testing.T) {
	ctx := context.Background()
	service, clock := newTestService(t, time.Date(2026, time.August, 5, 9, 0, 0, 0, time.UTC), 10)
	subject, err := service.CreateSubject(ctx, "English", "")
	if err != nil {
		t.Fatalf("CreateSubject() error = %v", err)
	}
	if _, err := createTestQuestion(ctx, service, subject.ID, 1); err != nil {
		t.Fatalf("CreateQuestion() error = %v", err)
	}
	attempt, err := service.CreateAttempt(ctx, domain.ExamConfig{SubjectID: subject.ID, QuestionCount: 1, Duration: time.Minute})
	if err != nil {
		t.Fatalf("CreateAttempt() error = %v", err)
	}
	clock.now = clock.now.Add(30 * time.Second)
	remaining, timed := service.Remaining(attempt)
	if !timed || remaining != 30*time.Second {
		t.Fatalf("Remaining() = (%s, %t), want (30s, true)", remaining, timed)
	}
	clock.now = clock.now.Add(time.Minute)
	if !service.AttemptExpired(attempt) {
		t.Fatal("AttemptExpired() = false, want true after deadline")
	}
	completed, err := service.FinalizeAttempt(ctx, attempt.ID, domain.CompletionExpired)
	if err != nil {
		t.Fatalf("FinalizeAttempt() error = %v", err)
	}
	if completed.CompletionReason != domain.CompletionExpired || completed.UnansweredQuestions != 1 {
		t.Fatalf("expired completion = %#v, want expired unanswered attempt", completed)
	}
}

func newTestService(t *testing.T, now time.Time, seed int64) (*Service, *fixedClock) {
	t.Helper()
	store, err := storage.NewStore(t.TempDir())
	if err != nil {
		t.Fatalf("NewStore() error = %v", err)
	}
	clock := &fixedClock{now: now}
	identifier := 0
	service, err := NewWithDependencies(
		store,
		clock,
		rand.New(rand.NewSource(seed)),
		func() (string, error) {
			identifier++
			return fmt.Sprintf("id-%d", identifier), nil
		},
	)
	if err != nil {
		t.Fatalf("NewWithDependencies() error = %v", err)
	}
	return service, clock
}

func createTestQuestion(ctx context.Context, service *Service, subjectID string, index int) (domain.Question, error) {
	first, err := service.NewOption("A", "Correct")
	if err != nil {
		return domain.Question{}, err
	}
	second, err := service.NewOption("B", "Incorrect")
	if err != nil {
		return domain.Question{}, err
	}
	return service.CreateQuestion(ctx, domain.Question{
		SubjectID:       subjectID,
		Statement:       fmt.Sprintf("Question %d", index),
		Options:         []domain.Option{first, second},
		CorrectOptionID: first.ID,
	})
}
