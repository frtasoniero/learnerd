// Package service coordinates application workflows across domain and persistence layers.
package service

import (
	"context"
	"errors"
	"fmt"
	"math/rand"
	"sort"
	"strings"
	"time"

	"github.com/frtasoniero/learnerd/internal/domain"
	"github.com/frtasoniero/learnerd/internal/repository"
)

// Workflow errors report invalid actions against subjects, questions, and attempts.
var (
	ErrSubjectArchived           = errors.New("subject is archived")
	ErrSubjectHasActiveQuestions = errors.New("subject still has active questions")
	ErrInsufficientQuestions     = errors.New("requested question count exceeds active questions")
	ErrAttemptCompleted          = errors.New("exam attempt is already completed")
	ErrQuestionIndex             = errors.New("question index is out of range")
	ErrInvalidAnswer             = errors.New("selected answer does not belong to this question")
)

// Clock provides time to workflows that need deterministic tests.
type Clock interface {
	Now() time.Time
}

// Randomizer provides deterministic shuffling when a seeded implementation is supplied.
type Randomizer interface {
	Shuffle(n int, swap func(i, j int))
}

// IDGenerator supplies collision-resistant persistent identifiers.
type IDGenerator func() (string, error)

// Service owns the application's workflows and delegates persistence to a repository.
type Service struct {
	store  repository.Store
	clock  Clock
	random Randomizer
	newID  IDGenerator
}

// New creates an application service using production time, randomization, and IDs.
func New(store repository.Store) (*Service, error) {
	return NewWithDependencies(
		store,
		systemClock{},
		//nolint:gosec // Question shuffling does not require cryptographic randomness.
		rand.New(rand.NewSource(time.Now().UnixNano())),
		domain.NewID,
	)
}

// NewWithDependencies creates an application service with explicitly supplied collaborators.
func NewWithDependencies(store repository.Store, clock Clock, randomizer Randomizer, idGenerator IDGenerator) (*Service, error) {
	if store == nil {
		return nil, errors.New("store cannot be nil")
	}
	if clock == nil {
		return nil, errors.New("clock cannot be nil")
	}
	if randomizer == nil {
		return nil, errors.New("randomizer cannot be nil")
	}
	if idGenerator == nil {
		return nil, errors.New("id generator cannot be nil")
	}
	return &Service{store: store, clock: clock, random: randomizer, newID: idGenerator}, nil
}

// Dashboard summarizes active study material and completed exams.
type Dashboard struct {
	ActiveSubjects  int
	ActiveQuestions int
	CompletedExams  int
}

// GetDashboard returns the summary displayed on the home screen.
func (s *Service) GetDashboard(ctx context.Context) (Dashboard, error) {
	subjects, err := s.store.ListSubjects(ctx)
	if err != nil {
		return Dashboard{}, fmt.Errorf("list subjects: %w", err)
	}
	questions, err := s.store.ListQuestions(ctx)
	if err != nil {
		return Dashboard{}, fmt.Errorf("list questions: %w", err)
	}
	attempts, err := s.store.ListAttempts(ctx)
	if err != nil {
		return Dashboard{}, fmt.Errorf("list attempts: %w", err)
	}
	dashboard := Dashboard{}
	for _, subject := range subjects {
		if subject.Active() {
			dashboard.ActiveSubjects++
		}
	}
	for _, question := range questions {
		if question.Active() {
			dashboard.ActiveQuestions++
		}
	}
	for _, attempt := range attempts {
		if attempt.Completed() {
			dashboard.CompletedExams++
		}
	}
	return dashboard, nil
}

// LoadTheme returns the persisted UI theme.
func (s *Service) LoadTheme(ctx context.Context) (domain.Theme, error) { return s.store.LoadTheme(ctx) }

// SaveTheme validates and persists the UI theme.
func (s *Service) SaveTheme(ctx context.Context, theme domain.Theme) error {
	if !theme.Valid() {
		return fmt.Errorf("unsupported theme %q", theme)
	}
	return s.store.SaveTheme(ctx, theme)
}

// CreateSubject validates and persists a new active subject.
func (s *Service) CreateSubject(ctx context.Context, name, description string) (domain.Subject, error) {
	id, err := s.newID()
	if err != nil {
		return domain.Subject{}, fmt.Errorf("create subject id: %w", err)
	}
	now := s.clock.Now().UTC()
	subject := domain.Subject{
		ID:          id,
		Name:        strings.TrimSpace(name),
		Description: strings.TrimSpace(description),
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	if err := subject.Validate(); err != nil {
		return domain.Subject{}, err
	}
	if err := s.store.CreateSubject(ctx, subject); err != nil {
		return domain.Subject{}, fmt.Errorf("save subject: %w", err)
	}
	return subject, nil
}

// UpdateSubject changes a subject's editable fields.
func (s *Service) UpdateSubject(ctx context.Context, id, name, description string) (domain.Subject, error) {
	subject, err := s.store.FindSubject(ctx, id)
	if err != nil {
		return domain.Subject{}, err
	}
	subject.Name = strings.TrimSpace(name)
	subject.Description = strings.TrimSpace(description)
	subject.UpdatedAt = s.clock.Now().UTC()
	if err := subject.Validate(); err != nil {
		return domain.Subject{}, err
	}
	if err := s.store.UpdateSubject(ctx, subject); err != nil {
		return domain.Subject{}, fmt.Errorf("save subject: %w", err)
	}
	return subject, nil
}

// ArchiveSubject removes a subject and its questions from new-exam eligibility.
// A subject can only be archived once none of its questions are active, so
// archive those questions first.
func (s *Service) ArchiveSubject(ctx context.Context, id string) (domain.Subject, error) {
	subject, err := s.store.FindSubject(ctx, id)
	if err != nil {
		return domain.Subject{}, err
	}
	questions, err := s.store.ListQuestions(ctx)
	if err != nil {
		return domain.Subject{}, fmt.Errorf("list questions: %w", err)
	}
	for _, question := range questions {
		if question.SubjectID == id && question.Active() {
			return domain.Subject{}, ErrSubjectHasActiveQuestions
		}
	}
	subject.Archive(s.clock.Now().UTC())
	if err := s.store.UpdateSubject(ctx, subject); err != nil {
		return domain.Subject{}, fmt.Errorf("archive subject: %w", err)
	}
	return subject, nil
}

// RestoreSubject makes an archived subject and its active questions eligible for new exams.
func (s *Service) RestoreSubject(ctx context.Context, id string) (domain.Subject, error) {
	subject, err := s.store.FindSubject(ctx, id)
	if err != nil {
		return domain.Subject{}, err
	}
	subject.Restore(s.clock.Now().UTC())
	if err := s.store.UpdateSubject(ctx, subject); err != nil {
		return domain.Subject{}, fmt.Errorf("restore subject: %w", err)
	}
	return subject, nil
}

// Subjects returns active or archived subjects, sorted by display name.
func (s *Service) Subjects(ctx context.Context, archived bool) ([]domain.Subject, error) {
	subjects, err := s.store.ListSubjects(ctx)
	if err != nil {
		return nil, err
	}
	filtered := make([]domain.Subject, 0, len(subjects))
	for _, subject := range subjects {
		if subject.Active() != archived {
			filtered = append(filtered, subject)
		}
	}
	sort.Slice(filtered, func(i, j int) bool {
		return strings.ToLower(filtered[i].Name) < strings.ToLower(filtered[j].Name)
	})
	return filtered, nil
}

// NewOption allocates a stable identifier for a newly added answer option.
func (s *Service) NewOption(label, text string) (domain.Option, error) {
	id, err := s.newID()
	if err != nil {
		return domain.Option{}, fmt.Errorf("create option id: %w", err)
	}
	return domain.Option{ID: id, Label: strings.TrimSpace(label), Text: strings.TrimSpace(text)}, nil
}

// CreateQuestion persists a question under an active subject.
func (s *Service) CreateQuestion(ctx context.Context, question domain.Question) (domain.Question, error) {
	subject, err := s.store.FindSubject(ctx, question.SubjectID)
	if err != nil {
		return domain.Question{}, err
	}
	if !subject.Active() {
		return domain.Question{}, ErrSubjectArchived
	}
	id, err := s.newID()
	if err != nil {
		return domain.Question{}, fmt.Errorf("create question id: %w", err)
	}
	now := s.clock.Now().UTC()
	question.ID = id
	question.Statement = strings.TrimSpace(question.Statement)
	question.Explanation = strings.TrimSpace(question.Explanation)
	question.CreatedAt = now
	question.UpdatedAt = now
	if err := question.Validate(); err != nil {
		return domain.Question{}, err
	}
	if err := s.store.CreateQuestion(ctx, question); err != nil {
		return domain.Question{}, fmt.Errorf("save question: %w", err)
	}
	return question, nil
}

// UpdateQuestion changes a question while retaining its stable identity and creation time.
func (s *Service) UpdateQuestion(ctx context.Context, question domain.Question) (domain.Question, error) {
	if _, err := s.store.FindSubject(ctx, question.SubjectID); err != nil {
		return domain.Question{}, err
	}
	question.Statement = strings.TrimSpace(question.Statement)
	question.Explanation = strings.TrimSpace(question.Explanation)
	question.UpdatedAt = s.clock.Now().UTC()
	if err := question.Validate(); err != nil {
		return domain.Question{}, err
	}
	if err := s.store.UpdateQuestion(ctx, question); err != nil {
		return domain.Question{}, fmt.Errorf("save question: %w", err)
	}
	return question, nil
}

// ArchiveQuestion keeps a question for review while removing it from new exams.
func (s *Service) ArchiveQuestion(ctx context.Context, id string) (domain.Question, error) {
	question, err := s.store.FindQuestion(ctx, id)
	if err != nil {
		return domain.Question{}, err
	}
	question.Archive(s.clock.Now().UTC())
	if err := s.store.UpdateQuestion(ctx, question); err != nil {
		return domain.Question{}, fmt.Errorf("archive question: %w", err)
	}
	return question, nil
}

// RestoreQuestion makes a question available for new exams when its subject is active.
func (s *Service) RestoreQuestion(ctx context.Context, id string) (domain.Question, error) {
	question, err := s.store.FindQuestion(ctx, id)
	if err != nil {
		return domain.Question{}, err
	}
	subject, err := s.store.FindSubject(ctx, question.SubjectID)
	if err != nil {
		return domain.Question{}, err
	}
	if !subject.Active() {
		return domain.Question{}, ErrSubjectArchived
	}
	question.Restore(s.clock.Now().UTC())
	if err := s.store.UpdateQuestion(ctx, question); err != nil {
		return domain.Question{}, fmt.Errorf("restore question: %w", err)
	}
	return question, nil
}

// Questions returns questions matching the provided subject, archive state, and text query.
func (s *Service) Questions(ctx context.Context, subjectID, query string, archived bool) ([]domain.Question, error) {
	questions, err := s.store.ListQuestions(ctx)
	if err != nil {
		return nil, err
	}
	needle := strings.ToLower(strings.TrimSpace(query))
	filtered := make([]domain.Question, 0, len(questions))
	for _, question := range questions {
		if question.Active() == archived {
			continue
		}
		if subjectID != "" && question.SubjectID != subjectID {
			continue
		}
		if needle != "" && !strings.Contains(strings.ToLower(question.Statement), needle) {
			continue
		}
		filtered = append(filtered, question)
	}
	sort.Slice(filtered, func(i, j int) bool {
		return filtered[i].UpdatedAt.After(filtered[j].UpdatedAt)
	})
	return filtered, nil
}

// CreateAttempt selects active questions and persists immutable snapshots for an exam.
func (s *Service) CreateAttempt(ctx context.Context, config domain.ExamConfig) (domain.ExamAttempt, error) {
	if err := config.Validate(); err != nil {
		return domain.ExamAttempt{}, err
	}
	subject, err := s.store.FindSubject(ctx, config.SubjectID)
	if err != nil {
		return domain.ExamAttempt{}, err
	}
	if !subject.Active() {
		return domain.ExamAttempt{}, ErrSubjectArchived
	}
	questions, err := s.store.ListQuestions(ctx)
	if err != nil {
		return domain.ExamAttempt{}, err
	}
	candidates := make([]domain.Question, 0, len(questions))
	for _, question := range questions {
		if question.SubjectID == subject.ID && question.Active() {
			candidates = append(candidates, question)
		}
	}
	if config.QuestionCount > len(candidates) {
		return domain.ExamAttempt{}, fmt.Errorf("%w: requested %d, available %d", ErrInsufficientQuestions, config.QuestionCount, len(candidates))
	}
	if config.RandomizeQuestions {
		s.random.Shuffle(len(candidates), func(i, j int) { candidates[i], candidates[j] = candidates[j], candidates[i] })
	}
	selected := candidates[:config.QuestionCount]
	id, err := s.newID()
	if err != nil {
		return domain.ExamAttempt{}, fmt.Errorf("create attempt id: %w", err)
	}
	now := s.clock.Now().UTC()
	attempt := domain.ExamAttempt{
		ID:              id,
		SubjectID:       subject.ID,
		SubjectName:     subject.Name,
		CreatedAt:       now,
		StartedAt:       now,
		DurationSeconds: int64(config.Duration / time.Second),
		Questions:       make([]domain.QuestionSnapshot, 0, len(selected)),
	}
	if config.Duration > 0 {
		deadline := now.Add(config.Duration)
		attempt.Deadline = &deadline
	}
	for _, question := range selected {
		options := append([]domain.Option(nil), question.Options...)
		if config.RandomizeOptions {
			s.random.Shuffle(len(options), func(i, j int) { options[i], options[j] = options[j], options[i] })
		}
		attempt.Questions = append(attempt.Questions, domain.QuestionSnapshot{
			OriginalQuestionID: question.ID,
			SubjectID:          subject.ID,
			SubjectName:        subject.Name,
			Statement:          question.Statement,
			Options:            options,
			CorrectOptionID:    question.CorrectOptionID,
			Explanation:        question.Explanation,
		})
	}
	if err := s.store.SaveAttempt(ctx, attempt); err != nil {
		return domain.ExamAttempt{}, fmt.Errorf("save exam attempt: %w", err)
	}
	return attempt, nil
}

// SelectAnswer records an answer selection and persists the in-progress attempt.
func (s *Service) SelectAnswer(ctx context.Context, attemptID string, questionIndex int, optionID string) (domain.ExamAttempt, error) {
	attempt, err := s.store.FindAttempt(ctx, attemptID)
	if err != nil {
		return domain.ExamAttempt{}, err
	}
	if attempt.Completed() {
		return domain.ExamAttempt{}, ErrAttemptCompleted
	}
	if questionIndex < 0 || questionIndex >= len(attempt.Questions) {
		return domain.ExamAttempt{}, ErrQuestionIndex
	}
	for _, option := range attempt.Questions[questionIndex].Options {
		if option.ID == optionID {
			attempt.Questions[questionIndex].SelectedOptionID = optionID
			if err := s.store.SaveAttempt(ctx, attempt); err != nil {
				return domain.ExamAttempt{}, fmt.Errorf("save selected answer: %w", err)
			}
			return attempt, nil
		}
	}
	return domain.ExamAttempt{}, ErrInvalidAnswer
}

// FinalizeAttempt marks an attempt complete and calculates all score totals.
func (s *Service) FinalizeAttempt(ctx context.Context, attemptID string, reason domain.CompletionReason) (domain.ExamAttempt, error) {
	attempt, err := s.store.FindAttempt(ctx, attemptID)
	if err != nil {
		return domain.ExamAttempt{}, err
	}
	if attempt.Completed() {
		return attempt, nil
	}
	if reason != domain.CompletionManual && reason != domain.CompletionExpired {
		return domain.ExamAttempt{}, fmt.Errorf("unsupported completion reason %q", reason)
	}
	attempt.Finalize(s.clock.Now().UTC(), reason)
	if err := s.store.SaveAttempt(ctx, attempt); err != nil {
		return domain.ExamAttempt{}, fmt.Errorf("save completed attempt: %w", err)
	}
	return attempt, nil
}

// Remaining returns the current time remaining and whether the attempt is timed.
func (s *Service) Remaining(attempt domain.ExamAttempt) (time.Duration, bool) {
	if attempt.Deadline == nil {
		return 0, false
	}
	remaining := attempt.Deadline.Sub(s.clock.Now())
	if remaining < 0 {
		remaining = 0
	}
	return remaining, true
}

// AttemptExpired reports whether a timed, unfinished attempt has reached its deadline.
func (s *Service) AttemptExpired(attempt domain.ExamAttempt) bool {
	remaining, timed := s.Remaining(attempt)
	return timed && !attempt.Completed() && remaining == 0
}

// Attempts returns newest-first exam history, including incomplete attempts when present.
func (s *Service) Attempts(ctx context.Context) ([]domain.ExamAttempt, error) {
	attempts, err := s.store.ListAttempts(ctx)
	if err != nil {
		return nil, err
	}
	sort.Slice(attempts, func(i, j int) bool {
		return attempts[i].CreatedAt.After(attempts[j].CreatedAt)
	})
	return attempts, nil
}

type systemClock struct{}

func (systemClock) Now() time.Time {
	return time.Now()
}
