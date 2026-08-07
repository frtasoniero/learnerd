package tui

import (
	"errors"
	"strconv"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/frtasoniero/learnerd/internal/domain"
)

type optionFactory struct {
	nextID int
	err    error
}

func (f *optionFactory) NewOption(label, text string) (domain.Option, error) {
	if f.err != nil {
		return domain.Option{}, f.err
	}
	f.nextID++
	return domain.Option{ID: "option-" + strconv.Itoa(f.nextID), Label: label, Text: text}, nil
}

func TestQuestionFormBuildsNewQuestionWithStableOptions(t *testing.T) {
	subjects := []domain.Subject{{ID: "subject-1", Name: "History"}}
	form := newQuestionForm(subjects, domain.Question{})
	form.statement.SetValue("  Which year?  ")
	form.explanation.SetValue("  A short explanation.  ")
	form.options[0].SetValue("  1776  ")
	form.options[1].SetValue("  1789  ")
	form.correct = 1

	factory := &optionFactory{}
	question, err := form.toQuestion(factory)
	if err != nil {
		t.Fatalf("toQuestion() error = %v", err)
	}
	if question.SubjectID != "subject-1" || question.Statement != "Which year?" || question.Explanation != "A short explanation." {
		t.Fatalf("toQuestion() = %#v, want trimmed question fields", question)
	}
	if len(question.Options) != 2 || question.Options[0] != (domain.Option{ID: "option-1", Label: "A", Text: "1776"}) || question.Options[1] != (domain.Option{ID: "option-2", Label: "B", Text: "1789"}) {
		t.Fatalf("toQuestion() options = %#v, want generated stable options", question.Options)
	}
	if question.CorrectOptionID != "option-2" {
		t.Fatalf("toQuestion() correct option = %q, want option-2", question.CorrectOptionID)
	}
}

func TestQuestionFormPreservesExistingOptionsAndReportsConversionErrors(t *testing.T) {
	subjects := []domain.Subject{{ID: "subject-1", Name: "History"}}
	original := domain.Question{
		ID:        "question-1",
		SubjectID: "subject-1",
		Statement: "Original",
		Options: []domain.Option{
			{ID: "option-a", Label: "A", Text: "First"},
			{ID: "option-b", Label: "B", Text: "Second"},
		},
		CorrectOptionID: "option-a",
	}
	form := newQuestionForm(subjects, original)
	form.statement.SetValue("Updated")
	form.options[0].SetValue("First updated")
	question, err := form.toQuestion(&optionFactory{})
	if err != nil {
		t.Fatalf("toQuestion() existing question error = %v", err)
	}
	if question.ID != original.ID || question.Options[0].ID != "option-a" || question.Options[1].ID != "option-b" {
		t.Fatalf("toQuestion() = %#v, want existing identities preserved", question)
	}

	emptySubjects := newQuestionForm(nil, domain.Question{})
	if _, err := emptySubjects.toQuestion(&optionFactory{}); err == nil {
		t.Fatal("toQuestion() without subjects error = nil, want error")
	}

	form = newQuestionForm(subjects, domain.Question{})
	form.options[0].SetValue("First")
	form.options[1].SetValue("Second")
	if _, err := form.toQuestion(&optionFactory{err: errors.New("id unavailable")}); err == nil {
		t.Fatal("toQuestion() option factory error = nil, want error")
	}
}

func TestQuestionFormEditsOptionsAndSelection(t *testing.T) {
	model, _ := newTestModel(t)
	model.screen = screenForm
	model.form = newQuestionForm(
		[]domain.Subject{{ID: "subject-1", Name: "History"}, {ID: "subject-2", Name: "Science"}},
		domain.Question{SubjectID: "subject-1"},
	)

	next, _ := model.updateForm(tea.KeyMsg{Type: tea.KeyF2})
	model = next.(Model)
	if len(model.form.options) != 3 || model.form.focus != 3 {
		t.Fatalf("F2 form state = %#v, want three options focused on the correct selector", model.form)
	}
	model.form.correct = 2
	next, _ = model.updateForm(tea.KeyMsg{Type: tea.KeyF3})
	model = next.(Model)
	if len(model.form.options) != 2 || model.form.correct != 1 {
		t.Fatalf("F3 form state = %#v, want two options with clamped correct answer", model.form)
	}

	model.form.focus = 0
	next, _ = model.updateForm(tea.KeyMsg{Type: tea.KeyRight})
	model = next.(Model)
	if model.form.question.SubjectID != "subject-2" {
		t.Fatalf("right subject selector = %q, want subject-2", model.form.question.SubjectID)
	}
	model.form.focus = model.form.correctField()
	model.form.correct = 0
	next, _ = model.updateForm(tea.KeyMsg{Type: tea.KeyRight})
	model = next.(Model)
	if model.form.correct != 1 {
		t.Fatalf("right correct selector = %d, want 1", model.form.correct)
	}

	next, _ = model.updateForm(tea.KeyMsg{Type: tea.KeyEscape})
	model = next.(Model)
	if model.screen != screenQuestions || model.form != nil {
		t.Fatalf("escape form state = screen %v, form %#v; want questions with nil form", model.screen, model.form)
	}
}

func TestSubjectFormSaveResizeAndView(t *testing.T) {
	model, _ := newTestModel(t)
	model.screen = screenForm
	model.form = newSubjectForm(domain.Subject{})
	model.form.name.SetValue("  Biology  ")
	model.form.description.SetValue("  Life science  ")
	model.form.resize(40)
	if model.form.name.Width != 40 || model.form.description.Width() > 40 {
		t.Fatalf("resize() widths = (%d, %d), want input width 40 and bounded textarea width", model.form.name.Width, model.form.description.Width())
	}
	if view := model.form.view(); !strings.Contains(view, "Name:") || !strings.Contains(view, "Description:") {
		t.Fatalf("subject form view = %q, want subject fields", view)
	}
	if view := model.form.view(); !strings.Contains(view, "Description:\n") {
		t.Fatalf("subject form view = %q, want description label above textarea", view)
	}

	next, command := model.updateForm(tea.KeyMsg{Type: tea.KeyCtrlS})
	if command == nil {
		t.Fatal("Ctrl+S returned nil command")
	}
	model = next.(Model)
	message := command()
	saved, ok := message.(subjectSavedMsg)
	if !ok {
		t.Fatalf("save command message = %T, want subjectSavedMsg", message)
	}
	if saved.err != nil || saved.subject.Name != "Biology" || saved.subject.Description != "Life science" {
		t.Fatalf("subjectSavedMsg = %#v, want trimmed saved subject", saved)
	}
}

func TestQuestionFormViewAndOptionLabels(t *testing.T) {
	form := newQuestionForm([]domain.Subject{{ID: "subject-1", Name: "History"}}, domain.Question{SubjectID: "subject-1"})
	if view := form.view(); !strings.Contains(view, "Statement:") || !strings.Contains(view, "Correct option") {
		t.Fatalf("question form view = %q, want question fields", view)
	}
	if optionLabel(0) != "A" || optionLabel(25) != "Z" || optionLabel(26) != "27" {
		t.Fatalf("optionLabel() returned unexpected labels")
	}
}

func TestQuestionFormFocusInputAndResize(t *testing.T) {
	model, _ := newTestModel(t)
	model.screen = screenForm
	model.form = newQuestionForm([]domain.Subject{{ID: "subject-1", Name: "History"}}, domain.Question{SubjectID: "subject-1"})
	model.form.focus = 1
	_ = model.form.focusField()
	next, _ := model.updateForm(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("Q")})
	model = next.(Model)
	if !strings.Contains(model.form.statement.Value(), "Q") {
		t.Fatalf("statement input = %q", model.form.statement.Value())
	}
	model.form.focus = 2
	_ = model.form.focusField()
	next, _ = model.updateForm(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("A")})
	model = next.(Model)
	if !strings.Contains(model.form.options[0].Value(), "A") {
		t.Fatalf("option input = %q", model.form.options[0].Value())
	}
	next, command := model.updateForm(tea.KeyMsg{Type: tea.KeyTab})
	model = next.(Model)
	if command == nil || model.form.focus != 3 {
		t.Fatalf("tab focus = %d command %v, want option B focus", model.form.focus, command)
	}
	next, command = model.updateForm(tea.KeyMsg{Type: tea.KeyShiftTab})
	model = next.(Model)
	if command == nil || model.form.focus != 2 {
		t.Fatalf("shift-tab focus = %d command %v, want option A focus", model.form.focus, command)
	}
	model.form.resize(40)
	if model.form.statement.Width() > 40 || model.form.options[0].Width != 40 {
		t.Fatalf("question resize widths = (%d, %d), want bounded area and 40-column input", model.form.statement.Width(), model.form.options[0].Width)
	}
}
