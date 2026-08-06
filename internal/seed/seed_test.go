package seed

import (
	"context"
	"errors"
	"testing"

	"github.com/frtasoniero/learnerd/internal/service"
	"github.com/frtasoniero/learnerd/internal/storage"
)

func TestPopulateCreatesSampleDataAndGuardsExistingData(t *testing.T) {
	store, err := storage.NewStore(t.TempDir())
	if err != nil {
		t.Fatalf("NewStore() error = %v", err)
	}
	application, err := service.New(store)
	if err != nil {
		t.Fatalf("service.New() error = %v", err)
	}
	ctx := context.Background()
	if err := Populate(ctx, application, false); err != nil {
		t.Fatalf("Populate() error = %v", err)
	}
	subjects, err := application.Subjects(ctx, false)
	if err != nil {
		t.Fatalf("Subjects() error = %v", err)
	}
	questions, err := application.Questions(ctx, "", "", false)
	if err != nil {
		t.Fatalf("Questions() error = %v", err)
	}
	if len(subjects) != 3 || len(questions) != 9 {
		t.Fatalf("seeded %d subjects and %d questions, want 3 and 9", len(subjects), len(questions))
	}
	if err := Populate(ctx, application, false); !errors.Is(err, ErrExistingData) {
		t.Fatalf("second Populate() error = %v, want %v", err, ErrExistingData)
	}
}
