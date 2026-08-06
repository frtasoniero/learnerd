package tui

import (
	"context"
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/textarea"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/frtasoniero/learnerd/internal/domain"
)

type formKind int

const (
	formSubject formKind = iota
	formQuestion
)

type formState struct {
	kind     formKind
	original domain.Subject
	question domain.Question
	subjects []domain.Subject

	focus       int
	name        textinput.Model
	description textarea.Model
	statement   textarea.Model
	options     []textinput.Model
	correct     int
	explanation textarea.Model
}

func newSubjectForm(subject domain.Subject) *formState {
	name := textinput.New()
	name.Prompt = ""
	name.Placeholder = "Subject name"
	name.Width = 48
	name.SetValue(subject.Name)
	description := newArea("Optional description", 48, 3)
	description.SetValue(subject.Description)
	return &formState{kind: formSubject, original: subject, name: name, description: description}
}

func newQuestionForm(subjects []domain.Subject, question domain.Question) *formState {
	form := &formState{
		kind:        formQuestion,
		question:    question,
		subjects:    append([]domain.Subject(nil), subjects...),
		statement:   newArea("Question statement", 58, 4),
		explanation: newArea("Optional explanation", 58, 3),
	}
	form.statement.SetValue(question.Statement)
	form.explanation.SetValue(question.Explanation)
	if len(question.Options) == 0 {
		form.options = []textinput.Model{newOptionInput("Option A"), newOptionInput("Option B")}
	} else {
		form.options = make([]textinput.Model, len(question.Options))
		for index, option := range question.Options {
			form.options[index] = newOptionInput("Option " + option.Label)
			form.options[index].SetValue(option.Text)
			if option.ID == question.CorrectOptionID {
				form.correct = index
			}
		}
	}
	return form
}

func newArea(placeholder string, width, height int) textarea.Model {
	area := textarea.New()
	area.Placeholder = placeholder
	area.SetWidth(width)
	area.SetHeight(height)
	area.ShowLineNumbers = false
	return area
}

func newOptionInput(placeholder string) textinput.Model {
	input := textinput.New()
	input.Prompt = ""
	input.Placeholder = placeholder
	input.Width = 48
	return input
}

func (m Model) updateForm(msg tea.Msg) (tea.Model, tea.Cmd) {
	if m.form == nil {
		m.screen = screenHome
		return m, nil
	}
	if keyMsg, ok := msg.(tea.KeyMsg); ok {
		switch keyMsg.String() {
		case "esc":
			kind := m.form.kind
			m.form = nil
			if kind == formSubject {
				m.screen = screenSubjects
			} else {
				m.screen = screenQuestions
			}
			return m, nil
		case "tab":
			m.form.focus = wrapIndex(m.form.focus+1, m.form.fieldCount())
			return m, m.form.focusField()
		case "shift+tab":
			m.form.focus = wrapIndex(m.form.focus-1, m.form.fieldCount())
			return m, m.form.focusField()
		case "f2":
			if m.form.kind == formQuestion {
				m.form.options = append(m.form.options, newOptionInput("Option "+optionLabel(len(m.form.options))))
				m.form.focus = len(m.form.options)
				return m, m.form.focusField()
			}
		case "f3":
			if m.form.kind == formQuestion && len(m.form.options) > 2 {
				m.form.options = append(m.form.options[:len(m.form.options)-1], m.form.options[len(m.form.options):]...)
				m.form.correct = min(m.form.correct, len(m.form.options)-1)
				m.form.focus = min(m.form.focus, m.form.fieldCount()-1)
				return m, m.form.focusField()
			}
		case "left", "right":
			if m.form.kind == formQuestion && m.form.focus == 0 && len(m.form.subjects) > 0 {
				current := 0
				for index, subject := range m.form.subjects {
					if subject.ID == m.form.question.SubjectID {
						current = index
						break
					}
				}
				if keyMsg.String() == "left" {
					current--
				} else {
					current++
				}
				m.form.question.SubjectID = m.form.subjects[wrapIndex(current, len(m.form.subjects))].ID
				return m, nil
			}
			if m.form.kind == formQuestion && m.form.focus == m.form.correctField() {
				m.form.correct = wrapIndex(m.form.correct+1, len(m.form.options))
				return m, nil
			}
		case " ":
			if m.form.kind == formQuestion && m.form.focus == m.form.correctField() {
				m.form.correct = wrapIndex(m.form.correct+1, len(m.form.options))
				return m, nil
			}
		case "ctrl+s":
			return m, m.saveFormCmd()
		}
	}
	return m.updateFocusedInput(msg)
}

func (m Model) updateFocusedInput(msg tea.Msg) (tea.Model, tea.Cmd) {
	var command tea.Cmd
	if m.form.kind == formSubject {
		switch m.form.focus {
		case 0:
			m.form.name, command = m.form.name.Update(msg)
		case 1:
			m.form.description, command = m.form.description.Update(msg)
		}
		return m, command
	}
	switch {
	case m.form.focus == 1:
		m.form.statement, command = m.form.statement.Update(msg)
	case m.form.focus >= 2 && m.form.focus < 2+len(m.form.options):
		index := m.form.focus - 2
		m.form.options[index], command = m.form.options[index].Update(msg)
	case m.form.focus == m.form.explanationField():
		m.form.explanation, command = m.form.explanation.Update(msg)
	}
	return m, command
}

func (m Model) saveFormCmd() tea.Cmd {
	form := *m.form
	return func() tea.Msg {
		if form.kind == formSubject {
			var subject domain.Subject
			var err error
			if form.original.ID == "" {
				subject, err = m.service.CreateSubject(context.Background(), form.name.Value(), form.description.Value())
			} else {
				subject, err = m.service.UpdateSubject(context.Background(), form.original.ID, form.name.Value(), form.description.Value())
			}
			return subjectSavedMsg{subject: subject, err: err}
		}
		question, err := form.toQuestion(m.service)
		if err != nil {
			return questionSavedMsg{err: err}
		}
		if question.ID == "" {
			question, err = m.service.CreateQuestion(context.Background(), question)
		} else {
			question, err = m.service.UpdateQuestion(context.Background(), question)
		}
		return questionSavedMsg{question: question, err: err}
	}
}

func (f formState) toQuestion(application interface {
	NewOption(label, text string) (domain.Option, error)
}) (domain.Question, error) {
	if len(f.subjects) == 0 {
		return domain.Question{}, fmt.Errorf("an active subject is required")
	}
	question := f.question
	if question.SubjectID == "" {
		question.SubjectID = f.subjects[0].ID
	}
	question.Statement = strings.TrimSpace(f.statement.Value())
	question.Explanation = strings.TrimSpace(f.explanation.Value())
	question.Options = make([]domain.Option, len(f.options))
	for index, input := range f.options {
		option := domain.Option{Label: optionLabel(index), Text: strings.TrimSpace(input.Value())}
		if index < len(f.question.Options) {
			option.ID = f.question.Options[index].ID
		}
		if option.ID == "" {
			created, err := application.NewOption(option.Label, option.Text)
			if err != nil {
				return domain.Question{}, err
			}
			option = created
		}
		question.Options[index] = option
	}
	question.CorrectOptionID = question.Options[f.correct].ID
	return question, nil
}

func (f *formState) focusField() tea.Cmd {
	f.blurAll()
	if f.kind == formSubject {
		if f.focus == 0 {
			return f.name.Focus()
		}
		return f.description.Focus()
	}
	switch {
	case f.focus == 1:
		return f.statement.Focus()
	case f.focus >= 2 && f.focus < 2+len(f.options):
		return f.options[f.focus-2].Focus()
	case f.focus == f.explanationField():
		return f.explanation.Focus()
	}
	return nil
}

func (f *formState) blurAll() {
	f.name.Blur()
	f.description.Blur()
	f.statement.Blur()
	f.explanation.Blur()
	for index := range f.options {
		f.options[index].Blur()
	}
}

func (f formState) fieldCount() int {
	if f.kind == formSubject {
		return 2
	}
	return len(f.options) + 4
}

func (f formState) correctField() int {
	return len(f.options) + 2
}

func (f formState) explanationField() int {
	return len(f.options) + 3
}

func (f *formState) resize(width int) {
	inputWidth := min(60, width)
	if f.kind == formSubject {
		f.name.Width = inputWidth
		f.description.SetWidth(inputWidth)
		return
	}
	f.statement.SetWidth(inputWidth)
	f.explanation.SetWidth(inputWidth)
	for index := range f.options {
		f.options[index].Width = inputWidth
	}
}

func (f formState) view() string {
	if f.kind == formSubject {
		return strings.Join([]string{
			sectionStyle.Render("Subject editor"),
			focusedLine(f.focus == 0, "Name", f.name.View()),
			focusedLine(f.focus == 1, "Description", f.description.View()),
			mutedStyle.Render("Ctrl+S saves this subject."),
		}, "\n\n")
	}
	subjectName := "No active subject"
	if len(f.subjects) > 0 {
		subjectName = f.subjects[0].Name
	}
	for _, subject := range f.subjects {
		if subject.ID == f.question.SubjectID {
			subjectName = subject.Name
			break
		}
	}
	lines := []string{
		sectionStyle.Render("Question editor"),
		focusedLine(f.focus == 0, "Subject", subjectName),
		focusedLine(f.focus == 1, "Statement", f.statement.View()),
	}
	for index, input := range f.options {
		lines = append(lines, focusedLine(f.focus == index+2, "Option "+optionLabel(index), input.View()))
	}
	correct := optionLabel(f.correct)
	lines = append(lines,
		focusedLine(f.focus == f.correctField(), "Correct option", correct),
		focusedLine(f.focus == f.explanationField(), "Explanation", f.explanation.View()),
		mutedStyle.Render("F2 adds an option, F3 removes the final option, Ctrl+S saves."),
	)
	return strings.Join(lines, "\n\n")
}

func newSetupState() setupState {
	return setupState{questionCount: examSetupStep, durationMinutes: 30, randomizeQuestions: true, randomizeOptions: true, available: make(map[string]int)}
}

func optionLabel(index int) string {
	const labels = "ABCDEFGHIJKLMNOPQRSTUVWXYZ"
	if index >= 0 && index < len(labels) {
		return string(labels[index])
	}
	return fmt.Sprintf("%d", index+1)
}
