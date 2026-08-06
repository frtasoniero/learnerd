// Package seed provides optional demonstration data for Learnerd.
package seed

import (
	"context"
	"errors"
	"fmt"

	"github.com/frtasoniero/learnerd/internal/domain"
	"github.com/frtasoniero/learnerd/internal/service"
)

// ErrExistingData reports that sample data would be added to a non-empty store without force.
var ErrExistingData = errors.New("storage already contains subjects")

// Populate creates representative subjects and questions for demonstrations.
// It refuses a non-empty store unless force is explicitly set.
func Populate(ctx context.Context, application *service.Service, force bool) error {
	active, err := application.Subjects(ctx, false)
	if err != nil {
		return fmt.Errorf("check active subjects: %w", err)
	}
	archived, err := application.Subjects(ctx, true)
	if err != nil {
		return fmt.Errorf("check archived subjects: %w", err)
	}
	if !force && len(active)+len(archived) > 0 {
		return ErrExistingData
	}

	for _, definition := range sampleSubjects {
		subject, err := application.CreateSubject(ctx, definition.name, definition.description)
		if err != nil {
			return fmt.Errorf("create sample subject %q: %w", definition.name, err)
		}
		for _, question := range definition.questions {
			if err := createQuestion(ctx, application, subject.ID, question); err != nil {
				return fmt.Errorf("create sample question for %q: %w", definition.name, err)
			}
		}
	}
	return nil
}

type subjectDefinition struct {
	name        string
	description string
	questions   []questionDefinition
}

type questionDefinition struct {
	statement   string
	options     []string
	correct     int
	explanation string
}

func createQuestion(ctx context.Context, application *service.Service, subjectID string, definition questionDefinition) error {
	options := make([]domain.Option, len(definition.options))
	for index, text := range definition.options {
		option, err := application.NewOption(optionLabel(index), text)
		if err != nil {
			return err
		}
		options[index] = option
	}
	_, err := application.CreateQuestion(ctx, domain.Question{
		SubjectID:       subjectID,
		Statement:       definition.statement,
		Options:         options,
		CorrectOptionID: options[definition.correct].ID,
		Explanation:     definition.explanation,
	})
	return err
}

func optionLabel(index int) string {
	const labels = "ABCDEFGHIJKLMNOPQRSTUVWXYZ"
	return string(labels[index])
}

var sampleSubjects = []subjectDefinition{
	{
		name:        "Mathematics",
		description: "Core arithmetic and algebra practice.",
		questions: []questionDefinition{
			{statement: "What is 12 multiplied by 8?", options: []string{"86", "96", "104", "108"}, correct: 1, explanation: "12 x 8 equals 96."},
			{statement: "Solve 3x + 5 = 20.", options: []string{"x = 3", "x = 5", "x = 8", "x = 15"}, correct: 1, explanation: "Subtract 5 to get 3x = 15, then divide by 3."},
			{statement: "Which number is prime?", options: []string{"21", "27", "29", "33"}, correct: 2, explanation: "29 has no positive divisors other than 1 and itself."},
		},
	},
	{
		name:        "Biology",
		description: "Foundational life science questions.",
		questions: []questionDefinition{
			{statement: "Which organelle produces most cellular ATP?", options: []string{"Nucleus", "Mitochondrion", "Ribosome", "Golgi apparatus"}, correct: 1, explanation: "Mitochondria are the main site of aerobic ATP production."},
			{statement: "What molecule carries genetic information in most organisms?", options: []string{"DNA", "ATP", "Glucose", "Lipid"}, correct: 0, explanation: "DNA stores hereditary information."},
			{statement: "Which process allows plants to convert light into chemical energy?", options: []string{"Respiration", "Digestion", "Photosynthesis", "Fermentation"}, correct: 2, explanation: "Photosynthesis uses light energy to make sugars from carbon dioxide and water."},
		},
	},
	{
		name:        "World History",
		description: "Major events and institutions.",
		questions: []questionDefinition{
			{statement: "Which event began in 1789 in France?", options: []string{"The French Revolution", "The Industrial Revolution", "The Reformation"}, correct: 0, explanation: "The French Revolution began with a political and social crisis in 1789."},
			{statement: "The Magna Carta was first issued in which country?", options: []string{"Spain", "England", "Italy", "Portugal"}, correct: 1, explanation: "King John of England sealed the Magna Carta in 1215."},
			{statement: "Which organization was formed after World War II to promote international cooperation?", options: []string{"League of Nations", "United Nations", "European Union", "NATO"}, correct: 1, explanation: "The United Nations was founded in 1945."},
		},
	},
}
