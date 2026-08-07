package tui

import (
	"context"
	"errors"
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

func TestModelFormHelpCanBeToggled(t *testing.T) {
	model, _ := newTestModel(t)
	model.screen = screenForm
	model.form = newQuestionForm([]domain.Subject{{ID: "subject-1", Name: "History"}}, domain.Question{})
	next, command := model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("?")})
	updated := next.(Model)
	if command != nil || !updated.showHelp {
		t.Fatalf("form help state = %t command %v, want help enabled without input command", updated.showHelp, command)
	}
	if help := updated.help.View(updated.keyMap()); !strings.Contains(help, "help") {
		t.Fatalf("form help = %q, want help binding", help)
	}
}

func TestModelQuestionFormOpensWithFocusedField(t *testing.T) {
	model, _ := newTestModel(t)
	model.screen = screenQuestions
	model.questions.subjects = []domain.Subject{{ID: "subject-1", Name: "History"}}
	next, command := model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("n")})
	updated := next.(Model)
	if updated.screen != screenForm || updated.form == nil || command == nil {
		t.Fatalf("new question form = screen %v form %#v command %v, want focused form", updated.screen, updated.form, command)
	}
	if updated.form.focus != 1 {
		t.Fatalf("new question form focus = %d, want statement field", updated.form.focus)
	}

	updated.questions.items = []domain.Question{{ID: "question-1", SubjectID: "subject-1", Statement: "Question", Options: []domain.Option{{ID: "a", Label: "A", Text: "A"}, {ID: "b", Label: "B", Text: "B"}}, CorrectOptionID: "a"}}
	updated.screen = screenQuestions
	next, command = updated.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("e")})
	updated = next.(Model)
	if updated.screen != screenForm || command == nil {
		t.Fatalf("edit question form = screen %v command %v, want focused form", updated.screen, command)
	}
}

func TestModelHistoryRowsAlignColumns(t *testing.T) {
	model, _ := newTestModel(t)
	model.screen = screenHistory
	first := testAttempt(time.Now())
	first.SubjectName = "Ecology"
	completedAt := time.Now()
	first.CompletedAt = &completedAt
	first.CompletionReason = domain.CompletionManual
	second := first
	second.SubjectName = "World History"
	second.CorrectAnswers = 2
	model.history.items = []domain.ExamAttempt{first, second}
	model.history.selected = -1

	rows := strings.Split(model.viewHistory(), "\n")
	var historyRows []string
	for _, row := range rows {
		if strings.Contains(row, "Ecology") || strings.Contains(row, "World History") {
			historyRows = append(historyRows, row)
		}
	}
	if len(historyRows) != 2 {
		t.Fatalf("history rows = %#v, want two rows", historyRows)
	}
	if strings.Index(historyRows[0], "0%") != strings.Index(historyRows[1], "200%") {
		t.Fatalf("score column not aligned: %q / %q", historyRows[0], historyRows[1])
	}
	if strings.Index(historyRows[0], "completed") != strings.Index(historyRows[1], "completed") {
		t.Fatalf("status column not aligned: %q / %q", historyRows[0], historyRows[1])
	}
}

func TestModelSettingsChangesAndPersistsTheme(t *testing.T) {
	model, store := newTestModel(t)
	model.home.selected = 4
	next, command := model.Update(tea.KeyMsg{Type: tea.KeyEnter})
	model = next.(Model)
	if model.screen != screenSettings || command == nil {
		t.Fatalf("settings navigation = screen %v command %v", model.screen, command)
	}
	if message := command(); message == nil {
		t.Fatal("theme load command returned nil")
	}
	next, _ = model.Update(tea.KeyMsg{Type: tea.KeyDown})
	model = next.(Model)
	if model.settings.selected != 1 {
		t.Fatalf("theme selection = %d, want Dracula", model.settings.selected)
	}
	next, command = model.Update(tea.KeyMsg{Type: tea.KeyEnter})
	model = next.(Model)
	if model.theme != domain.ThemeDracula || command == nil {
		t.Fatalf("theme selection = %q command %v", model.theme, command)
	}
	if message := command(); message == nil {
		t.Fatal("theme save command returned nil")
	}
	reloaded, err := store.LoadTheme(context.Background())
	if err != nil || reloaded != domain.ThemeDracula {
		t.Fatalf("persisted theme = (%q, %v), want dracula", reloaded, err)
	}
}

func TestModelLoadsSavedThemeAtStartup(t *testing.T) {
	model, store := newTestModel(t)
	if err := store.SaveTheme(context.Background(), domain.ThemeGruvbox); err != nil {
		t.Fatalf("SaveTheme() error = %v", err)
	}
	application, err := service.New(store)
	if err != nil {
		t.Fatalf("service.New() error = %v", err)
	}
	model = New(application, "v0.0.0-test")
	if model.theme != domain.ThemeGruvbox {
		t.Fatalf("startup theme = %q, want %q", model.theme, domain.ThemeGruvbox)
	}
}

func TestModelHomeRoutesEachMenuSelection(t *testing.T) {
	tests := []struct {
		name       string
		selected   int
		wantScreen screen
		wantQuit   bool
	}{
		{name: "questions", selected: 1, wantScreen: screenQuestions},
		{name: "subjects", selected: 2, wantScreen: screenSubjects},
		{name: "history", selected: 3, wantScreen: screenHistory},
		{name: "settings", selected: 4, wantScreen: screenSettings},
		{name: "quit", selected: 5, wantScreen: screenHome, wantQuit: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			model, _ := newTestModel(t)
			model.home.selected = test.selected
			next, command := model.Update(tea.KeyMsg{Type: tea.KeyEnter})
			updated := next.(Model)
			if updated.screen != test.wantScreen {
				t.Fatalf("screen = %v, want %v", updated.screen, test.wantScreen)
			}
			if test.wantQuit {
				if command == nil || command() != tea.Quit() {
					t.Fatal("quit selection did not return tea.Quit")
				}
				return
			}
			if command == nil {
				t.Fatal("menu selection returned nil load command")
			}
		})
	}

	model, _ := newTestModel(t)
	next, _ := model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("k")})
	if next.(Model).home.selected != len(homeItems)-1 {
		t.Fatalf("home up selection = %d, want wrapped final item", next.(Model).home.selected)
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

func TestModelSetupAllowsOneQuestionWhenFewerThanFiveAreAvailable(t *testing.T) {
	model, _ := newTestModel(t)
	model.setup = newSetupState()
	next, _ := model.Update(setupMsg{
		subjects:  []domain.Subject{{ID: "subject-1", Name: "History"}},
		available: map[string]int{"subject-1": 1},
	})
	model = next.(Model)
	if model.setup.questionCount != 1 {
		t.Fatalf("question count = %d, want 1", model.setup.questionCount)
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

func TestModelStartExamValidatesEverySetupConstraint(t *testing.T) {
	model, _ := newTestModel(t)
	model.setup = newSetupState()
	next, command := model.startExam()
	model = next.(Model)
	if command != nil || model.err != "Create a subject with active questions before starting an exam." {
		t.Fatalf("start without subject = error %q command %v", model.err, command)
	}
	model.setup.subjects = []domain.Subject{{ID: "subject-1", Name: "History"}}
	model.setup.available = map[string]int{"subject-1": 10}
	model.setup.questionCount = 1
	model.err = ""
	next, command = model.startExam()
	model = next.(Model)
	if command == nil || model.err != "" {
		t.Fatalf("start one-question exam = error %q command %v", model.err, command)
	}
	model.setup.questionCount = 5
	model.setup.durationMinutes = 1
	next, command = model.startExam()
	model = next.(Model)
	if command != nil || model.err != "Duration must be a multiple of 5 minutes." {
		t.Fatalf("start invalid duration = error %q command %v", model.err, command)
	}
	model.setup.durationMinutes = 0
	model.setup.available["subject-1"] = 0
	next, command = model.startExam()
	model = next.(Model)
	if command != nil || !strings.Contains(model.err, "has only 0 active question") {
		t.Fatalf("start insufficient questions = error %q command %v", model.err, command)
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

func TestModelExamProgressTracksAnsweredQuestionsNotPosition(t *testing.T) {
	model, _ := newTestModel(t)
	attempt := testAttempt(time.Now().Add(time.Minute))
	attempt.Questions = append(attempt.Questions, attempt.Questions[0], attempt.Questions[0], attempt.Questions[0], attempt.Questions[0])
	attempt.Questions[0].SelectedOptionID = "option-a"
	model.screen = screenExam
	model.exam = examState{attempt: attempt, questionIndex: 4}

	view := model.viewExam()
	if !strings.Contains(view, "20%") || strings.Contains(view, "100%") {
		t.Fatalf("exam progress = %q, want 20%% after one answer regardless of position", view)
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

func TestModelAppliesLoadedDataMessagesAndErrors(t *testing.T) {
	model, _ := newTestModel(t)
	next, _ := model.Update(dashboardMsg{dashboard: service.Dashboard{ActiveSubjects: 2, ActiveQuestions: 7, CompletedExams: 3}})
	model = next.(Model)
	if model.home.dashboard != (service.Dashboard{ActiveSubjects: 2, ActiveQuestions: 7, CompletedExams: 3}) {
		t.Fatalf("dashboard message state = %#v", model.home.dashboard)
	}

	model.subjects.selected = 4
	next, _ = model.Update(subjectsMsg{items: []domain.Subject{{ID: "subject-1", Name: "History"}, {ID: "subject-2", Name: "Science"}}, archived: true})
	model = next.(Model)
	if !model.subjects.archived || model.subjects.selected != 1 || len(model.subjects.items) != 2 {
		t.Fatalf("subjects message state = %#v", model.subjects)
	}

	model.questions.selected = 20
	next, _ = model.Update(questionsMsg{
		archived: true,
		items:    testQuestions(13),
		subjects: []domain.Subject{{ID: "subject-1", Name: "History"}},
	})
	model = next.(Model)
	if !model.questions.archived || model.questions.selected != 12 || model.questions.paginator.TotalPages != 2 {
		t.Fatalf("questions message state = %#v", model.questions)
	}

	next, _ = model.Update(setupMsg{subjects: []domain.Subject{{ID: "subject-1", Name: "History"}}, available: map[string]int{"subject-1": 10}})
	model = next.(Model)
	if len(model.setup.subjects) != 1 || model.setup.available["subject-1"] != 10 {
		t.Fatalf("setup message state = %#v", model.setup)
	}

	attempt := testAttempt(time.Now())
	model.history.selected = 5
	next, _ = model.Update(attemptsMsg{items: []domain.ExamAttempt{attempt}})
	model = next.(Model)
	if len(model.history.items) != 1 || model.history.selected != 0 {
		t.Fatalf("attempts message state = %#v", model.history)
	}

	next, _ = model.Update(dashboardMsg{err: errors.New("store unavailable")})
	model = next.(Model)
	if !strings.Contains(model.err, "store unavailable") {
		t.Fatalf("dashboard error = %q, want user-facing error", model.err)
	}
}

func TestModelArchivesSubjectThroughConfirmation(t *testing.T) {
	ctx := context.Background()
	model, _ := newTestModel(t)
	subject, err := model.service.CreateSubject(ctx, "History", "")
	if err != nil {
		t.Fatalf("CreateSubject() error = %v", err)
	}
	model.screen = screenSubjects
	model.subjects.items = []domain.Subject{subject}

	next, command := model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("a")})
	model = next.(Model)
	if command != nil || model.confirm == nil || model.confirm.action != confirmArchiveSubject {
		t.Fatalf("archive prompt = command %v confirmation %#v, want subject confirmation", command, model.confirm)
	}
	next, command = model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("n")})
	model = next.(Model)
	if command != nil || model.confirm != nil {
		t.Fatalf("cancel archive = command %v confirmation %#v, want cleared confirmation", command, model.confirm)
	}

	next, _ = model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("a")})
	model = next.(Model)
	next, command = model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("y")})
	model = next.(Model)
	if command == nil || model.confirm != nil {
		t.Fatalf("confirm archive = command %v confirmation %#v, want archive command", command, model.confirm)
	}
	next, _ = model.Update(command())
	model = next.(Model)
	if model.screen != screenSubjects || model.status != "Subject saved." || model.err != "" {
		t.Fatalf("archive result state = screen %v status %q error %q", model.screen, model.status, model.err)
	}
}

func TestModelQuestionPreviewAndHistoryNavigation(t *testing.T) {
	model, _ := newTestModel(t)
	question := domain.Question{
		ID:              "question-1",
		SubjectID:       "subject-1",
		Statement:       "Which year?",
		Options:         []domain.Option{{ID: "option-a", Label: "A", Text: "1776"}, {ID: "option-b", Label: "B", Text: "1789"}},
		CorrectOptionID: "option-a",
	}
	model.screen = screenQuestions
	model.questions.items = []domain.Question{question}
	next, _ := model.Update(tea.KeyMsg{Type: tea.KeyEnter})
	model = next.(Model)
	if model.screen != screenQuestionPreview || model.preview.Statement != question.Statement {
		t.Fatalf("question preview state = screen %v question %#v", model.screen, model.preview)
	}
	if view := model.viewQuestionPreview(); !strings.Contains(view, "A. 1776") || !strings.Contains(view, "[correct answer]") {
		t.Fatalf("question preview = %q, want correct answer indicator", view)
	}

	next, command := model.Update(tea.KeyMsg{Type: tea.KeyEscape})
	model = next.(Model)
	if model.screen != screenQuestions || command == nil {
		t.Fatalf("preview escape = screen %v command %v, want questions reload", model.screen, command)
	}

	attempt := testAttempt(time.Now())
	completedAt := time.Now()
	attempt.CompletedAt = &completedAt
	attempt.CompletionReason = domain.CompletionManual
	model.screen = screenHistory
	model.history.items = []domain.ExamAttempt{attempt}
	next, _ = model.Update(tea.KeyMsg{Type: tea.KeyEnter})
	model = next.(Model)
	if model.screen != screenResults || model.results.returnScreen != screenHistory {
		t.Fatalf("history enter = screen %v return screen %v", model.screen, model.results.returnScreen)
	}
	next, command = model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("b")})
	model = next.(Model)
	if model.screen != screenHistory || command == nil {
		t.Fatalf("history review back = screen %v command %v, want history reload", model.screen, command)
	}
}

func TestModelSubjectEnterPreviewsAndEEdits(t *testing.T) {
	model, _ := newTestModel(t)
	subject := domain.Subject{ID: "subject-1", Name: "History", Description: "World history"}
	model.screen = screenSubjects
	model.subjects.items = []domain.Subject{subject}

	next, command := model.Update(tea.KeyMsg{Type: tea.KeyEnter})
	model = next.(Model)
	if model.screen != screenSubjectPreview || model.subjectPreview.Name != subject.Name || command != nil {
		t.Fatalf("subject enter = screen %v preview %#v command %v, want preview", model.screen, model.subjectPreview, command)
	}
	if view := model.viewSubjectPreview(); !strings.Contains(view, "World history") || !strings.Contains(view, "Active") {
		t.Fatalf("subject preview = %q, want subject information", view)
	}

	next, command = model.Update(tea.KeyMsg{Type: tea.KeyEscape})
	model = next.(Model)
	if model.screen != screenSubjects || command == nil {
		t.Fatalf("subject preview escape = screen %v command %v, want subjects reload", model.screen, command)
	}
	next, command = model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("e")})
	model = next.(Model)
	if model.screen != screenForm || model.form == nil || command == nil {
		t.Fatalf("subject e = screen %v form %#v command %v, want editor", model.screen, model.form, command)
	}
}

func TestModelHistoryResumesInProgressAttempt(t *testing.T) {
	model, _ := newTestModel(t)
	attempt := testAttempt(time.Now().Add(10 * time.Minute))
	attempt.Questions = append(attempt.Questions, domain.QuestionSnapshot{
		OriginalQuestionID: "question-2",
		Statement:          "Second question",
		CorrectOptionID:    "option-a",
		Options:            attempt.Questions[0].Options,
	})
	attempt.Questions[0].SelectedOptionID = "option-a"
	model.screen = screenHistory
	model.history.items = []domain.ExamAttempt{attempt}

	next, command := model.Update(tea.KeyMsg{Type: tea.KeyEnter})
	model = next.(Model)
	if model.screen != screenExam || command == nil {
		t.Fatalf("resume in-progress attempt = screen %v command %v, want exam screen and tick command", model.screen, command)
	}
	if model.exam.attempt.ID != attempt.ID || model.exam.questionIndex != 1 {
		t.Fatalf("resume in-progress attempt state = %#v, want question index 1", model.exam)
	}
}

func TestModelHistoryResumeFinalizesExpiredAttempt(t *testing.T) {
	model, store := newTestModel(t)
	attempt := testAttempt(time.Now().Add(-time.Minute))
	if err := store.SaveAttempt(context.Background(), attempt); err != nil {
		t.Fatalf("SaveAttempt() error = %v", err)
	}
	model.screen = screenHistory
	model.history.items = []domain.ExamAttempt{attempt}

	next, command := model.Update(tea.KeyMsg{Type: tea.KeyEnter})
	model = next.(Model)
	if model.screen != screenHistory || command == nil {
		t.Fatalf("resume expired attempt = screen %v command %v, want finalize command", model.screen, command)
	}
	next, _ = model.Update(command())
	model = next.(Model)
	if model.screen != screenResults || model.results.attempt.CompletionReason != domain.CompletionExpired {
		t.Fatalf("resume expired attempt finalize = %#v, want expired results", model.results)
	}
}

func TestModelViewsRenderMeaningfulScreenState(t *testing.T) {
	model, _ := newTestModel(t)
	model.width = 120
	model.height = 40
	model.screen = screenSubjects
	if view := model.View(); !strings.Contains(view, "No subjects here yet.") {
		t.Fatalf("subjects view = %q, want empty-state message", view)
	}
	model.screen = screenExamSetup
	model.setup = newSetupState()
	if view := model.View(); !strings.Contains(view, "No active subjects are available.") {
		t.Fatalf("setup view = %q, want empty-state message", view)
	}
	model.screen = screenExam
	model.exam = examState{attempt: testAttempt(time.Now().Add(time.Minute))}
	if view := model.View(); !strings.Contains(view, "Question 1 of 1") || !strings.Contains(view, "A. Correct") {
		t.Fatalf("exam view = %q, want question and options", view)
	}
	model.exam.navigator = true
	if view := model.View(); !strings.Contains(view, "Question navigator") || !strings.Contains(view, "1. unanswered") {
		t.Fatalf("navigator view = %q, want navigator state", view)
	}
	model.screen = screenHistory
	if view := model.View(); !strings.Contains(view, "No exam attempts yet.") {
		t.Fatalf("history view = %q, want empty-state message", view)
	}
	model.width = minimumWorkspaceWidth - 1
	if view := model.View(); !strings.Contains(view, "Terminal is too small") {
		t.Fatalf("small terminal view = %q, want resize warning", view)
	}
}

func TestTUIHelpersCoverBoundaryBehavior(t *testing.T) {
	setup := setupState{
		subjects:      []domain.Subject{{ID: "subject-1"}},
		available:     map[string]int{"subject-1": 13},
		questionCount: 20,
	}
	setup.normalizeQuestionCount()
	if setup.questionCount != 10 || setup.maximumQuestionCount() != 10 {
		t.Fatalf("normalized setup = %#v, want question count 10", setup)
	}
	setup.adjustQuestionCount(-1)
	if setup.questionCount != 5 {
		t.Fatalf("adjusted question count = %d, want 5", setup.questionCount)
	}
	setup.adjustQuestionCount(-1)
	if setup.questionCount != 1 {
		t.Fatalf("adjusted question count = %d, want 1", setup.questionCount)
	}

	if formatDuration(0) != "untimed" || formatDuration(-time.Second) != "00:00" || formatDuration(65*time.Second) != "01:05" {
		t.Fatal("formatDuration() returned unexpected values")
	}
	if compact("  one   two three  ", 7) != "one ..." || compact("short", 10) != "short" {
		t.Fatal("compact() returned unexpected values")
	}
	if clampIndex(-1, 2) != 0 || clampIndex(3, 2) != 1 || wrapIndex(-1, 2) != 1 || wrapIndex(3, 2) != 1 {
		t.Fatal("index helpers returned unexpected values")
	}
	if progressLine(0, 0) != "" || !strings.Contains(progressLine(1, 2), "██████████") || !strings.Contains(progressLine(1, 2), "50%") || boolLabel(true) != "On" || boolLabel(false) != "Off" {
		t.Fatal("display helpers returned unexpected values")
	}
	question := testAttempt(time.Now()).Questions[0]
	if id, found := answerForKey(question, "1"); !found || id != "option-a" {
		t.Fatalf("answerForKey() = (%q, %t), want option-a", id, found)
	}
	if _, found := answerForKey(question, "z"); found || unansweredCount(domain.ExamAttempt{Questions: []domain.QuestionSnapshot{question}}) != 1 {
		t.Fatal("answer helpers returned unexpected values")
	}
	if _, ok := selectedSubject(subjectState{}); ok {
		t.Fatal("selectedSubject() empty state returned an item")
	}
	if preview := previewAttempt(domain.Question{ID: "question-1", Statement: "Preview"}); preview.Questions[0].Statement != "Preview" {
		t.Fatalf("previewAttempt() = %#v", preview)
	}
}

func TestModelCommandsLoadCreateAndArchiveStudyData(t *testing.T) {
	ctx := context.Background()
	model, _ := newTestModel(t)
	subject, err := model.service.CreateSubject(ctx, "History", "")
	if err != nil {
		t.Fatalf("CreateSubject() error = %v", err)
	}
	for index := 0; index < 5; index++ {
		if _, err := createModelQuestion(ctx, model, subject.ID, index); err != nil {
			t.Fatalf("createModelQuestion(%d) error = %v", index, err)
		}
	}

	if message, ok := model.Init()().(dashboardMsg); !ok || message.err != nil || message.dashboard.ActiveQuestions != 5 {
		t.Fatalf("Init() message = %#v, want dashboard with five active questions", message)
	}
	loadedSubjects, ok := model.loadSubjectsCmd(false)().(subjectsMsg)
	if !ok || loadedSubjects.err != nil || len(loadedSubjects.items) != 1 {
		t.Fatalf("loadSubjectsCmd() = %#v, want one active subject", loadedSubjects)
	}
	loadedQuestions, ok := model.loadQuestionsCmd()().(questionsMsg)
	if !ok || loadedQuestions.err != nil || len(loadedQuestions.items) != 5 || len(loadedQuestions.subjects) != 1 {
		t.Fatalf("loadQuestionsCmd() = %#v, want five questions and one subject", loadedQuestions)
	}
	loadedSetup, ok := model.loadSetupCmd()().(setupMsg)
	if !ok || loadedSetup.err != nil || loadedSetup.available[subject.ID] != 5 {
		t.Fatalf("loadSetupCmd() = %#v, want five available questions", loadedSetup)
	}

	model.setup = newSetupState()
	model.setup.subjects = loadedSetup.subjects
	model.setup.available = loadedSetup.available
	next, command := model.startExam()
	model = next.(Model)
	if command == nil {
		t.Fatal("startExam() returned nil command")
	}
	created, ok := command().(attemptCreatedMsg)
	if !ok || created.err != nil || len(created.attempt.Questions) != 5 {
		t.Fatalf("createAttemptCmd() = %#v, want five-question attempt", created)
	}
	if message, ok := model.loadAttemptsCmd()().(attemptsMsg); !ok || message.err != nil || len(message.items) != 1 {
		t.Fatalf("loadAttemptsCmd() = %#v, want one attempt", message)
	}

	questionID := loadedQuestions.items[0].ID
	archivedQuestion, ok := model.archiveQuestionCmd(questionID)().(questionSavedMsg)
	if !ok || archivedQuestion.err != nil {
		t.Fatalf("archiveQuestionCmd() = %#v", archivedQuestion)
	}
	restoredQuestion, ok := model.restoreQuestionCmd(questionID)().(questionSavedMsg)
	if !ok || restoredQuestion.err != nil {
		t.Fatalf("restoreQuestionCmd() = %#v", restoredQuestion)
	}
	blockedSubject, ok := model.archiveSubjectCmd(subject.ID)().(subjectSavedMsg)
	if !ok || !errors.Is(blockedSubject.err, service.ErrSubjectHasActiveQuestions) {
		t.Fatalf("archiveSubjectCmd() with active questions = %#v, want %v", blockedSubject, service.ErrSubjectHasActiveQuestions)
	}
	for _, question := range loadedQuestions.items {
		result, ok := model.archiveQuestionCmd(question.ID)().(questionSavedMsg)
		if !ok || result.err != nil {
			t.Fatalf("archiveQuestionCmd(%s) = %#v", question.ID, result)
		}
	}
	archivedSubject, ok := model.archiveSubjectCmd(subject.ID)().(subjectSavedMsg)
	if !ok || archivedSubject.err != nil {
		t.Fatalf("archiveSubjectCmd() = %#v", archivedSubject)
	}
	restoredSubject, ok := model.restoreSubjectCmd(subject.ID)().(subjectSavedMsg)
	if !ok || restoredSubject.err != nil {
		t.Fatalf("restoreSubjectCmd() = %#v", restoredSubject)
	}
}

func TestModelSubjectAndQuestionManagementKeys(t *testing.T) {
	model, _ := newTestModel(t)
	model.screen = screenSubjects
	model.subjects.items = []domain.Subject{{ID: "subject-1", Name: "History"}, {ID: "subject-2", Name: "Science"}}
	next, _ := model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("k")})
	model = next.(Model)
	if model.subjects.selected != 1 {
		t.Fatalf("subject up selection = %d, want wrapped selection 1", model.subjects.selected)
	}
	next, command := model.Update(tea.KeyMsg{Type: tea.KeyTab})
	model = next.(Model)
	if !model.subjects.archived || model.subjects.selected != 0 || command == nil {
		t.Fatalf("subject tab state = %#v command %v", model.subjects, command)
	}
	next, _ = model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("n")})
	model = next.(Model)
	if model.screen != screenForm || model.form == nil || model.form.kind != formSubject {
		t.Fatalf("new subject form state = screen %v form %#v", model.screen, model.form)
	}
	next, _ = model.Update(tea.KeyMsg{Type: tea.KeyEscape})
	model = next.(Model)
	if model.screen != screenSubjects {
		t.Fatalf("subject form escape screen = %v, want subjects", model.screen)
	}

	model.screen = screenQuestions
	next, _ = model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("n")})
	model = next.(Model)
	if model.err != "Create an active subject before adding questions." {
		t.Fatalf("new question without subject error = %q", model.err)
	}
	model.err = ""
	model.questions.subjects = []domain.Subject{{ID: "subject-1", Name: "History"}}
	model.questions.items = testQuestions(13)
	model.questions.syncPaginator()
	next, _ = model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("l")})
	model = next.(Model)
	if model.questions.paginator.Page != 1 || model.questions.selected != 12 {
		t.Fatalf("question next page state = %#v", model.questions)
	}
	next, _ = model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("h")})
	model = next.(Model)
	if model.questions.paginator.Page != 0 || model.questions.selected != 0 {
		t.Fatalf("question previous page state = %#v", model.questions)
	}
	next, command = model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("f")})
	model = next.(Model)
	if model.questions.subjectIndex != 1 || command == nil {
		t.Fatalf("question filter state = %#v command %v", model.questions, command)
	}
	next, command = model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("/")})
	model = next.(Model)
	if !model.questions.searching || command == nil {
		t.Fatalf("question search state = %#v command %v", model.questions, command)
	}
	next, command = model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("x")})
	model = next.(Model)
	if model.questions.query != "x" || command == nil {
		t.Fatalf("question search query = %q command %v", model.questions.query, command)
	}
	next, command = model.Update(tea.KeyMsg{Type: tea.KeyEscape})
	model = next.(Model)
	if model.questions.searching || command == nil {
		t.Fatalf("question search escape state = %#v command %v", model.questions, command)
	}
	next, _ = model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("n")})
	model = next.(Model)
	if model.screen != screenForm || model.form == nil || model.form.kind != formQuestion {
		t.Fatalf("new question form state = screen %v form %#v", model.screen, model.form)
	}
}

func TestModelSetupHistoryResultsAndExamNavigationKeys(t *testing.T) {
	model, _ := newTestModel(t)
	model.screen = screenExamSetup
	model.setup = newSetupState()
	model.setup.subjects = []domain.Subject{{ID: "subject-1", Name: "History"}, {ID: "subject-2", Name: "Science"}}
	model.setup.available = map[string]int{"subject-1": 10, "subject-2": 5}
	next, _ := model.Update(tea.KeyMsg{Type: tea.KeyRight})
	model = next.(Model)
	if model.setup.selectedSubject != 1 || model.setup.questionCount != 5 {
		t.Fatalf("setup subject change = %#v", model.setup)
	}
	model.setup.focus = 1
	next, _ = model.Update(tea.KeyMsg{Type: tea.KeyRight})
	model = next.(Model)
	if model.setup.questionCount != 5 {
		t.Fatalf("setup question count = %d, want capped 5", model.setup.questionCount)
	}
	model.setup.focus = 2
	next, _ = model.Update(tea.KeyMsg{Type: tea.KeyLeft})
	model = next.(Model)
	if model.setup.durationMinutes != 25 {
		t.Fatalf("setup duration = %d, want 25", model.setup.durationMinutes)
	}
	model.setup.focus = 3
	next, _ = model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(" ")})
	model = next.(Model)
	if model.setup.randomizeQuestions {
		t.Fatal("setup randomize questions remained enabled after toggle")
	}
	next, _ = model.Update(tea.KeyMsg{Type: tea.KeyEscape})
	model = next.(Model)
	if model.screen != screenHome {
		t.Fatalf("setup escape screen = %v, want home", model.screen)
	}

	first := testAttempt(time.Now())
	second := testAttempt(time.Now())
	second.ID = "attempt-2"
	model.screen = screenHistory
	model.history.items = []domain.ExamAttempt{first, second}
	next, _ = model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("k")})
	model = next.(Model)
	if model.history.selected != 1 {
		t.Fatalf("history up selection = %d, want wrapped selection 1", model.history.selected)
	}
	next, command := model.Update(tea.KeyMsg{Type: tea.KeyEscape})
	model = next.(Model)
	if model.screen != screenHome || command == nil {
		t.Fatalf("history escape state = screen %v command %v", model.screen, command)
	}

	first.Questions = append(first.Questions, first.Questions[0])
	model.screen = screenResults
	model.results = resultsState{attempt: first, returnScreen: screenHome}
	next, _ = model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("n")})
	model = next.(Model)
	if model.results.reviewIndex != 1 {
		t.Fatalf("results next review index = %d, want 1", model.results.reviewIndex)
	}

	model.screen = screenExam
	model.exam = examState{attempt: first}
	next, _ = model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("g")})
	model = next.(Model)
	if !model.exam.navigator || model.exam.navigatorIndex != 0 {
		t.Fatalf("exam navigator state = %#v", model.exam)
	}
	next, _ = model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("j")})
	model = next.(Model)
	next, _ = model.Update(tea.KeyMsg{Type: tea.KeyEnter})
	model = next.(Model)
	if model.exam.navigator || model.exam.questionIndex != 1 {
		t.Fatalf("exam navigator selection = %#v", model.exam)
	}
	next, command = model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("s")})
	model = next.(Model)
	if command != nil || model.confirm == nil || model.confirm.action != confirmSubmitExam {
		t.Fatalf("exam submit prompt = command %v confirmation %#v", command, model.confirm)
	}
}

func TestModelViewsRenderPopulatedStudyAndReviewStates(t *testing.T) {
	model, _ := newTestModel(t)
	model.width = 120
	model.height = 40
	model.screen = screenSubjects
	model.subjects = subjectState{items: []domain.Subject{{ID: "subject-1", Name: "History", Description: "World events"}}}
	if view := model.View(); !strings.Contains(view, "Active subjects") || !strings.Contains(view, "World events") {
		t.Fatalf("active subjects view = %q", view)
	}
	model.subjects.archived = true
	if view := model.View(); !strings.Contains(view, "Archived subjects") {
		t.Fatalf("archived subjects view = %q", view)
	}

	model.screen = screenQuestions
	model.questions.items = testQuestions(1)
	model.questions.subjects = []domain.Subject{{ID: "subject-1", Name: "History"}}
	model.questions.subjectIndex = 1
	model.questions.query = "record"
	model.questions.syncPaginator()
	if view := model.View(); !strings.Contains(view, "Filter: History") || !strings.Contains(view, "Search: record") {
		t.Fatalf("questions view = %q", view)
	}

	model.screen = screenExamSetup
	model.setup = newSetupState()
	model.setup.subjects = []domain.Subject{{ID: "subject-1", Name: "History"}}
	model.setup.available = map[string]int{"subject-1": 10}
	model.setup.randomizeOptions = false
	if view := model.View(); !strings.Contains(view, "History (10 active questions)") || !strings.Contains(view, "Randomize options:") || !strings.Contains(view, "Off") {
		t.Fatalf("setup view = %q", view)
	}

	base := testAttempt(time.Now())
	base.Questions = []domain.QuestionSnapshot{
		{Statement: "Correct", CorrectOptionID: "option-a", SelectedOptionID: "option-a", Options: base.Questions[0].Options},
		{Statement: "Incorrect", CorrectOptionID: "option-a", SelectedOptionID: "option-b", Options: base.Questions[0].Options},
		{Statement: "Unanswered", CorrectOptionID: "option-a", Explanation: "Read the explanation", Options: base.Questions[0].Options},
	}
	base.CorrectAnswers = 1
	base.IncorrectAnswers = 1
	base.UnansweredQuestions = 1
	model.screen = screenResults
	model.results = resultsState{attempt: base}
	for index, label := range []string{"[your answer, correct]", "[your answer, incorrect]", "No answer selected."} {
		model.results.reviewIndex = index
		view := model.View()
		if !strings.Contains(view, label) {
			t.Fatalf("result view %d = %q, want %q", index, view, label)
		}
	}
	if view := model.View(); !strings.Contains(view, "Explanation") || !strings.Contains(view, "Read the explanation") {
		t.Fatalf("unanswered result view = %q", view)
	}

	model.screen = screenHistory
	base.CreatedAt = time.Date(2026, time.August, 6, 9, 0, 0, 0, time.UTC)
	base.SubjectName = "History"
	base.CompletionReason = domain.CompletionManual
	model.history.items = []domain.ExamAttempt{base}
	if view := model.View(); !strings.Contains(view, "Exam history") || !strings.Contains(view, "History") {
		t.Fatalf("history view = %q", view)
	}
}

func TestModelScreenMetadataAndHelp(t *testing.T) {
	model, _ := newTestModel(t)
	for _, test := range []struct {
		screen    screen
		wantTitle string
		wantCrumb string
		wantKey   string
	}{
		{screenHome, "Dashboard", "Home  ·  v0.0.0-test", "navigate"},
		{screenSubjects, "Subjects", "Home / Subjects", "new"},
		{screenQuestions, "Question bank", "Home / Questions", "page"},
		{screenExamSetup, "New exam", "Home / Take exam", "begin"},
		{screenExam, "Learnerd", "Exam in progress", "navigator"},
		{screenResults, "Exam results", "Results", "review"},
		{screenQuestionPreview, "Question preview", "Home / Questions", "back"},
		{screenSubjectPreview, "Subject preview", "Home / Subjects", "back"},
		{screenHistory, "Exam history", "Home / History", "review"},
		{screenForm, "Editor", "Editor", "save"},
	} {
		t.Run(test.wantTitle, func(t *testing.T) {
			model.screen = test.screen
			if model.pageTitle() != test.wantTitle || model.breadcrumb() != test.wantCrumb {
				t.Fatalf("screen metadata = (%q, %q), want (%q, %q)", model.pageTitle(), model.breadcrumb(), test.wantTitle, test.wantCrumb)
			}
			if help := model.help.View(model.keyMap()); !strings.Contains(help, test.wantKey) {
				t.Fatalf("help = %q, want %q", help, test.wantKey)
			}
			if groups := model.keyMap().FullHelp(); len(groups) != 1 || len(groups[0]) == 0 {
				t.Fatalf("FullHelp() = %#v, want one non-empty group", groups)
			}
		})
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
	return New(application, "v0.0.0-test"), store
}

func createModelQuestion(ctx context.Context, model Model, subjectID string, index int) (domain.Question, error) {
	first, err := model.service.NewOption("A", "Correct")
	if err != nil {
		return domain.Question{}, err
	}
	second, err := model.service.NewOption("B", "Incorrect")
	if err != nil {
		return domain.Question{}, err
	}
	return model.service.CreateQuestion(ctx, domain.Question{
		SubjectID:       subjectID,
		Statement:       fmt.Sprintf("Question %d", index+1),
		Options:         []domain.Option{first, second},
		CorrectOptionID: first.ID,
	})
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
