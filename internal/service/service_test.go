package service

import (
	"context"
	"errors"
	"fmt"
	"math/rand"
	"testing"
	"time"

	"github.com/frtasoniero/learnerd/internal/domain"
	"github.com/frtasoniero/learnerd/internal/repository"
	"github.com/frtasoniero/learnerd/internal/storage"
)

type fixedClock struct {
	now time.Time
}

func (c *fixedClock) Now() time.Time {
	return c.now
}

func TestServiceGetDashboardCountsActiveStudyMaterialAndCompletedAttempts(t *testing.T) {
	ctx := context.Background()
	service, _ := newTestService(t, time.Date(2026, time.August, 5, 9, 0, 0, 0, time.UTC), 42)
	activeSubject, err := service.CreateSubject(ctx, "Science", "")
	if err != nil {
		t.Fatalf("CreateSubject() active subject error = %v", err)
	}
	archivedSubject, err := service.CreateSubject(ctx, "History", "")
	if err != nil {
		t.Fatalf("CreateSubject() archived subject error = %v", err)
	}
	if _, err := service.ArchiveSubject(ctx, archivedSubject.ID); err != nil {
		t.Fatalf("ArchiveSubject() error = %v", err)
	}
	if _, err := createTestQuestion(ctx, service, activeSubject.ID, 1); err != nil {
		t.Fatalf("CreateQuestion() active question error = %v", err)
	}
	archivedQuestion, err := createTestQuestion(ctx, service, activeSubject.ID, 2)
	if err != nil {
		t.Fatalf("CreateQuestion() archived question error = %v", err)
	}
	if _, err := service.ArchiveQuestion(ctx, archivedQuestion.ID); err != nil {
		t.Fatalf("ArchiveQuestion() error = %v", err)
	}
	attempt, err := service.CreateAttempt(ctx, domain.ExamConfig{SubjectID: activeSubject.ID, QuestionCount: 1})
	if err != nil {
		t.Fatalf("CreateAttempt() error = %v", err)
	}
	if _, err := service.FinalizeAttempt(ctx, attempt.ID, domain.CompletionManual); err != nil {
		t.Fatalf("FinalizeAttempt() error = %v", err)
	}

	dashboard, err := service.GetDashboard(ctx)
	if err != nil {
		t.Fatalf("GetDashboard() error = %v", err)
	}
	if dashboard != (Dashboard{ActiveSubjects: 1, ActiveQuestions: 1, CompletedExams: 1}) {
		t.Fatalf("GetDashboard() = %#v, want one active subject, question, and completed exam", dashboard)
	}
}

func TestServiceSubjectLifecyclePreservesIdentityAndFiltersSortedResults(t *testing.T) {
	ctx := context.Background()
	service, clock := newTestService(t, time.Date(2026, time.August, 5, 9, 0, 0, 0, time.UTC), 42)
	alpha, err := service.CreateSubject(ctx, "Alpha", "First subject")
	if err != nil {
		t.Fatalf("CreateSubject() alpha error = %v", err)
	}
	zulu, err := service.CreateSubject(ctx, "Zulu", "Original description")
	if err != nil {
		t.Fatalf("CreateSubject() zulu error = %v", err)
	}
	clock.now = clock.now.Add(time.Minute)
	updated, err := service.UpdateSubject(ctx, zulu.ID, "  Beta  ", "  Updated description  ")
	if err != nil {
		t.Fatalf("UpdateSubject() error = %v", err)
	}
	if updated.ID != zulu.ID || updated.CreatedAt != zulu.CreatedAt || updated.Name != "Beta" || updated.Description != "Updated description" {
		t.Fatalf("UpdateSubject() = %#v, want preserved identity and trimmed updates", updated)
	}
	if !updated.UpdatedAt.After(zulu.UpdatedAt) {
		t.Fatalf("UpdateSubject() updated timestamp = %s, want after %s", updated.UpdatedAt, zulu.UpdatedAt)
	}
	if _, err := service.ArchiveSubject(ctx, alpha.ID); err != nil {
		t.Fatalf("ArchiveSubject() error = %v", err)
	}

	active, err := service.Subjects(ctx, false)
	if err != nil {
		t.Fatalf("Subjects() active error = %v", err)
	}
	if len(active) != 1 || active[0].ID != updated.ID {
		t.Fatalf("Subjects() active = %#v, want updated subject", active)
	}
	archived, err := service.Subjects(ctx, true)
	if err != nil {
		t.Fatalf("Subjects() archived error = %v", err)
	}
	if len(archived) != 1 || archived[0].ID != alpha.ID {
		t.Fatalf("Subjects() archived = %#v, want alpha", archived)
	}
	if _, err := service.RestoreSubject(ctx, alpha.ID); err != nil {
		t.Fatalf("RestoreSubject() error = %v", err)
	}

	active, err = service.Subjects(ctx, false)
	if err != nil {
		t.Fatalf("Subjects() restored error = %v", err)
	}
	if len(active) != 2 || active[0].Name != "Alpha" || active[1].Name != "Beta" {
		t.Fatalf("Subjects() restored = %#v, want Alpha then Beta", active)
	}
}

func TestServiceArchiveSubjectRequiresNoActiveQuestions(t *testing.T) {
	ctx := context.Background()
	service, _ := newTestService(t, time.Date(2026, time.August, 5, 9, 0, 0, 0, time.UTC), 42)
	subject, err := service.CreateSubject(ctx, "Science", "")
	if err != nil {
		t.Fatalf("CreateSubject() error = %v", err)
	}
	first, err := createTestQuestion(ctx, service, subject.ID, 1)
	if err != nil {
		t.Fatalf("CreateQuestion() first error = %v", err)
	}
	second, err := createTestQuestion(ctx, service, subject.ID, 2)
	if err != nil {
		t.Fatalf("CreateQuestion() second error = %v", err)
	}
	if _, err := service.ArchiveSubject(ctx, subject.ID); !errors.Is(err, ErrSubjectHasActiveQuestions) {
		t.Fatalf("ArchiveSubject() with active questions error = %v, want %v", err, ErrSubjectHasActiveQuestions)
	}
	if _, err := service.ArchiveQuestion(ctx, first.ID); err != nil {
		t.Fatalf("ArchiveQuestion() first error = %v", err)
	}
	if _, err := service.ArchiveSubject(ctx, subject.ID); !errors.Is(err, ErrSubjectHasActiveQuestions) {
		t.Fatalf("ArchiveSubject() with one active question error = %v, want %v", err, ErrSubjectHasActiveQuestions)
	}
	if _, err := service.ArchiveQuestion(ctx, second.ID); err != nil {
		t.Fatalf("ArchiveQuestion() second error = %v", err)
	}
	archived, err := service.ArchiveSubject(ctx, subject.ID)
	if err != nil {
		t.Fatalf("ArchiveSubject() with no active questions error = %v", err)
	}
	if archived.Active() {
		t.Fatalf("ArchiveSubject() = %#v, want archived subject", archived)
	}
}

func TestNewCreatesServiceWithProductionDependencies(t *testing.T) {
	store, err := storage.NewStore(t.TempDir())
	if err != nil {
		t.Fatalf("NewStore() error = %v", err)
	}
	service, err := New(store)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	if service == nil {
		t.Fatal("New() returned nil service")
	}
}

func TestNewWithDependenciesRejectsMissingCollaborators(t *testing.T) {
	base, _ := newTestService(t, time.Date(2026, time.August, 5, 9, 0, 0, 0, time.UTC), 42)
	tests := []struct {
		name        string
		store       repository.Store
		clock       Clock
		randomizer  Randomizer
		idGenerator IDGenerator
	}{
		{
			name:        "store",
			clock:       base.clock,
			randomizer:  base.random,
			idGenerator: base.newID,
		},
		{
			name:        "clock",
			store:       base.store,
			randomizer:  base.random,
			idGenerator: base.newID,
		},
		{
			name:        "randomizer",
			store:       base.store,
			clock:       base.clock,
			idGenerator: base.newID,
		},
		{
			name:       "id generator",
			store:      base.store,
			clock:      base.clock,
			randomizer: base.random,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			service, err := NewWithDependencies(test.store, test.clock, test.randomizer, test.idGenerator)
			if err == nil || service != nil {
				t.Fatalf("NewWithDependencies() = (%#v, %v), want nil service and error", service, err)
			}
		})
	}
}

func TestServiceQuestionLifecyclePreservesIdentityAndRequiresActiveSubjectToRestore(t *testing.T) {
	ctx := context.Background()
	service, clock := newTestService(t, time.Date(2026, time.August, 5, 9, 0, 0, 0, time.UTC), 42)
	subject, err := service.CreateSubject(ctx, "Science", "")
	if err != nil {
		t.Fatalf("CreateSubject() error = %v", err)
	}
	question, err := createTestQuestion(ctx, service, subject.ID, 1)
	if err != nil {
		t.Fatalf("CreateQuestion() error = %v", err)
	}
	clock.now = clock.now.Add(time.Minute)
	question.Statement = "  Updated question  "
	question.Explanation = "  Updated explanation  "
	updated, err := service.UpdateQuestion(ctx, question)
	if err != nil {
		t.Fatalf("UpdateQuestion() error = %v", err)
	}
	if updated.ID != question.ID || updated.CreatedAt != question.CreatedAt || updated.Statement != "Updated question" || updated.Explanation != "Updated explanation" {
		t.Fatalf("UpdateQuestion() = %#v, want preserved identity and trimmed updates", updated)
	}
	if _, err := service.ArchiveQuestion(ctx, updated.ID); err != nil {
		t.Fatalf("ArchiveQuestion() error = %v", err)
	}
	if _, err := service.ArchiveSubject(ctx, subject.ID); err != nil {
		t.Fatalf("ArchiveSubject() error = %v", err)
	}
	if _, err := service.RestoreQuestion(ctx, updated.ID); !errors.Is(err, ErrSubjectArchived) {
		t.Fatalf("RestoreQuestion() error = %v, want %v", err, ErrSubjectArchived)
	}
	if _, err := service.RestoreSubject(ctx, subject.ID); err != nil {
		t.Fatalf("RestoreSubject() error = %v", err)
	}
	restored, err := service.RestoreQuestion(ctx, updated.ID)
	if err != nil {
		t.Fatalf("RestoreQuestion() error = %v", err)
	}
	if !restored.Active() {
		t.Fatalf("RestoreQuestion() = %#v, want active question", restored)
	}
}

func TestServiceAttemptsReturnsNewestAttemptFirst(t *testing.T) {
	ctx := context.Background()
	service, clock := newTestService(t, time.Date(2026, time.August, 5, 9, 0, 0, 0, time.UTC), 42)
	subject, err := service.CreateSubject(ctx, "History", "")
	if err != nil {
		t.Fatalf("CreateSubject() error = %v", err)
	}
	if _, err := createTestQuestion(ctx, service, subject.ID, 1); err != nil {
		t.Fatalf("CreateQuestion() error = %v", err)
	}
	first, err := service.CreateAttempt(ctx, domain.ExamConfig{SubjectID: subject.ID, QuestionCount: 1})
	if err != nil {
		t.Fatalf("CreateAttempt() first error = %v", err)
	}
	clock.now = clock.now.Add(time.Minute)
	second, err := service.CreateAttempt(ctx, domain.ExamConfig{SubjectID: subject.ID, QuestionCount: 1})
	if err != nil {
		t.Fatalf("CreateAttempt() second error = %v", err)
	}

	attempts, err := service.Attempts(ctx)
	if err != nil {
		t.Fatalf("Attempts() error = %v", err)
	}
	if len(attempts) != 2 || attempts[0].ID != second.ID || attempts[1].ID != first.ID {
		t.Fatalf("Attempts() = %#v, want newest-first history", attempts)
	}
}

func TestServiceCreateAttemptRejectsArchivedSubject(t *testing.T) {
	ctx := context.Background()
	service, _ := newTestService(t, time.Date(2026, time.August, 5, 9, 0, 0, 0, time.UTC), 42)
	subject, err := service.CreateSubject(ctx, "Science", "")
	if err != nil {
		t.Fatalf("CreateSubject() error = %v", err)
	}
	question, err := createTestQuestion(ctx, service, subject.ID, 1)
	if err != nil {
		t.Fatalf("CreateQuestion() error = %v", err)
	}
	if _, err := service.ArchiveQuestion(ctx, question.ID); err != nil {
		t.Fatalf("ArchiveQuestion() error = %v", err)
	}
	if _, err := service.ArchiveSubject(ctx, subject.ID); err != nil {
		t.Fatalf("ArchiveSubject() error = %v", err)
	}
	if _, err := service.CreateAttempt(ctx, domain.ExamConfig{SubjectID: subject.ID, QuestionCount: 1}); !errors.Is(err, ErrSubjectArchived) {
		t.Fatalf("CreateAttempt() error = %v, want %v", err, ErrSubjectArchived)
	}
}

func TestServiceAnswerAndFinalizationRejectInvalidAttemptState(t *testing.T) {
	ctx := context.Background()
	service, _ := newTestService(t, time.Date(2026, time.August, 5, 9, 0, 0, 0, time.UTC), 42)
	subject, err := service.CreateSubject(ctx, "Science", "")
	if err != nil {
		t.Fatalf("CreateSubject() error = %v", err)
	}
	if _, err := createTestQuestion(ctx, service, subject.ID, 1); err != nil {
		t.Fatalf("CreateQuestion() error = %v", err)
	}
	attempt, err := service.CreateAttempt(ctx, domain.ExamConfig{SubjectID: subject.ID, QuestionCount: 1})
	if err != nil {
		t.Fatalf("CreateAttempt() error = %v", err)
	}
	if _, err := service.SelectAnswer(ctx, attempt.ID, -1, "option-1"); !errors.Is(err, ErrQuestionIndex) {
		t.Fatalf("SelectAnswer() negative index error = %v, want %v", err, ErrQuestionIndex)
	}
	if _, err := service.SelectAnswer(ctx, attempt.ID, 0, "missing-option"); !errors.Is(err, ErrInvalidAnswer) {
		t.Fatalf("SelectAnswer() invalid option error = %v, want %v", err, ErrInvalidAnswer)
	}
	if _, err := service.FinalizeAttempt(ctx, attempt.ID, domain.CompletionReason("unsupported")); err == nil {
		t.Fatal("FinalizeAttempt() unsupported reason error = nil, want error")
	}
	completed, err := service.FinalizeAttempt(ctx, attempt.ID, domain.CompletionManual)
	if err != nil {
		t.Fatalf("FinalizeAttempt() error = %v", err)
	}
	if _, err := service.SelectAnswer(ctx, attempt.ID, 0, completed.Questions[0].CorrectOptionID); !errors.Is(err, ErrAttemptCompleted) {
		t.Fatalf("SelectAnswer() completed attempt error = %v, want %v", err, ErrAttemptCompleted)
	}
	repeated, err := service.FinalizeAttempt(ctx, attempt.ID, domain.CompletionExpired)
	if err != nil {
		t.Fatalf("FinalizeAttempt() repeated error = %v", err)
	}
	if repeated.CompletionReason != domain.CompletionManual || repeated.CompletedAt == nil || !repeated.CompletedAt.Equal(*completed.CompletedAt) {
		t.Fatalf("FinalizeAttempt() repeated = %#v, want unchanged completed attempt", repeated)
	}
}

func TestServiceRemainingReportsUntimedAttempts(t *testing.T) {
	service, _ := newTestService(t, time.Date(2026, time.August, 5, 9, 0, 0, 0, time.UTC), 42)
	remaining, timed := service.Remaining(domain.ExamAttempt{})
	if timed || remaining != 0 {
		t.Fatalf("Remaining() = (%s, %t), want (0s, false) for untimed attempt", remaining, timed)
	}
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
		//nolint:gosec // A fixed source is required to make shuffle behavior deterministic in tests.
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
