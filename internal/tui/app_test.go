package tui

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/frtasoniero/learnerd/internal/domain"
	"github.com/frtasoniero/learnerd/internal/service"
	"github.com/frtasoniero/learnerd/internal/storage"
)

func TestModelHomeStartsExamSetup(t *testing.T) {
	model, _ := newTestModel(t)
	next, _ := model.Update(tea.KeyMsg{Type: tea.KeyEnter})
	updated := next.(Model)
	if updated.screen != screenExamSetup {
		t.Fatalf("screen = %v, want exam setup", updated.screen)
	}
}

func TestModelSetupAdjustsQuestionCountAndDuration(t *testing.T) {
	model, _ := newTestModel(t)
	model.screen = screenExamSetup
	model.setup = newSetupState()
	model.setup.subjects = []domain.Subject{{ID: "subject-1", Name: "History"}}
	model.setup.available["subject-1"] = 20

	next, _ := model.Update(tea.KeyMsg{Type: tea.KeyTab})
	model = next.(Model)
	next, _ = model.Update(tea.KeyMsg{Type: tea.KeyRight})
	model = next.(Model)
	if got := model.setup.questionCount; got != 10 {
		t.Fatalf("question count = %d, want 10", got)
	}

	next, _ = model.Update(tea.KeyMsg{Type: tea.KeyLeft})
	model = next.(Model)
	if got := model.setup.questionCount; got != 5 {
		t.Fatalf("question count = %d, want 5", got)
	}

	next, _ = model.Update(tea.KeyMsg{Type: tea.KeyTab})
	model = next.(Model)
	next, _ = model.Update(tea.KeyMsg{Type: tea.KeyLeft})
	model = next.(Model)
	if got := model.setup.durationMinutes; got != 25 {
		t.Fatalf("duration minutes = %d, want 25", got)
	}
}

func TestModelViewRendersCenteredWorkspaceWithoutSidebar(t *testing.T) {
	model, _ := newTestModel(t)
	next, _ := model.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	model = next.(Model)
	view := model.View()

	for _, label := range []string{"Dashboard", "Take exam", "Manage questions", "Manage subjects", "Exam history", "Your study desk"} {
		if !strings.Contains(view, label) {
			t.Fatalf("View() does not contain dashboard label %q", label)
		}
	}
	if strings.Contains(view, "STUDY WORKSPACE") || strings.Contains(view, "NAVIGATION") {
		t.Fatalf("View() still renders removed sidebar content: %q", view)
	}
	if got := lipgloss.Width(view); got != 120 {
		t.Fatalf("View() width = %d, want full terminal width 120", got)
	}
	if got := lipgloss.Height(view); got != 40 {
		t.Fatalf("View() height = %d, want full terminal height 40", got)
	}
}

func TestModelQuestionPaginationBoundsRenderedItems(t *testing.T) {
	model, _ := newTestModel(t)
	model.screen = screenQuestions
	model.questions.items = testQuestions(25)
	model.questions.syncPaginator()

	firstPage := model.viewQuestions()
	if !strings.Contains(firstPage, "Record 001") || !strings.Contains(firstPage, "Record 012") || strings.Contains(firstPage, "Record 013") {
		t.Fatalf("first question page did not render the expected bounded range: %q", firstPage)
	}
	if !strings.Contains(firstPage, "25 questions  Page 1/3") {
		t.Fatalf("first question page did not render page status: %q", firstPage)
	}

	for range questionsPerPage {
		next, _ := model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("j")})
		model = next.(Model)
	}
	if model.questions.selected != questionsPerPage || model.questions.paginator.Page != 1 {
		t.Fatalf("selection after moving beyond first page = item %d, page %d; want item %d, page 1", model.questions.selected, model.questions.paginator.Page, questionsPerPage)
	}
	secondPage := model.viewQuestions()
	if !strings.Contains(secondPage, "Record 013") || strings.Contains(secondPage, "Record 001") {
		t.Fatalf("second question page did not follow the selected item: %q", secondPage)
	}
}

func TestModelSetupValidatesQuestionCount(t *testing.T) {
	model, _ := newTestModel(t)
	model.screen = screenExamSetup
	model.setup = newSetupState()
	model.setup.subjects = []domain.Subject{{ID: "subject-1", Name: "History"}}
	model.setup.available["subject-1"] = 1
	model.setup.questionCount = 0
	next, command := model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("s")})
	updated := next.(Model)
	if command != nil || updated.err == "" {
		t.Fatalf("start with zero questions = error %q, command %v; want validation error", updated.err, command)
	}
}

func TestModelResultsShowsTimeTaken(t *testing.T) {
	model, _ := newTestModel(t)
	startedAt := time.Date(2026, time.August, 6, 9, 0, 0, 0, time.UTC)
	completedAt := startedAt.Add(4*time.Minute + 12*time.Second)
	attempt := testAttempt(completedAt)
	attempt.StartedAt = startedAt
	attempt.CompletedAt = &completedAt
	attempt.CompletionReason = domain.CompletionManual
	model.screen = screenResults
	model.results = resultsState{attempt: attempt}

	if view := model.viewResults(); !strings.Contains(view, "Time taken: 04:12") {
		t.Fatalf("results view does not show elapsed completion time: %q", view)
	}
}

func TestModelResultAndHistoryFootersOmitTab(t *testing.T) {
	model, _ := newTestModel(t)
	for _, test := range []struct {
		name   string
		screen screen
	}{
		{name: "results", screen: screenResults},
		{name: "history", screen: screenHistory},
	} {
		t.Run(test.name, func(t *testing.T) {
			model.screen = test.screen
			footer := model.help.View(model.keyMap())
			if strings.Contains(footer, "tab") {
				t.Fatalf("footer contains unsupported tab hint: %q", footer)
			}
		})
	}
}

func TestModelExamAnswerAndManualSubmission(t *testing.T) {
	model, store := newTestModel(t)
	attempt := testAttempt(time.Now().Add(time.Minute))
	if err := store.SaveAttempt(context.Background(), attempt); err != nil {
		t.Fatalf("SaveAttempt() error = %v", err)
	}
	model.screen = screenExam
	model.exam = examState{attempt: attempt}

	next, command := model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("a")})
	if command == nil {
		t.Fatal("answer selection did not return a command")
	}
	model = next.(Model)
	next, _ = model.Update(command())
	model = next.(Model)
	if model.exam.attempt.Questions[0].SelectedOptionID != "option-a" {
		t.Fatalf("selected answer = %q, want option-a", model.exam.attempt.Questions[0].SelectedOptionID)
	}

	next, command = model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("s")})
	model = next.(Model)
	if command == nil || model.confirm != nil {
		t.Fatalf("answered submission should finalize immediately, command %v confirmation %#v", command, model.confirm)
	}
	next, _ = model.Update(command())
	model = next.(Model)
	if model.screen != screenResults || model.results.attempt.CompletionReason != domain.CompletionManual {
		t.Fatalf("manual submission = screen %v, reason %q", model.screen, model.results.attempt.CompletionReason)
	}
}

func TestModelExamExpirationAndResultsNavigation(t *testing.T) {
	model, store := newTestModel(t)
	attempt := testAttempt(time.Now().Add(-time.Second))
	if err := store.SaveAttempt(context.Background(), attempt); err != nil {
		t.Fatalf("SaveAttempt() error = %v", err)
	}
	model.screen = screenExam
	model.exam = examState{attempt: attempt}
	next, command := model.Update(tickMsg(time.Now()))
	if command == nil {
		t.Fatal("expired attempt did not schedule finalization")
	}
	model = next.(Model)
	next, _ = model.Update(command())
	model = next.(Model)
	if model.screen != screenResults || model.results.attempt.CompletionReason != domain.CompletionExpired {
		t.Fatalf("expired attempt = screen %v, reason %q", model.screen, model.results.attempt.CompletionReason)
	}
	next, _ = model.Update(tea.KeyMsg{Type: tea.KeyEscape})
	model = next.(Model)
	if model.screen != screenHome {
		t.Fatalf("results escape screen = %v, want home", model.screen)
	}
}

func newTestModel(t *testing.T) (Model, *storage.Store) {
	t.Helper()
	store, err := storage.NewStore(t.TempDir())
	if err != nil {
		t.Fatalf("NewStore() error = %v", err)
	}
	application, err := service.New(store)
	if err != nil {
		t.Fatalf("service.New() error = %v", err)
	}
	return New(application), store
}

func testAttempt(deadline time.Time) domain.ExamAttempt {
	return domain.ExamAttempt{
		ID:          "attempt-1",
		SubjectID:   "subject-1",
		SubjectName: "History",
		Deadline:    &deadline,
		Questions: []domain.QuestionSnapshot{{
			OriginalQuestionID: "question-1",
			Statement:          "Question",
			CorrectOptionID:    "option-a",
			Options: []domain.Option{
				{ID: "option-a", Label: "A", Text: "Correct"},
				{ID: "option-b", Label: "B", Text: "Incorrect"},
			},
		}},
	}
}

func testQuestions(count int) []domain.Question {
	questions := make([]domain.Question, count)
	for index := range questions {
		questions[index] = domain.Question{
			ID:        fmt.Sprintf("question-%03d", index+1),
			SubjectID: "subject-1",
			Statement: fmt.Sprintf("Record %03d", index+1),
		}
	}
	return questions
}
