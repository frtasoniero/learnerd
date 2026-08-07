// Package repository defines the persistence contracts consumed by application services.
package repository

import (
	"context"
	"errors"

	"github.com/frtasoniero/learnerd/internal/domain"
)

// Persistence errors describe expected repository failure conditions.
var (
	ErrNotFound             = errors.New("record not found")
	ErrDuplicateID          = errors.New("record id already exists")
	ErrDuplicateSubjectName = errors.New("subject name already exists")
)

// SubjectRepository persists subjects.
type SubjectRepository interface {
	ListSubjects(ctx context.Context) ([]domain.Subject, error)
	FindSubject(ctx context.Context, id string) (domain.Subject, error)
	CreateSubject(ctx context.Context, subject domain.Subject) error
	UpdateSubject(ctx context.Context, subject domain.Subject) error
}

// QuestionRepository persists questions.
type QuestionRepository interface {
	ListQuestions(ctx context.Context) ([]domain.Question, error)
	FindQuestion(ctx context.Context, id string) (domain.Question, error)
	CreateQuestion(ctx context.Context, question domain.Question) error
	UpdateQuestion(ctx context.Context, question domain.Question) error
}

// AttemptRepository persists exam attempts and their question snapshots.
type AttemptRepository interface {
	ListAttempts(ctx context.Context) ([]domain.ExamAttempt, error)
	FindAttempt(ctx context.Context, id string) (domain.ExamAttempt, error)
	SaveAttempt(ctx context.Context, attempt domain.ExamAttempt) error
}

// SettingsRepository persists user interface preferences.
type SettingsRepository interface {
	LoadTheme(ctx context.Context) (domain.Theme, error)
	SaveTheme(ctx context.Context, theme domain.Theme) error
}

// Store combines the data operations required by the application services.
type Store interface {
	SubjectRepository
	QuestionRepository
	AttemptRepository
	SettingsRepository
}
