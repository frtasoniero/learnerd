// Package tui implements the Learnerd terminal user interface.
package tui

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/help"
	"github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/bubbles/paginator"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/frtasoniero/learnerd/internal/domain"
	"github.com/frtasoniero/learnerd/internal/service"
)

type screen int

const (
	screenHome screen = iota
	screenSubjects
	screenQuestions
	screenExamSetup
	screenExam
	screenResults
	screenQuestionPreview
	screenSubjectPreview
	screenHistory
	screenForm
	screenSettings
)

type confirmAction int

const (
	confirmArchiveSubject confirmAction = iota
	confirmArchiveQuestion
	confirmSubmitExam
)

// Model is the Bubble Tea root model for the Learnerd terminal interface.
type Model struct {
	service *service.Service
	version string
	screen  screen
	width   int
	height  int

	home           homeState
	subjects       subjectState
	questions      questionState
	setup          setupState
	exam           examState
	results        resultsState
	preview        domain.Question
	subjectPreview domain.Subject
	history        historyState
	form           *formState
	confirm        *confirmation

	status   string
	err      string
	showHelp bool
	help     help.Model
	theme    domain.Theme
	settings settingsState
}

type settingsState struct{ selected int }

type homeState struct {
	selected  int
	dashboard service.Dashboard
}

type subjectState struct {
	archived bool
	selected int
	items    []domain.Subject
}

type questionState struct {
	archived     bool
	selected     int
	subjectIndex int
	subjects     []domain.Subject
	items        []domain.Question
	query        string
	searching    bool
	search       textinput.Model
	paginator    paginator.Model
}

func (s *questionState) syncPaginator() {
	if len(s.items) == 0 {
		s.paginator.Page = 0
		s.paginator.TotalPages = 1
		return
	}
	s.paginator.SetTotalPages(len(s.items))
	s.paginator.Page = clampIndex(s.paginator.Page, s.paginator.TotalPages)
	s.selected = clampIndex(s.selected, len(s.items))
	if s.selected < s.paginator.Page*s.paginator.PerPage || s.selected >= (s.paginator.Page+1)*s.paginator.PerPage {
		s.paginator.Page = s.selected / s.paginator.PerPage
	}
}

func (s *questionState) resetPagination() {
	s.selected = 0
	s.paginator.Page = 0
}

func (s *questionState) moveSelection(delta int) {
	if len(s.items) == 0 {
		return
	}
	s.selected = wrapIndex(s.selected+delta, len(s.items))
	s.paginator.Page = s.selected / s.paginator.PerPage
}

func (s *questionState) changePage(delta int) {
	if len(s.items) == 0 {
		return
	}
	offset := s.selected % s.paginator.PerPage
	if delta < 0 {
		s.paginator.PrevPage()
	} else {
		s.paginator.NextPage()
	}
	start, end := s.paginator.GetSliceBounds(len(s.items))
	if start == end {
		return
	}
	s.selected = min(start+offset, end-1)
}

type setupState struct {
	subjects           []domain.Subject
	available          map[string]int
	selectedSubject    int
	focus              int
	questionCount      int
	durationMinutes    int
	randomizeQuestions bool
	randomizeOptions   bool
}

type examState struct {
	attempt        domain.ExamAttempt
	questionIndex  int
	navigator      bool
	navigatorIndex int
}

type resultsState struct {
	attempt      domain.ExamAttempt
	reviewIndex  int
	returnScreen screen
}

type historyState struct {
	selected int
	items    []domain.ExamAttempt
}

type confirmation struct {
	action confirmAction
	id     string
	text   string
}

type dashboardMsg struct {
	dashboard service.Dashboard
	err       error
}

type subjectsMsg struct {
	archived bool
	items    []domain.Subject
	err      error
}

type questionsMsg struct {
	archived bool
	items    []domain.Question
	subjects []domain.Subject
	err      error
}

type setupMsg struct {
	subjects  []domain.Subject
	available map[string]int
	err       error
}

type attemptsMsg struct {
	items []domain.ExamAttempt
	err   error
}

type subjectSavedMsg struct {
	subject domain.Subject
	err     error
}

type questionSavedMsg struct {
	question domain.Question
	err      error
}

type attemptCreatedMsg struct {
	attempt domain.ExamAttempt
	err     error
}

type answerSavedMsg struct {
	attempt domain.ExamAttempt
	err     error
}

type attemptFinalizedMsg struct {
	attempt domain.ExamAttempt
	err     error
}

type tickMsg time.Time

type themeMsg struct {
	theme domain.Theme
	err   error
}

// New creates a root Bubble Tea model. It starts on the home screen.
func New(application *service.Service, version string) Model {
	search := textinput.New()
	search.Prompt = "Search: "
	search.Placeholder = "question text"
	search.Width = 36
	theme := domain.ThemeBlue
	if savedTheme, err := application.LoadTheme(context.Background()); err == nil {
		theme = savedTheme
	}
	applyTheme(theme)
	return Model{
		service: application,
		version: version,
		screen:  screenHome,
		theme:   theme,
		help:    help.New(),
		questions: questionState{
			search:    search,
			paginator: paginator.New(paginator.WithPerPage(questionsPerPage)),
		},
	}
}

// Init starts the initial dashboard load without blocking the event loop.
func (m Model) Init() tea.Cmd {
	return m.loadDashboardCmd()
}

// Update dispatches events to a focused screen handler.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch message := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = message.Width, message.Height
		m.resizeInputs()
		return m, nil
	case dashboardMsg:
		if message.err != nil {
			m.err = userError(message.err)
		} else {
			m.home.dashboard = message.dashboard
		}
		return m, nil
	case themeMsg:
		if message.err != nil {
			m.err = userError(message.err)
		} else {
			m.theme = message.theme
			m.settings.selected = themeIndex(message.theme)
			applyTheme(m.theme)
		}
		return m, nil
	case subjectsMsg:
		if message.err != nil {
			m.err = userError(message.err)
		} else {
			m.subjects.archived = message.archived
			m.subjects.items = message.items
			m.subjects.selected = clampIndex(m.subjects.selected, len(message.items))
		}
		return m, nil
	case questionsMsg:
		if message.err != nil {
			m.err = userError(message.err)
		} else {
			m.questions.archived = message.archived
			m.questions.items = message.items
			m.questions.subjects = message.subjects
			m.questions.selected = clampIndex(m.questions.selected, len(message.items))
			m.questions.subjectIndex = clampIndex(m.questions.subjectIndex, len(message.subjects)+1)
			m.questions.syncPaginator()
		}
		return m, nil
	case setupMsg:
		if message.err != nil {
			m.err = userError(message.err)
		} else {
			m.setup.subjects = message.subjects
			m.setup.available = message.available
			m.setup.selectedSubject = clampIndex(m.setup.selectedSubject, len(message.subjects))
			m.setup.normalizeQuestionCount()
		}
		return m, nil
	case attemptsMsg:
		if message.err != nil {
			m.err = userError(message.err)
		} else {
			m.history.items = message.items
			m.history.selected = clampIndex(m.history.selected, len(message.items))
		}
		return m, nil
	case subjectSavedMsg:
		if message.err != nil {
			m.err = userError(message.err)
			return m, nil
		}
		m.form = nil
		m.screen = screenSubjects
		m.status = "Subject saved."
		return m, tea.Batch(m.loadSubjectsCmd(m.subjects.archived), m.loadDashboardCmd())
	case questionSavedMsg:
		if message.err != nil {
			m.err = userError(message.err)
			return m, nil
		}
		m.form = nil
		m.screen = screenQuestions
		m.status = "Question saved."
		return m, tea.Batch(m.loadQuestionsCmd(), m.loadDashboardCmd())
	case attemptCreatedMsg:
		if message.err != nil {
			m.err = userError(message.err)
			return m, nil
		}
		m.screen = screenExam
		m.exam = examState{attempt: message.attempt}
		return m, m.nextTickCmd()
	case answerSavedMsg:
		if message.err != nil {
			m.err = userError(message.err)
		} else {
			m.exam.attempt = message.attempt
		}
		return m, nil
	case attemptFinalizedMsg:
		if message.err != nil {
			m.err = userError(message.err)
			return m, nil
		}
		m.screen = screenResults
		m.results = resultsState{attempt: message.attempt, returnScreen: screenHome}
		m.status = "Exam completed."
		return m, m.loadDashboardCmd()
	case tickMsg:
		if m.screen != screenExam || m.exam.attempt.Completed() {
			return m, nil
		}
		if m.service.AttemptExpired(m.exam.attempt) {
			return m, m.finalizeCmd(m.exam.attempt.ID, domain.CompletionExpired)
		}
		return m, m.nextTickCmd()
	}

	if keyMsg, ok := msg.(tea.KeyMsg); ok {
		if keyMsg.String() == "ctrl+c" {
			return m, tea.Quit
		}
		if m.confirm == nil && keyMsg.String() == "?" {
			m.showHelp = !m.showHelp
			return m, nil
		}
		if m.screen != screenForm && m.confirm == nil && keyMsg.String() == "q" {
			return m, tea.Quit
		}
		m.status = ""
		m.err = ""
	}
	if m.confirm != nil {
		return m.updateConfirmation(msg)
	}

	switch m.screen {
	case screenHome:
		return m.updateHome(msg)
	case screenSubjects:
		return m.updateSubjects(msg)
	case screenQuestions:
		return m.updateQuestions(msg)
	case screenExamSetup:
		return m.updateSetup(msg)
	case screenExam:
		return m.updateExam(msg)
	case screenResults:
		return m.updateResults(msg)
	case screenQuestionPreview:
		return m.updateQuestionPreview(msg)
	case screenSubjectPreview:
		return m.updateSubjectPreview(msg)
	case screenHistory:
		return m.updateHistory(msg)
	case screenForm:
		return m.updateForm(msg)
	case screenSettings:
		return m.updateSettings(msg)
	}
	return m, nil
}

func (m Model) updateHome(msg tea.Msg) (tea.Model, tea.Cmd) {
	keyMsg, ok := msg.(tea.KeyMsg)
	if !ok {
		return m, nil
	}
	switch keyMsg.String() {
	case "up", "k":
		m.home.selected = wrapIndex(m.home.selected-1, len(homeItems))
	case "down", "j":
		m.home.selected = wrapIndex(m.home.selected+1, len(homeItems))
	case "enter":
		switch m.home.selected {
		case 0:
			m.screen = screenExamSetup
			m.setup = newSetupState()
			return m, m.loadSetupCmd()
		case 1:
			m.screen = screenQuestions
			return m, m.loadQuestionsCmd()
		case 2:
			m.screen = screenSubjects
			return m, m.loadSubjectsCmd(false)
		case 3:
			m.screen = screenHistory
			return m, m.loadAttemptsCmd()
		case 4:
			m.screen = screenSettings
			m.settings.selected = themeIndex(m.theme)
			return m, m.loadThemeCmd()
		default:
			return m, tea.Quit
		}
	}
	return m, nil
}

func (m Model) updateSettings(msg tea.Msg) (tea.Model, tea.Cmd) {
	keyMsg, ok := msg.(tea.KeyMsg)
	if !ok {
		return m, nil
	}
	switch keyMsg.String() {
	case "esc":
		m.screen = screenHome
		return m, m.loadDashboardCmd()
	case "up", "k", "down", "j":
		delta := 1
		if keyMsg.String() == "up" || keyMsg.String() == "k" {
			delta = -1
		}
		m.settings.selected = wrapIndex(m.settings.selected+delta, len(themeNames))
	case "left", "right":
		delta := 1
		if keyMsg.String() == "left" {
			delta = -1
		}
		m.settings.selected = wrapIndex(m.settings.selected+delta, len(themeNames))
	case "enter", " ":
		m.theme = themeAt(m.settings.selected)
		applyTheme(m.theme)
		return m, m.saveThemeCmd(m.theme)
	}
	return m, nil
}

func (m Model) updateSubjects(msg tea.Msg) (tea.Model, tea.Cmd) {
	keyMsg, ok := msg.(tea.KeyMsg)
	if !ok {
		return m, nil
	}
	switch keyMsg.String() {
	case "esc":
		m.screen = screenHome
		return m, m.loadDashboardCmd()
	case "up", "k":
		m.subjects.selected = wrapIndex(m.subjects.selected-1, len(m.subjects.items))
	case "down", "j":
		m.subjects.selected = wrapIndex(m.subjects.selected+1, len(m.subjects.items))
	case "tab":
		m.subjects.archived = !m.subjects.archived
		m.subjects.selected = 0
		return m, m.loadSubjectsCmd(m.subjects.archived)
	case "n":
		m.screen = screenForm
		m.form = newSubjectForm(domain.Subject{})
		return m, m.form.focusField()
	case "e":
		if item, ok := selectedSubject(m.subjects); ok {
			m.screen = screenForm
			m.form = newSubjectForm(item)
			return m, m.form.focusField()
		}
	case "enter":
		if item, ok := selectedSubject(m.subjects); ok {
			m.screen = screenSubjectPreview
			m.subjectPreview = item
		}
	case "a":
		if !m.subjects.archived {
			if item, ok := selectedSubject(m.subjects); ok {
				m.confirm = &confirmation{action: confirmArchiveSubject, id: item.ID, text: "Archive this subject? Its questions stay stored and remain in past exams, but none can appear in new exams."}
			}
		}
	case "r":
		if m.subjects.archived {
			if item, ok := selectedSubject(m.subjects); ok {
				return m, m.restoreSubjectCmd(item.ID)
			}
		}
	}
	return m, nil
}

func (m Model) updateQuestions(msg tea.Msg) (tea.Model, tea.Cmd) {
	if m.questions.searching {
		keyMsg, isKey := msg.(tea.KeyMsg)
		if isKey && keyMsg.String() == "esc" {
			m.questions.searching = false
			m.questions.query = m.questions.search.Value()
			return m, m.loadQuestionsCmd()
		}
		var command tea.Cmd
		m.questions.search, command = m.questions.search.Update(msg)
		m.questions.query = m.questions.search.Value()
		m.questions.resetPagination()
		return m, tea.Batch(command, m.loadQuestionsCmd())
	}
	keyMsg, ok := msg.(tea.KeyMsg)
	if !ok {
		return m, nil
	}
	switch keyMsg.String() {
	case "esc":
		m.screen = screenHome
		return m, m.loadDashboardCmd()
	case "up", "k":
		m.questions.moveSelection(-1)
	case "down", "j":
		m.questions.moveSelection(1)
	case "left", "h", "pgup":
		m.questions.changePage(-1)
	case "right", "l", "pgdown":
		m.questions.changePage(1)
	case "tab":
		m.questions.archived = !m.questions.archived
		m.questions.resetPagination()
		return m, m.loadQuestionsCmd()
	case "f":
		m.questions.subjectIndex = wrapIndex(m.questions.subjectIndex+1, len(m.questions.subjects)+1)
		m.questions.resetPagination()
		return m, m.loadQuestionsCmd()
	case "/":
		m.questions.searching = true
		return m, m.questions.search.Focus()
	case "n":
		if len(m.questions.subjects) == 0 {
			m.err = "Create an active subject before adding questions."
			return m, nil
		}
		m.screen = screenForm
		m.form = newQuestionForm(m.questions.subjects, domain.Question{})
		return m, m.form.focusField()
	case "e":
		if item, ok := selectedQuestion(m.questions); ok {
			m.screen = screenForm
			m.form = newQuestionForm(m.questions.subjects, item)
			return m, m.form.focusField()
		}
	case "enter":
		if item, ok := selectedQuestion(m.questions); ok {
			m.screen = screenQuestionPreview
			m.preview = item
		}
	case "a":
		if !m.questions.archived {
			if item, ok := selectedQuestion(m.questions); ok {
				m.confirm = &confirmation{action: confirmArchiveQuestion, id: item.ID, text: "Archive this question? It will stay available in existing exam reviews but be excluded from new exams."}
			}
		}
	case "r":
		if m.questions.archived {
			if item, ok := selectedQuestion(m.questions); ok {
				return m, m.restoreQuestionCmd(item.ID)
			}
		}
	}
	return m, nil
}

func (m Model) updateQuestionPreview(msg tea.Msg) (tea.Model, tea.Cmd) {
	keyMsg, ok := msg.(tea.KeyMsg)
	if !ok {
		return m, nil
	}
	switch keyMsg.String() {
	case "esc", "b":
		m.screen = screenQuestions
		return m, m.loadQuestionsCmd()
	}
	return m, nil
}

func (m Model) updateSubjectPreview(msg tea.Msg) (tea.Model, tea.Cmd) {
	keyMsg, ok := msg.(tea.KeyMsg)
	if !ok {
		return m, nil
	}
	switch keyMsg.String() {
	case "esc", "b":
		m.screen = screenSubjects
		return m, m.loadSubjectsCmd(m.subjects.archived)
	}
	return m, nil
}

func (m Model) updateSetup(msg tea.Msg) (tea.Model, tea.Cmd) {
	keyMsg, ok := msg.(tea.KeyMsg)
	if ok {
		switch keyMsg.String() {
		case "esc":
			m.screen = screenHome
			return m, nil
		case "tab":
			m.setup.focus = wrapIndex(m.setup.focus+1, 5)
			return m, nil
		case "shift+tab":
			m.setup.focus = wrapIndex(m.setup.focus-1, 5)
			return m, nil
		case "left", "right":
			direction := 1
			if keyMsg.String() == "left" {
				direction = -1
			}
			switch m.setup.focus {
			case 0:
				if len(m.setup.subjects) > 0 {
					m.setup.selectedSubject = wrapIndex(m.setup.selectedSubject+direction, len(m.setup.subjects))
					m.setup.normalizeQuestionCount()
				}
			case 1:
				m.setup.adjustQuestionCount(direction)
			case 2:
				m.setup.durationMinutes = max(0, m.setup.durationMinutes+direction*examSetupStep)
			case 3:
				m.setup.randomizeQuestions = !m.setup.randomizeQuestions
			case 4:
				m.setup.randomizeOptions = !m.setup.randomizeOptions
			}
			return m, nil
		case " ":
			if m.setup.focus == 3 {
				m.setup.randomizeQuestions = !m.setup.randomizeQuestions
				return m, nil
			}
			if m.setup.focus == 4 {
				m.setup.randomizeOptions = !m.setup.randomizeOptions
				return m, nil
			}
		case "enter":
			if m.setup.focus == 0 || m.setup.focus == 3 || m.setup.focus == 4 {
				return m, nil
			}
			return m.startExam()
		case "s":
			return m.startExam()
		}
	}
	return m, nil
}

func (m Model) updateExam(msg tea.Msg) (tea.Model, tea.Cmd) {
	keyMsg, ok := msg.(tea.KeyMsg)
	if !ok {
		return m, nil
	}
	if m.exam.navigator {
		switch keyMsg.String() {
		case "esc", "g":
			m.exam.navigator = false
		case "up", "k":
			m.exam.navigatorIndex = wrapIndex(m.exam.navigatorIndex-1, len(m.exam.attempt.Questions))
		case "down", "j":
			m.exam.navigatorIndex = wrapIndex(m.exam.navigatorIndex+1, len(m.exam.attempt.Questions))
		case "enter":
			m.exam.questionIndex = m.exam.navigatorIndex
			m.exam.navigator = false
		}
		return m, nil
	}
	switch keyMsg.String() {
	case "left", "p":
		m.exam.questionIndex = wrapIndex(m.exam.questionIndex-1, len(m.exam.attempt.Questions))
	case "right", "n":
		m.exam.questionIndex = wrapIndex(m.exam.questionIndex+1, len(m.exam.attempt.Questions))
	case "g":
		m.exam.navigator = true
		m.exam.navigatorIndex = m.exam.questionIndex
	case "s":
		unanswered := unansweredCount(m.exam.attempt)
		if unanswered > 0 {
			m.confirm = &confirmation{action: confirmSubmitExam, id: m.exam.attempt.ID, text: fmt.Sprintf("Submit with %d unanswered question(s)?", unanswered)}
			return m, nil
		}
		return m, m.finalizeCmd(m.exam.attempt.ID, domain.CompletionManual)
	default:
		if optionID, found := answerForKey(m.exam.attempt.Questions[m.exam.questionIndex], keyMsg.String()); found {
			return m, m.selectAnswerCmd(m.exam.attempt.ID, m.exam.questionIndex, optionID)
		}
	}
	return m, nil
}

func (m Model) updateResults(msg tea.Msg) (tea.Model, tea.Cmd) {
	keyMsg, ok := msg.(tea.KeyMsg)
	if !ok {
		return m, nil
	}
	switch keyMsg.String() {
	case "left", "p", "up", "k":
		m.results.reviewIndex = wrapIndex(m.results.reviewIndex-1, len(m.results.attempt.Questions))
	case "right", "n", "down", "j":
		m.results.reviewIndex = wrapIndex(m.results.reviewIndex+1, len(m.results.attempt.Questions))
	case "esc", "b":
		m.screen = m.results.returnScreen
		if m.screen == screenHistory {
			return m, m.loadAttemptsCmd()
		}
		if m.screen == screenQuestions {
			return m, m.loadQuestionsCmd()
		}
		return m, m.loadDashboardCmd()
	}
	return m, nil
}

func (m Model) updateHistory(msg tea.Msg) (tea.Model, tea.Cmd) {
	keyMsg, ok := msg.(tea.KeyMsg)
	if !ok {
		return m, nil
	}
	switch keyMsg.String() {
	case "esc":
		m.screen = screenHome
		return m, m.loadDashboardCmd()
	case "up", "k":
		m.history.selected = wrapIndex(m.history.selected-1, len(m.history.items))
	case "down", "j":
		m.history.selected = wrapIndex(m.history.selected+1, len(m.history.items))
	case "enter":
		if item, ok := selectedAttempt(m.history); ok {
			if item.Completed() {
				m.screen = screenResults
				m.results = resultsState{attempt: item, returnScreen: screenHistory}
				return m, nil
			}
			if m.service.AttemptExpired(item) {
				return m, m.finalizeCmd(item.ID, domain.CompletionExpired)
			}
			m.screen = screenExam
			m.exam = examState{attempt: item, questionIndex: firstUnansweredIndex(item)}
			return m, m.nextTickCmd()
		}
	}
	return m, nil
}

func (m Model) updateConfirmation(msg tea.Msg) (tea.Model, tea.Cmd) {
	keyMsg, ok := msg.(tea.KeyMsg)
	if !ok {
		return m, nil
	}
	switch keyMsg.String() {
	case "y", "enter":
		confirmation := m.confirm
		m.confirm = nil
		switch confirmation.action {
		case confirmArchiveSubject:
			return m, m.archiveSubjectCmd(confirmation.id)
		case confirmArchiveQuestion:
			return m, m.archiveQuestionCmd(confirmation.id)
		case confirmSubmitExam:
			return m, m.finalizeCmd(confirmation.id, domain.CompletionManual)
		}
	case "n", "esc":
		m.confirm = nil
	}
	return m, nil
}

func (m Model) startExam() (tea.Model, tea.Cmd) {
	if len(m.setup.subjects) == 0 {
		m.err = "Create a subject with active questions before starting an exam."
		return m, nil
	}
	count := m.setup.questionCount
	if count != 1 && (count <= 0 || count%examSetupStep != 0) {
		m.err = "Question count must be 1 or a positive multiple of 5."
		return m, nil
	}
	minutes := m.setup.durationMinutes
	if minutes < 0 || minutes%examSetupStep != 0 {
		m.err = "Duration must be a multiple of 5 minutes."
		return m, nil
	}
	subject := m.setup.subjects[m.setup.selectedSubject]
	if count > m.setup.available[subject.ID] {
		m.err = fmt.Sprintf("%s has only %d active question(s).", subject.Name, m.setup.available[subject.ID])
		return m, nil
	}
	config := domain.ExamConfig{
		SubjectID:          subject.ID,
		QuestionCount:      count,
		Duration:           time.Duration(minutes) * time.Minute,
		RandomizeQuestions: m.setup.randomizeQuestions,
		RandomizeOptions:   m.setup.randomizeOptions,
	}
	return m, m.createAttemptCmd(config)
}

func (m Model) nextTickCmd() tea.Cmd {
	return tea.Tick(time.Second, func(at time.Time) tea.Msg { return tickMsg(at) })
}

func (m Model) loadDashboardCmd() tea.Cmd {
	return func() tea.Msg {
		dashboard, err := m.service.GetDashboard(context.Background())
		return dashboardMsg{dashboard: dashboard, err: err}
	}
}

func (m Model) loadSubjectsCmd(archived bool) tea.Cmd {
	return func() tea.Msg {
		items, err := m.service.Subjects(context.Background(), archived)
		return subjectsMsg{archived: archived, items: items, err: err}
	}
}

func (m Model) loadQuestionsCmd() tea.Cmd {
	archived := m.questions.archived
	query := m.questions.query
	subjectIndex := m.questions.subjectIndex
	return func() tea.Msg {
		subjects, err := m.service.Subjects(context.Background(), false)
		if err != nil {
			return questionsMsg{err: err}
		}
		subjectID := ""
		if subjectIndex > 0 && subjectIndex-1 < len(subjects) {
			subjectID = subjects[subjectIndex-1].ID
		}
		items, err := m.service.Questions(context.Background(), subjectID, query, archived)
		return questionsMsg{archived: archived, subjects: subjects, items: items, err: err}
	}
}

func (m Model) loadSetupCmd() tea.Cmd {
	return func() tea.Msg {
		subjects, err := m.service.Subjects(context.Background(), false)
		if err != nil {
			return setupMsg{err: err}
		}
		available := make(map[string]int, len(subjects))
		for _, subject := range subjects {
			questions, questionErr := m.service.Questions(context.Background(), subject.ID, "", false)
			if questionErr != nil {
				return setupMsg{err: questionErr}
			}
			available[subject.ID] = len(questions)
		}
		return setupMsg{subjects: subjects, available: available}
	}
}

func (m Model) loadAttemptsCmd() tea.Cmd {
	return func() tea.Msg {
		items, err := m.service.Attempts(context.Background())
		return attemptsMsg{items: items, err: err}
	}
}

func (m Model) loadThemeCmd() tea.Cmd {
	return func() tea.Msg {
		theme, err := m.service.LoadTheme(context.Background())
		return themeMsg{theme: theme, err: err}
	}
}

func (m Model) saveThemeCmd(theme domain.Theme) tea.Cmd {
	return func() tea.Msg { return themeMsg{theme: theme, err: m.service.SaveTheme(context.Background(), theme)} }
}

func (m Model) createAttemptCmd(config domain.ExamConfig) tea.Cmd {
	return func() tea.Msg {
		attempt, err := m.service.CreateAttempt(context.Background(), config)
		return attemptCreatedMsg{attempt: attempt, err: err}
	}
}

func (m Model) selectAnswerCmd(attemptID string, index int, optionID string) tea.Cmd {
	return func() tea.Msg {
		attempt, err := m.service.SelectAnswer(context.Background(), attemptID, index, optionID)
		return answerSavedMsg{attempt: attempt, err: err}
	}
}

func (m Model) finalizeCmd(attemptID string, reason domain.CompletionReason) tea.Cmd {
	return func() tea.Msg {
		attempt, err := m.service.FinalizeAttempt(context.Background(), attemptID, reason)
		return attemptFinalizedMsg{attempt: attempt, err: err}
	}
}

func (m Model) archiveSubjectCmd(id string) tea.Cmd {
	return func() tea.Msg {
		_, err := m.service.ArchiveSubject(context.Background(), id)
		return subjectSavedMsg{err: err}
	}
}

func (m Model) restoreSubjectCmd(id string) tea.Cmd {
	return func() tea.Msg {
		_, err := m.service.RestoreSubject(context.Background(), id)
		return subjectSavedMsg{err: err}
	}
}

func (m Model) archiveQuestionCmd(id string) tea.Cmd {
	return func() tea.Msg {
		_, err := m.service.ArchiveQuestion(context.Background(), id)
		return questionSavedMsg{err: err}
	}
}

func (m Model) restoreQuestionCmd(id string) tea.Cmd {
	return func() tea.Msg {
		_, err := m.service.RestoreQuestion(context.Background(), id)
		return questionSavedMsg{err: err}
	}
}

func (m Model) resizeInputs() {
	width := max(24, m.contentWidth()-6)
	m.questions.search.Width = min(48, width)
	if m.form != nil {
		m.form.resize(width)
	}
}

// View renders the active screen inside a centered workspace shell.
func (m Model) View() string {
	if m.width > 0 && (m.width < minimumWorkspaceWidth || m.height < minimumWorkspaceHeight) {
		warning := warningStyle.Render("Terminal is too small. Resize to at least 68 columns by 22 rows.")
		return m.centerView(warning)
	}
	content := ""
	switch m.screen {
	case screenHome:
		content = m.viewHome()
	case screenSubjects:
		content = m.viewSubjects()
	case screenQuestions:
		content = m.viewQuestions()
	case screenExamSetup:
		content = m.viewSetup()
	case screenExam:
		content = m.viewExam()
	case screenResults:
		content = m.viewResults()
	case screenQuestionPreview:
		content = m.viewQuestionPreview()
	case screenSubjectPreview:
		content = m.viewSubjectPreview()
	case screenHistory:
		content = m.viewHistory()
	case screenForm:
		content = m.form.view()
	case screenSettings:
		content = m.viewSettings()
	}
	m.help.ShowAll = m.showHelp
	if m.screen == screenExam {
		return m.viewExamShell(content)
	}
	return m.viewWorkspaceShell(content)
}

func (m Model) viewWorkspaceShell(content string) string {
	return m.centerView(workspaceStyle.Render(m.viewMainPane(content)))
}

func (m Model) viewExamShell(content string) string {
	parts := []string{
		titleStyle.Render("EXAM MODE"),
		mutedStyle.Render(m.breadcrumb()),
	}
	if m.status != "" {
		parts = append(parts, successStyle.Render(m.status))
	}
	if m.err != "" {
		parts = append(parts, errorStyle.Render(m.err))
	}
	parts = append(parts, content)
	if m.confirm != nil {
		parts = append(parts, warningStyle.Render(m.confirm.text+"  [y] yes  [n] no"))
	}
	parts = append(parts, mutedStyle.Render(m.help.View(m.keyMap())))
	panelWidth := min(82, max(54, m.workspaceWidth()-6))
	return m.centerView(examPanelStyle.Width(panelWidth).Render(strings.Join(parts, "\n\n")))
}

func (m Model) viewMainPane(content string) string {
	parts := []string{titleStyle.Render(m.pageTitle()), mutedStyle.Render(m.breadcrumb())}
	if m.status != "" {
		parts = append(parts, successStyle.Render(m.status))
	}
	if m.err != "" {
		parts = append(parts, errorStyle.Render(m.err))
	}
	parts = append(parts, content)
	if m.confirm != nil {
		parts = append(parts, warningStyle.Render(m.confirm.text+"  [y] yes  [n] no"))
	}
	parts = append(parts, mutedStyle.Render(m.help.View(m.keyMap())))
	return mainPaneStyle.Width(m.contentWidth()).Render(strings.Join(parts, "\n\n"))
}

func (m Model) centerView(view string) string {
	if m.width <= 0 || m.height <= 0 {
		return view
	}
	return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, view)
}

func (m Model) workspaceWidth() int {
	if m.width <= 0 {
		return maximumWorkspaceWidth
	}
	return min(maximumWorkspaceWidth, max(minimumWorkspaceWidth, m.width-4))
}

func (m Model) contentWidth() int {
	return max(52, m.workspaceWidth()-6)
}

func (m Model) pageTitle() string {
	switch m.screen {
	case screenHome:
		return "Dashboard"
	case screenSubjects:
		return "Subjects"
	case screenQuestions:
		return "Question bank"
	case screenExamSetup:
		return "New exam"
	case screenResults:
		return "Exam results"
	case screenQuestionPreview:
		return "Question preview"
	case screenSubjectPreview:
		return "Subject preview"
	case screenHistory:
		return "Exam history"
	case screenForm:
		if m.form == nil {
			return "Editor"
		}
		if m.form.kind == formQuestion {
			if m.form.question.ID == "" {
				return "New question"
			}
			return "Edit question"
		}
		if m.form.original.ID == "" {
			return "New subject"
		}
		return "Edit subject"
	case screenSettings:
		return "Settings"
	}
	return "Learnerd"
}

func (m Model) viewHome() string {
	lines := []string{
		sectionStyle.Render("Your study desk"),
		fmt.Sprintf("%s  %s  %s", metric("Active subjects", m.home.dashboard.ActiveSubjects), metric("Active questions", m.home.dashboard.ActiveQuestions), metric("Completed exams", m.home.dashboard.CompletedExams)),
		"",
	}
	for index, item := range homeItems {
		lines = append(lines, menuLine(index == m.home.selected, item))
	}
	return strings.Join(lines, "\n")
}

func (m Model) viewSettings() string {
	lines := []string{sectionStyle.Render("Appearance"), mutedStyle.Render("Choose the color theme for Learnerd."), ""}
	for index, theme := range themeNames {
		lines = append(lines, menuLine(index == m.settings.selected, theme))
	}
	return strings.Join(lines, "\n")
}

func (m Model) viewSubjects() string {
	title := "Active subjects"
	if m.subjects.archived {
		title = "Archived subjects"
	}
	lines := []string{sectionStyle.Render(title)}
	if len(m.subjects.items) == 0 {
		lines = append(lines, mutedStyle.Render("No subjects here yet."))
	}
	for index, subject := range m.subjects.items {
		detail := subject.Name
		if subject.Description != "" {
			detail += mutedStyle.Render("  " + subject.Description)
		}
		lines = append(lines, menuLine(index == m.subjects.selected, detail))
	}
	return strings.Join(lines, "\n")
}

func (m Model) viewQuestions() string {
	filter := "All subjects"
	if m.questions.subjectIndex > 0 && m.questions.subjectIndex-1 < len(m.questions.subjects) {
		filter = m.questions.subjects[m.questions.subjectIndex-1].Name
	}
	title := "Active questions"
	if m.questions.archived {
		title = "Archived questions"
	}
	lines := []string{sectionStyle.Render(title + "  " + mutedStyle.Render("Filter: "+filter))}
	if m.questions.searching {
		lines = append(lines, m.questions.search.View())
	} else if m.questions.query != "" {
		lines = append(lines, mutedStyle.Render("Search: "+m.questions.query))
	}
	if len(m.questions.items) == 0 {
		lines = append(lines, mutedStyle.Render("No matching questions."))
	}
	start, end := m.questions.paginator.GetSliceBounds(len(m.questions.items))
	for offset, question := range m.questions.items[start:end] {
		index := start + offset
		text := compact(question.Statement, max(30, m.contentWidth()-12))
		lines = append(lines, menuLine(index == m.questions.selected, text))
	}
	if len(m.questions.items) > 0 {
		pager := fmt.Sprintf("%d questions  Page %s  h/l or left/right to change page", len(m.questions.items), m.questions.paginator.View())
		lines = append(lines, "", mutedStyle.Render(pager))
	}
	return strings.Join(lines, "\n")
}

func (m Model) viewSetup() string {
	lines := []string{sectionStyle.Render("Exam setup")}
	if len(m.setup.subjects) == 0 {
		return strings.Join(append(lines, mutedStyle.Render("No active subjects are available.")), "\n")
	}
	subject := m.setup.subjects[m.setup.selectedSubject]
	lines = append(lines,
		focusedLine(m.setup.focus == 0, "Subject", fmt.Sprintf("%s (%d active questions)", subject.Name, m.setup.available[subject.ID])),
		focusedLine(m.setup.focus == 1, "Questions", strconv.Itoa(m.setup.questionCount)),
		focusedLine(m.setup.focus == 2, "Minutes", strconv.Itoa(m.setup.durationMinutes)+mutedStyle.Render("  0 = untimed")),
		focusedLine(m.setup.focus == 3, "Randomize questions", boolLabel(m.setup.randomizeQuestions)),
		focusedLine(m.setup.focus == 4, "Randomize options", boolLabel(m.setup.randomizeOptions)),
		"",
		mutedStyle.Render("Press s to begin."),
	)
	return strings.Join(lines, "\n")
}

func (m Model) viewExam() string {
	if len(m.exam.attempt.Questions) == 0 {
		return mutedStyle.Render("Preparing exam...")
	}
	if m.exam.navigator {
		lines := []string{sectionStyle.Render("Question navigator")}
		for index, question := range m.exam.attempt.Questions {
			state := "unanswered"
			if question.SelectedOptionID != "" {
				state = "answered"
			}
			lines = append(lines, menuLine(index == m.exam.navigatorIndex, fmt.Sprintf("%d. %s", index+1, state)))
		}
		return strings.Join(lines, "\n")
	}
	question := m.exam.attempt.Questions[m.exam.questionIndex]
	timeLabel := "Untimed"
	if remaining, timed := m.service.Remaining(m.exam.attempt); timed {
		timeLabel = formatDuration(remaining)
	}
	lines := []string{
		sectionStyle.Render(fmt.Sprintf("Question %d of %d", m.exam.questionIndex+1, len(m.exam.attempt.Questions))) + "  " + warningStyle.Render(timeLabel),
		question.Statement,
		"",
	}
	for _, option := range question.Options {
		selected := option.ID == question.SelectedOptionID
		lines = append(lines, answerLine(selected, option.Label, option.Text))
	}
	answered := len(m.exam.attempt.Questions) - unansweredCount(m.exam.attempt)
	lines = append(lines, "", progressLine(answered, len(m.exam.attempt.Questions)))
	return strings.Join(lines, "\n")
}

func (m Model) viewResults() string {
	attempt := m.results.attempt
	if len(attempt.Questions) == 0 {
		return mutedStyle.Render("No question review is available.")
	}
	question := attempt.Questions[m.results.reviewIndex]
	reason := completionLabel(attempt.CompletionReason)
	lines := []string{
		sectionStyle.Render("Exam results"),
		fmt.Sprintf("Score: %.1f%%  Correct: %d  Incorrect: %d  Unanswered: %d", attempt.Score(), attempt.CorrectAnswers, attempt.IncorrectAnswers, attempt.UnansweredQuestions),
		mutedStyle.Render("Completion: " + reason + "  Time limit: " + formatDuration(attempt.Duration())),
		mutedStyle.Render("Time taken: " + completionDuration(attempt)),
		"",
		sectionStyle.Render(fmt.Sprintf("Review %d of %d", m.results.reviewIndex+1, len(attempt.Questions))),
		question.Statement,
	}
	for _, option := range question.Options {
		state := ""
		style := mutedStyle
		if option.ID == question.CorrectOptionID {
			state = " [correct answer]"
			style = correctStyle
		}
		if option.ID == question.SelectedOptionID && option.ID != question.CorrectOptionID {
			state = " [your answer, incorrect]"
			style = incorrectStyle
		}
		if option.ID == question.SelectedOptionID && option.ID == question.CorrectOptionID {
			state = " [your answer, correct]"
		}
		lines = append(lines, style.Render(fmt.Sprintf("%s. %s%s", option.Label, option.Text, state)))
	}
	if question.SelectedOptionID == "" {
		lines = append(lines, warningStyle.Render("No answer selected."))
	}
	if question.Explanation != "" {
		lines = append(lines, "", sectionStyle.Render("Explanation"), question.Explanation)
	}
	return strings.Join(lines, "\n")
}

func (m Model) viewQuestionPreview() string {
	question := m.preview
	lines := []string{sectionStyle.Render("Question information")}
	if question.SubjectID != "" {
		subject := question.SubjectID
		for _, item := range m.questions.subjects {
			if item.ID == question.SubjectID {
				subject = item.Name
				break
			}
		}
		lines = append(lines, mutedStyle.Render("Subject: "+subject))
	}
	lines = append(lines, "", question.Statement, "")
	for _, option := range question.Options {
		line := fmt.Sprintf("%s. %s", option.Label, option.Text)
		if option.ID == question.CorrectOptionID {
			lines = append(lines, correctStyle.Render(line+"  [correct answer]"))
		} else {
			lines = append(lines, line)
		}
	}
	if question.Explanation != "" {
		lines = append(lines, "", sectionStyle.Render("Explanation"), question.Explanation)
	}
	return strings.Join(lines, "\n")
}

func (m Model) viewSubjectPreview() string {
	subject := m.subjectPreview
	status := "Active"
	if !subject.Active() {
		status = "Archived"
	}
	lines := []string{
		sectionStyle.Render("Subject information"),
		mutedStyle.Render("Status: " + status),
		"",
		subject.Name,
	}
	if subject.Description != "" {
		lines = append(lines, "", sectionStyle.Render("Description"), subject.Description)
	}
	return strings.Join(lines, "\n")
}

func (m Model) viewHistory() string {
	lines := []string{sectionStyle.Render("Exam history")}
	if len(m.history.items) == 0 {
		return strings.Join(append(lines, mutedStyle.Render("No exam attempts yet.")), "\n")
	}
	subjectWidth := 12
	for _, attempt := range m.history.items {
		subjectWidth = max(subjectWidth, min(24, lipgloss.Width(attempt.SubjectName)))
	}
	for index, attempt := range m.history.items {
		date := attempt.CreatedAt.Local().Format("2006-01-02 15:04")
		score := "—"
		questions := ""
		status := "in progress"
		if attempt.Completed() {
			score = fmt.Sprintf("%.0f%%", attempt.Score())
			questions = fmt.Sprintf("%d/%d", attempt.CorrectAnswers, len(attempt.Questions))
			status = completionLabel(attempt.CompletionReason)
		} else {
			answered := len(attempt.Questions) - unansweredCount(attempt)
			questions = fmt.Sprintf("%d/%d answered", answered, len(attempt.Questions))
		}
		row := strings.Join([]string{
			padColumn(date, 16),
			padColumn(compact(attempt.SubjectName, subjectWidth), subjectWidth),
			padColumn(score, 6),
			padColumn(questions, 16),
			status,
		}, "  ")
		if index == m.history.selected {
			lines = append(lines, selectedStyle.Render("> "+row))
		} else {
			lines = append(lines, "  "+row)
		}
	}
	return strings.Join(lines, "\n")
}

func padColumn(value string, width int) string {
	return value + strings.Repeat(" ", max(0, width-lipgloss.Width(value)))
}

func (m Model) breadcrumb() string {
	switch m.screen {
	case screenHome:
		if m.version == "" {
			return "Home"
		}
		return "Home  ·  " + m.version
	case screenSubjects:
		return "Home / Subjects"
	case screenQuestions:
		return "Home / Questions"
	case screenExamSetup:
		return "Home / Take exam"
	case screenExam:
		return "Exam in progress"
	case screenResults:
		return "Results"
	case screenQuestionPreview:
		return "Home / Questions"
	case screenSubjectPreview:
		return "Home / Subjects"
	case screenHistory:
		return "Home / History"
	case screenForm:
		if m.form == nil {
			return "Editor"
		}
		if m.form.kind == formQuestion {
			return "Home / Questions"
		}
		return "Home / Subjects"
	case screenSettings:
		return "Home / Settings"
	}
	return ""
}

// keyMap builds the compact one-line footer (ShortHelp) and the fuller,
// per-key explanation shown when the user presses "?" (FullHelp).
func (m Model) keyMap() appKeyMap {
	// add registers a key for the full help panel, and additionally for the
	// compact footer when shortDesc is non-empty. Some keys (search, filter,
	// preview, ...) are documented in full help only, to keep the footer short.
	add := func(short, full *[]key.Binding, keys, shortDesc, fullDesc string) {
		if shortDesc != "" {
			*short = append(*short, key.NewBinding(key.WithKeys(keys), key.WithHelp(keys, shortDesc)))
		}
		*full = append(*full, key.NewBinding(key.WithKeys(keys), key.WithHelp(keys, fullDesc)))
	}

	var short, full []key.Binding
	add(&short, &full, "?", "help", "toggle this help panel")
	if m.screen != screenForm {
		add(&short, &full, "q", "quit", "quit the application")
	}

	switch m.screen {
	case screenHome:
		add(&short, &full, "up/down", "navigate", "move the selection (also k/j)")
		add(&short, &full, "enter", "select", "open the highlighted menu item")
	case screenSubjects:
		add(&short, &full, "n", "new", "create a new subject")
		add(&short, &full, "e", "edit", "edit the selected subject")
		add(&short, &full, "enter", "view", "view the selected subject")
		if m.subjects.archived {
			add(&short, &full, "r", "restore", "restore the selected subject")
		} else {
			add(&short, &full, "a", "archive", "archive the selected subject (it must have no active questions)")
		}
		if m.subjects.archived {
			add(&short, &full, "tab", "active", "switch to active subjects")
		} else {
			add(&short, &full, "tab", "archived", "switch to archived subjects")
		}
		add(&short, &full, "up/down", "", "move the selection (also k/j)")
		add(&short, &full, "esc", "back", "return to the dashboard")
	case screenQuestions:
		add(&short, &full, "n", "new", "create a new question")
		add(&short, &full, "e", "edit", "edit the selected question")
		if m.questions.archived {
			add(&short, &full, "r", "restore", "restore the selected question (its subject must be active)")
		} else {
			add(&short, &full, "a", "archive", "archive the selected question")
		}
		add(&short, &full, "h/l", "page", "change page (also left/right, pgup/pgdn)")
		if m.questions.archived {
			add(&short, &full, "tab", "active", "switch to active questions")
		} else {
			add(&short, &full, "tab", "archived", "switch to archived questions")
		}
		add(&short, &full, "up/down", "", "move the selection (also k/j)")
		add(&short, &full, "f", "", "cycle the subject filter")
		add(&short, &full, "/", "", "search by question text")
		add(&short, &full, "enter", "", "preview the selected question")
		add(&short, &full, "esc", "back", "return to the dashboard")
	case screenExamSetup:
		add(&short, &full, "tab", "field", "move between fields (also shift+tab)")
		add(&short, &full, "left/right", "adjust", "adjust the focused field, or toggle a checkbox field")
		add(&short, &full, "space", "", "toggle the focused checkbox field")
		add(&short, &full, "s", "begin", "start the exam")
		add(&short, &full, "esc", "back", "return to the dashboard")
	case screenExam:
		if m.exam.navigator {
			add(&short, &full, "up/down", "navigate", "move the highlighted question (also k/j)")
			add(&short, &full, "enter", "jump", "jump to the highlighted question")
			add(&short, &full, "esc/g", "close", "close the question navigator")
		} else {
			add(&short, &full, "a-d,1-9", "answer", "select an answer for the current question")
			add(&short, &full, "n/p", "move", "move to the next/previous question (also left/right)")
			add(&short, &full, "g", "navigator", "open the question navigator")
			add(&short, &full, "s", "submit", "submit the exam")
		}
	case screenResults:
		add(&short, &full, "left/right", "review", "browse the reviewed questions (also up/down, p/n, k/j)")
		add(&short, &full, "b/esc", "back", "go back")
	case screenQuestionPreview:
		add(&short, &full, "b/esc", "back", "return to the question bank")
	case screenSubjectPreview:
		add(&short, &full, "b/esc", "back", "return to the subject list")
	case screenHistory:
		add(&short, &full, "up/down", "navigate", "move the selection (also k/j)")
		if item, ok := selectedAttempt(m.history); ok && !item.Completed() {
			add(&short, &full, "enter", "resume", "resume the selected attempt where you left off")
		} else {
			add(&short, &full, "enter", "review", "review the selected attempt")
		}
		add(&short, &full, "esc", "back", "return to the dashboard")
	case screenSettings:
		add(&short, &full, "up/down", "navigate", "choose a theme")
		add(&short, &full, "enter", "select", "apply the selected theme")
		add(&short, &full, "esc", "back", "return to the dashboard")
	case screenForm:
		add(&short, &full, "tab", "field", "move between fields (also shift+tab)")
		if m.form != nil && m.form.kind == formQuestion {
			add(&short, &full, "left/right", "", "change subject, or change the correct option")
			add(&short, &full, "space", "", "toggle the correct option")
			add(&short, &full, "f2/f3", "option +/-", "add or remove an answer option")
		}
		add(&short, &full, "ctrl+s", "save", "save and return")
		add(&short, &full, "esc", "cancel", "discard changes and return")
	}
	return appKeyMap{short: short, full: full}
}

type appKeyMap struct {
	short []key.Binding
	full  []key.Binding
}

func (k appKeyMap) ShortHelp() []key.Binding {
	return k.short
}

func (k appKeyMap) FullHelp() [][]key.Binding {
	return [][]key.Binding{k.full}
}

const (
	minimumWorkspaceWidth  = 68
	minimumWorkspaceHeight = 22
	maximumWorkspaceWidth  = 108
	questionsPerPage       = 12
	examSetupStep          = 5
)

var homeItems = []string{"Take exam", "Manage questions", "Manage subjects", "Exam history", "Settings", "Quit"}

var (
	workspaceStyle = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(lipgloss.Color("240"))
	mainPaneStyle  = lipgloss.NewStyle().Padding(1, 2)
	examPanelStyle = lipgloss.NewStyle().Padding(1, 2).Border(lipgloss.RoundedBorder()).BorderForeground(lipgloss.Color("39"))
	titleStyle     = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("45"))
	sectionStyle   = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("39"))
	selectedStyle  = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("230"))
	areaFocusStyle = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(lipgloss.Color("39")).Padding(0, 1)
	mutedStyle     = lipgloss.NewStyle().Foreground(lipgloss.Color("244"))
	successStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("42"))
	errorStyle     = lipgloss.NewStyle().Foreground(lipgloss.Color("196")).Bold(true)
	warningStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("214"))
	correctStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("42")).Bold(true)
	incorrectStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("196")).Bold(true)
)

func applyTheme(theme domain.Theme) {
	p := palettes[theme]
	if p.border == "" {
		p = palettes[domain.ThemeBlue]
	}
	workspaceStyle = workspaceStyle.BorderForeground(lipgloss.Color(p.border))
	examPanelStyle = examPanelStyle.BorderForeground(lipgloss.Color(p.panel))
	titleStyle = titleStyle.Foreground(lipgloss.Color(p.title))
	sectionStyle = sectionStyle.Foreground(lipgloss.Color(p.accent))
	selectedStyle = selectedStyle.Foreground(lipgloss.Color(p.accent))
	areaFocusStyle = areaFocusStyle.BorderForeground(lipgloss.Color(p.accent))
	mutedStyle = mutedStyle.Foreground(lipgloss.Color(p.muted))
	successStyle = successStyle.Foreground(lipgloss.Color(p.success))
	errorStyle = errorStyle.Foreground(lipgloss.Color(p.error))
	warningStyle = warningStyle.Foreground(lipgloss.Color(p.warning))
	correctStyle = correctStyle.Foreground(lipgloss.Color(p.success))
	incorrectStyle = incorrectStyle.Foreground(lipgloss.Color(p.error))
}

type themePalette struct{ border, panel, title, accent, muted, success, error, warning string }

var palettes = map[domain.Theme]themePalette{
	domain.ThemeBlue:       {"240", "39", "45", "39", "244", "42", "196", "214"},
	domain.ThemeDracula:    {"61", "141", "212", "141", "103", "84", "203", "228"},
	domain.ThemeNord:       {"110", "109", "152", "110", "103", "108", "174", "215"},
	domain.ThemeCatppuccin: {"147", "183", "189", "147", "102", "151", "211", "222"},
	domain.ThemeGruvbox:    {"136", "166", "214", "208", "243", "142", "167", "214"},
}

var themeNames = []string{"Blue (Default)", "Dracula", "Nord", "Catppuccin", "Gruvbox"}

func themeIndex(theme domain.Theme) int {
	for index, candidate := range []domain.Theme{domain.ThemeBlue, domain.ThemeDracula, domain.ThemeNord, domain.ThemeCatppuccin, domain.ThemeGruvbox} {
		if theme == candidate {
			return index
		}
	}
	return 0
}
func themeAt(index int) domain.Theme {
	themes := []domain.Theme{domain.ThemeBlue, domain.ThemeDracula, domain.ThemeNord, domain.ThemeCatppuccin, domain.ThemeGruvbox}
	if index >= 0 && index < len(themes) {
		return themes[index]
	}
	return domain.ThemeBlue
}

func menuLine(selected bool, text string) string {
	if selected {
		return selectedStyle.Render("> " + text)
	}
	return "  " + text
}

func answerLine(selected bool, label, text string) string {
	prefix := fmt.Sprintf("%s. %s", label, text)
	if selected {
		return selectedStyle.Render("▶ " + prefix)
	}
	return fmt.Sprintf("          %s", prefix)
}

func metric(label string, value int) string {
	return sectionStyle.Render(fmt.Sprintf("%d", value)) + " " + mutedStyle.Render(label)
}

func focusedLine(focused bool, label, value string) string {
	line := fmt.Sprintf("%-22s %s", label+":", value)
	if focused {
		return selectedStyle.Render("▶ " + line)
	}
	return line
}

func completionLabel(reason domain.CompletionReason) string {
	switch reason {
	case domain.CompletionExpired:
		return "time expired"
	case domain.CompletionManual:
		return "completed"
	case "":
		return "preview"
	default:
		return string(reason)
	}
}

func boolLabel(value bool) string {
	if value {
		return "On"
	}
	return "Off"
}

func progressLine(current, total int) string {
	if total == 0 {
		return ""
	}
	current = min(total, max(0, current))
	filled := current * 20 / total
	percentage := current * 100 / total
	return fmt.Sprintf("Progress [%s%s] %3d%%", strings.Repeat("█", filled), strings.Repeat("░", 20-filled), percentage)
}

func formatDuration(duration time.Duration) string {
	if duration == 0 {
		return "untimed"
	}
	if duration < 0 {
		duration = 0
	}
	return fmt.Sprintf("%02d:%02d", int(duration.Minutes()), int(duration.Seconds())%60)
}

func completionDuration(attempt domain.ExamAttempt) string {
	if attempt.CompletedAt == nil || attempt.StartedAt.IsZero() {
		return "not available"
	}
	duration := attempt.CompletedAt.Sub(attempt.StartedAt)
	if duration < 0 {
		return "not available"
	}
	return formatDuration(duration)
}

func (s *setupState) adjustQuestionCount(direction int) {
	maximum := s.maximumQuestionCount()
	if maximum == 0 {
		return
	}
	if direction < 0 && s.questionCount == examSetupStep {
		s.questionCount = 1
		return
	}
	if direction > 0 && s.questionCount == 1 {
		s.questionCount = min(maximum, examSetupStep)
		return
	}
	s.questionCount = min(maximum, max(examSetupStep, s.questionCount+direction*examSetupStep))
}

func (s *setupState) normalizeQuestionCount() {
	maximum := s.maximumQuestionCount()
	if maximum == 0 {
		s.questionCount = 0
		return
	}
	if s.questionCount == 1 {
		return
	}
	s.questionCount = min(maximum, max(examSetupStep, s.questionCount/examSetupStep*examSetupStep))
}

func (s setupState) maximumQuestionCount() int {
	if s.selectedSubject < 0 || s.selectedSubject >= len(s.subjects) {
		return 0
	}
	available := s.available[s.subjects[s.selectedSubject].ID]
	if available > 0 && available < examSetupStep {
		return 1
	}
	return available / examSetupStep * examSetupStep
}

func compact(value string, limit int) string {
	value = strings.Join(strings.Fields(value), " ")
	if len(value) <= limit {
		return value
	}
	return value[:limit-3] + "..."
}

func selectedSubject(state subjectState) (domain.Subject, bool) {
	if len(state.items) == 0 {
		return domain.Subject{}, false
	}
	return state.items[state.selected], true
}

func selectedQuestion(state questionState) (domain.Question, bool) {
	if len(state.items) == 0 {
		return domain.Question{}, false
	}
	return state.items[state.selected], true
}

func selectedAttempt(state historyState) (domain.ExamAttempt, bool) {
	if len(state.items) == 0 {
		return domain.ExamAttempt{}, false
	}
	return state.items[state.selected], true
}

func previewAttempt(question domain.Question) domain.ExamAttempt {
	attempt := domain.ExamAttempt{Questions: []domain.QuestionSnapshot{{
		OriginalQuestionID: question.ID,
		Statement:          question.Statement,
		Options:            append([]domain.Option(nil), question.Options...),
		CorrectOptionID:    question.CorrectOptionID,
		Explanation:        question.Explanation,
	}}}
	return attempt
}

func answerForKey(question domain.QuestionSnapshot, pressed string) (string, bool) {
	for index, option := range question.Options {
		if pressed == strconv.Itoa(index+1) || strings.EqualFold(pressed, option.Label) {
			return option.ID, true
		}
	}
	return "", false
}

func firstUnansweredIndex(attempt domain.ExamAttempt) int {
	for index, question := range attempt.Questions {
		if question.SelectedOptionID == "" {
			return index
		}
	}
	return 0
}

func unansweredCount(attempt domain.ExamAttempt) int {
	count := 0
	for _, question := range attempt.Questions {
		if question.SelectedOptionID == "" {
			count++
		}
	}
	return count
}

func clampIndex(index, length int) int {
	if length <= 0 {
		return 0
	}
	if index < 0 {
		return 0
	}
	if index >= length {
		return length - 1
	}
	return index
}

func wrapIndex(index, length int) int {
	if length <= 0 {
		return 0
	}
	return (index%length + length) % length
}

func userError(err error) string {
	return "Unable to complete that action: " + err.Error()
}
