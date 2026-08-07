// Package storage provides filesystem-backed repository implementations.
package storage

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/frtasoniero/learnerd/internal/domain"
	"github.com/frtasoniero/learnerd/internal/repository"
)

const (
	subjectsFile  = "subjects.json"
	questionsFile = "questions.json"
	attemptsFile  = "attempts.json"
	settingsFile  = "settings.json"
)

type settings struct {
	Theme domain.Theme `json:"theme"`
}

// Store persists application data in separate atomically written JSON files.
type Store struct {
	dir string
}

var _ repository.Store = (*Store)(nil)

// NewStore creates the data directory when needed and prepares a JSON store.
func NewStore(dir string) (*Store, error) {
	if strings.TrimSpace(dir) == "" {
		return nil, errors.New("data directory cannot be empty")
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("create data directory %q: %w", dir, err)
	}
	info, err := os.Stat(dir)
	if err != nil {
		return nil, fmt.Errorf("stat data directory %q: %w", dir, err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("data path %q is not a directory", dir)
	}
	return &Store{dir: dir}, nil
}

// DataDir returns the directory containing the JSON data files.
func (s *Store) DataDir() string {
	return s.dir
}

// ListSubjects returns all active and archived subjects.
func (s *Store) ListSubjects(ctx context.Context) ([]domain.Subject, error) {
	subjects, err := readJSON[[]domain.Subject](ctx, s.path(subjectsFile))
	if err != nil {
		return nil, fmt.Errorf("load subjects: %w", err)
	}
	for index, subject := range subjects {
		if err := subject.Validate(); err != nil {
			return nil, fmt.Errorf("load subjects: invalid subject at index %d: %w", index, err)
		}
	}
	return append([]domain.Subject(nil), subjects...), nil
}

// FindSubject returns a subject by its persistent identifier.
func (s *Store) FindSubject(ctx context.Context, id string) (domain.Subject, error) {
	subjects, err := s.ListSubjects(ctx)
	if err != nil {
		return domain.Subject{}, err
	}
	for _, subject := range subjects {
		if subject.ID == id {
			return subject, nil
		}
	}
	return domain.Subject{}, fmt.Errorf("find subject %q: %w", id, repository.ErrNotFound)
}

// CreateSubject validates and appends a new subject.
func (s *Store) CreateSubject(ctx context.Context, subject domain.Subject) error {
	if err := subject.Validate(); err != nil {
		return fmt.Errorf("create subject: %w", err)
	}
	subjects, err := s.ListSubjects(ctx)
	if err != nil {
		return err
	}
	if subjectIndex(subjects, subject.ID) >= 0 {
		return fmt.Errorf("create subject %q: %w", subject.ID, repository.ErrDuplicateID)
	}
	if subjectNameIndex(subjects, subject.Name, subject.ID) >= 0 {
		return fmt.Errorf("create subject %q: %w", subject.Name, repository.ErrDuplicateSubjectName)
	}
	subjects = append(subjects, subject)
	if err := s.writeJSON(ctx, subjectsFile, subjects); err != nil {
		return fmt.Errorf("create subject: %w", err)
	}
	return nil
}

// UpdateSubject replaces a subject while preserving its creation timestamp.
func (s *Store) UpdateSubject(ctx context.Context, subject domain.Subject) error {
	if err := subject.Validate(); err != nil {
		return fmt.Errorf("update subject: %w", err)
	}
	subjects, err := s.ListSubjects(ctx)
	if err != nil {
		return err
	}
	index := subjectIndex(subjects, subject.ID)
	if index < 0 {
		return fmt.Errorf("update subject %q: %w", subject.ID, repository.ErrNotFound)
	}
	if subjectNameIndex(subjects, subject.Name, subject.ID) >= 0 {
		return fmt.Errorf("update subject %q: %w", subject.Name, repository.ErrDuplicateSubjectName)
	}
	subject.CreatedAt = subjects[index].CreatedAt
	subjects[index] = subject
	if err := s.writeJSON(ctx, subjectsFile, subjects); err != nil {
		return fmt.Errorf("update subject: %w", err)
	}
	return nil
}

// ListQuestions returns all active and archived questions.
func (s *Store) ListQuestions(ctx context.Context) ([]domain.Question, error) {
	questions, err := readJSON[[]domain.Question](ctx, s.path(questionsFile))
	if err != nil {
		return nil, fmt.Errorf("load questions: %w", err)
	}
	for index, question := range questions {
		if err := question.Validate(); err != nil {
			return nil, fmt.Errorf("load questions: invalid question at index %d: %w", index, err)
		}
	}
	return append([]domain.Question(nil), questions...), nil
}

// FindQuestion returns a question by its persistent identifier.
func (s *Store) FindQuestion(ctx context.Context, id string) (domain.Question, error) {
	questions, err := s.ListQuestions(ctx)
	if err != nil {
		return domain.Question{}, err
	}
	for _, question := range questions {
		if question.ID == id {
			return question, nil
		}
	}
	return domain.Question{}, fmt.Errorf("find question %q: %w", id, repository.ErrNotFound)
}

// CreateQuestion validates and appends a question belonging to an existing subject.
func (s *Store) CreateQuestion(ctx context.Context, question domain.Question) error {
	if err := question.Validate(); err != nil {
		return fmt.Errorf("create question: %w", err)
	}
	if _, err := s.FindSubject(ctx, question.SubjectID); err != nil {
		return fmt.Errorf("create question: subject %q: %w", question.SubjectID, err)
	}
	questions, err := s.ListQuestions(ctx)
	if err != nil {
		return err
	}
	if questionIndex(questions, question.ID) >= 0 {
		return fmt.Errorf("create question %q: %w", question.ID, repository.ErrDuplicateID)
	}
	questions = append(questions, question)
	if err := s.writeJSON(ctx, questionsFile, questions); err != nil {
		return fmt.Errorf("create question: %w", err)
	}
	return nil
}

// UpdateQuestion replaces a question while preserving its creation timestamp.
func (s *Store) UpdateQuestion(ctx context.Context, question domain.Question) error {
	if err := question.Validate(); err != nil {
		return fmt.Errorf("update question: %w", err)
	}
	if _, err := s.FindSubject(ctx, question.SubjectID); err != nil {
		return fmt.Errorf("update question: subject %q: %w", question.SubjectID, err)
	}
	questions, err := s.ListQuestions(ctx)
	if err != nil {
		return err
	}
	index := questionIndex(questions, question.ID)
	if index < 0 {
		return fmt.Errorf("update question %q: %w", question.ID, repository.ErrNotFound)
	}
	question.CreatedAt = questions[index].CreatedAt
	questions[index] = question
	if err := s.writeJSON(ctx, questionsFile, questions); err != nil {
		return fmt.Errorf("update question: %w", err)
	}
	return nil
}

// ListAttempts returns all historical and in-progress exam attempts.
func (s *Store) ListAttempts(ctx context.Context) ([]domain.ExamAttempt, error) {
	attempts, err := readJSON[[]domain.ExamAttempt](ctx, s.path(attemptsFile))
	if err != nil {
		return nil, fmt.Errorf("load attempts: %w", err)
	}
	for index, attempt := range attempts {
		if err := validateAttempt(attempt); err != nil {
			return nil, fmt.Errorf("load attempts: invalid attempt at index %d: %w", index, err)
		}
	}
	return append([]domain.ExamAttempt(nil), attempts...), nil
}

// FindAttempt returns an attempt by its persistent identifier.
func (s *Store) FindAttempt(ctx context.Context, id string) (domain.ExamAttempt, error) {
	attempts, err := s.ListAttempts(ctx)
	if err != nil {
		return domain.ExamAttempt{}, err
	}
	for _, attempt := range attempts {
		if attempt.ID == id {
			return attempt, nil
		}
	}
	return domain.ExamAttempt{}, fmt.Errorf("find attempt %q: %w", id, repository.ErrNotFound)
}

// SaveAttempt creates or replaces an attempt while preserving its question snapshots.
func (s *Store) SaveAttempt(ctx context.Context, attempt domain.ExamAttempt) error {
	if err := validateAttempt(attempt); err != nil {
		return fmt.Errorf("save attempt: %w", err)
	}
	attempts, err := s.ListAttempts(ctx)
	if err != nil {
		return err
	}
	index := attemptIndex(attempts, attempt.ID)
	if index < 0 {
		attempts = append(attempts, attempt)
	} else {
		attempts[index] = attempt
	}
	if err := s.writeJSON(ctx, attemptsFile, attempts); err != nil {
		return fmt.Errorf("save attempt: %w", err)
	}
	return nil
}

// LoadTheme returns the saved theme, defaulting to Blue.
func (s *Store) LoadTheme(ctx context.Context) (domain.Theme, error) {
	value, err := readJSON[settings](ctx, s.path(settingsFile))
	if err != nil {
		return domain.ThemeBlue, fmt.Errorf("load settings: %w", err)
	}
	if value.Theme == "" {
		return domain.ThemeBlue, nil
	}
	if !value.Theme.Valid() {
		return domain.ThemeBlue, fmt.Errorf("unsupported theme %q", value.Theme)
	}
	return value.Theme, nil
}

// SaveTheme persists the selected UI theme.
func (s *Store) SaveTheme(ctx context.Context, theme domain.Theme) error {
	if !theme.Valid() {
		return fmt.Errorf("unsupported theme %q", theme)
	}
	return s.writeJSON(ctx, settingsFile, settings{Theme: theme})
}

func (s *Store) path(name string) string {
	return filepath.Join(s.dir, name)
}

func (s *Store) writeJSON(ctx context.Context, name string, value any) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal %s: %w", name, err)
	}
	data = append(data, '\n')
	temporary, err := os.CreateTemp(s.dir, "."+name+".*.tmp")
	if err != nil {
		return fmt.Errorf("create temporary %s file: %w", name, err)
	}
	temporaryPath := temporary.Name()
	defer func() {
		_ = os.Remove(temporaryPath)
	}()
	if err := temporary.Chmod(0o600); err != nil {
		closeErr := temporary.Close()
		return errors.Join(fmt.Errorf("set temporary file mode: %w", err), closeErr)
	}
	if _, err := temporary.Write(data); err != nil {
		closeErr := temporary.Close()
		return errors.Join(fmt.Errorf("write temporary %s file: %w", name, err), closeErr)
	}
	if err := temporary.Sync(); err != nil {
		closeErr := temporary.Close()
		return errors.Join(fmt.Errorf("sync temporary %s file: %w", name, err), closeErr)
	}
	if err := temporary.Close(); err != nil {
		return fmt.Errorf("close temporary %s file: %w", name, err)
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := os.Rename(temporaryPath, s.path(name)); err != nil {
		return fmt.Errorf("replace %s file: %w", name, err)
	}
	return nil
}

func readJSON[T any](ctx context.Context, path string) (value T, err error) {
	if err := ctx.Err(); err != nil {
		return value, err
	}
	//nolint:gosec // Store methods pass paths built from the configured data directory and fixed collection names.
	file, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return value, nil
	}
	if err != nil {
		return value, fmt.Errorf("open %q: %w", path, err)
	}
	defer func() {
		if closeErr := file.Close(); closeErr != nil && err == nil {
			err = fmt.Errorf("close %q: %w", path, closeErr)
		}
	}()
	decoder := json.NewDecoder(file)
	if err := decoder.Decode(&value); err != nil {
		return value, fmt.Errorf("decode %q: %w", path, err)
	}
	var trailing any
	if err := decoder.Decode(&trailing); !errors.Is(err, io.EOF) {
		if err == nil {
			return value, fmt.Errorf("decode %q: unexpected trailing value", path)
		}
		return value, fmt.Errorf("decode %q trailing content: %w", path, err)
	}
	return value, nil
}

func subjectIndex(subjects []domain.Subject, id string) int {
	for index, subject := range subjects {
		if subject.ID == id {
			return index
		}
	}
	return -1
}

func subjectNameIndex(subjects []domain.Subject, name string, excludedID string) int {
	needle := strings.ToLower(strings.TrimSpace(name))
	for index, subject := range subjects {
		if subject.ID != excludedID && strings.ToLower(strings.TrimSpace(subject.Name)) == needle {
			return index
		}
	}
	return -1
}

func questionIndex(questions []domain.Question, id string) int {
	for index, question := range questions {
		if question.ID == id {
			return index
		}
	}
	return -1
}

func attemptIndex(attempts []domain.ExamAttempt, id string) int {
	for index, attempt := range attempts {
		if attempt.ID == id {
			return index
		}
	}
	return -1
}

func validateAttempt(attempt domain.ExamAttempt) error {
	if strings.TrimSpace(attempt.ID) == "" {
		return errors.New("attempt id cannot be empty")
	}
	if strings.TrimSpace(attempt.SubjectID) == "" || strings.TrimSpace(attempt.SubjectName) == "" {
		return errors.New("attempt subject information cannot be empty")
	}
	if attempt.DurationSeconds < 0 {
		return errors.New("attempt duration cannot be negative")
	}
	if len(attempt.Questions) == 0 {
		return errors.New("attempt must contain at least one question snapshot")
	}
	for index, question := range attempt.Questions {
		if strings.TrimSpace(question.OriginalQuestionID) == "" || strings.TrimSpace(question.Statement) == "" {
			return fmt.Errorf("question snapshot %d is incomplete", index)
		}
		if len(question.Options) < 2 {
			return fmt.Errorf("question snapshot %d has too few options", index)
		}
		foundCorrectOption := false
		for _, option := range question.Options {
			if option.ID == question.CorrectOptionID {
				foundCorrectOption = true
			}
		}
		if !foundCorrectOption {
			return fmt.Errorf("question snapshot %d has invalid correct option", index)
		}
	}
	return nil
}
