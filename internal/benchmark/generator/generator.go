package generator

import (
	"fmt"
	"math/rand"
	"strings"
)

// Mode defines the type of data to be generated.
type Mode int

const (
	ModeSemantic Mode = iota
	ModeVolume
	ModeNoise
)

// AccuracyCase represents a single testing instance for retrieval accuracy.
type AccuracyCase struct {
	Doc   GeneratedDocument // The document containing the fact.
	Query string            // The natural language query to test against the doc.
	Fact  string            // The ground truth fact used for verification.
}

// GeneratedDocument represents a document produced by the generator.
type GeneratedDocument struct {
	Content string
	Fact    string // The ground truth fact contained in the content, if any.
}

// Generator produces synthetic datasets for benchmarking.
type Generator struct {
	rng *rand.Rand
}

// New creates a new Generator with a given seed for reproducibility.
func New(seed int64) *Generator {
	return &Generator{
		rng: rand.New(rand.NewSource(seed)),
	}
}

// GenerateAccuracyCorpus produces a structured set of documents and queries for evaluation.
// It returns the accuracy cases (fact + query pairs) and all documents to be ingested into the vector DB.
func (g *Generator) GenerateAccuracyCorpus(factCount int, distractorCount int) ([]AccuracyCase, []GeneratedDocument) {
	cases := make([]AccuracyCase, factCount)
	allDocs := make([]GeneratedDocument, 0, factCount+distractorCount)

	// 1. Generate Facts and Accuracy Cases
	for i := 0; i < factCount; i++ {
		fact := g.generateFact(i, 2) // moderate complexity
		content := g.generateContentWithFact(fact, 2)
		doc := GeneratedDocument{
			Content: content,
			Fact:    fact,
		}
		cases[i] = AccuracyCase{
			Doc:   doc,
			Query: g.generateParaphrasedQuery(fact),
			Fact:  fact,
		}
		allDocs = append(allDocs, doc)
	}

	// 2. Generate Hard Negatives (same subject/action, different object/index)
	for i := 0; i < factCount; i++ {
		// For every fact, generate a 'near miss' - same subject and action, but a random object
		subject, action, _ := g.parseFact(cases[i].Fact)
		negObj := g.getRandomObject()
		negFact := fmt.Sprintf("%s %s %s (ID: %d)", subject, action, negObj, i+1000) // different ID
		content := g.generateContentWithFact(negFact, 2)
		allDocs = append(allDocs, GeneratedDocument{
			Content: content,
			Fact:    negFact,
		})
	}

	// 3. Generate Distractors (pure noise docs to fill volume)
	for i := 0; i < distractorCount; i++ {
		doc := GeneratedDocument{
			Content: g.generateRandomText(200 + g.rng.Intn(300)),
		}
		allDocs = append(allDocs, doc)
	}

	return cases, allDocs
}

// GenerateSemanticFacts generates documents that contain specific, verifiable facts.
// [DEPRECATED: Use GenerateAccuracyCorpus for modern benchmarks]
func (g *Generator) GenerateSemanticFacts(count int, complexity int) []GeneratedDocument {
	docs := make([]GeneratedDocument, count)
	for i := 0; i < count; i++ {
		fact := g.generateFact(i, complexity)
		content := g.generateContentWithFact(fact, complexity)
		docs[i] = GeneratedDocument{
			Content: content,
			Fact:    fact,
		}
	}
	return docs
}

// GenerateBulkNoise generates a large amount of random text to test volume and throughput.
func (g *Generator) GenerateBulkNoise(totalBytes int64) string {
	return g.generateRandomText(int(totalBytes))
}

// GenerateRandomDocuments generates a set of random documents for noise testing.
func (g *Generator) GenerateRandomDocuments(count int, avgSize int) []GeneratedDocument {
	docs := make([]GeneratedDocument, count)
	for i := 0; i < count; i++ {
		size := g.rng.Intn(avgSize*2)/2 + 1 // Size between 1 and avgSize
		if size <= 0 {
			size = 1
		}
		content := g.generateRandomText(size)
		docs[i] = GeneratedDocument{
			Content: content,
		}
	}
	return docs
}

func (g *Generator) generateFact(index int, complexity int) string {
	subjects := []string{"The planet", "A mysterious entity", "The ancient artifact", "The lost civilization", "A digital consciousness"}
	actions := []string{"is located in", "communicates through", "originated from", "protects", "controls"}
	objects := []string{"the Andromeda galaxy", "a quantum processor", "the deep sea trenches", "a forgotten dimension", "the center of the sun"}

	subject := subjects[g.rng.Intn(len(subjects))]
	action := actions[g.rng.Intn(len(actions))]
	object := objects[g.rng.Intn(len(objects))]

	return fmt.Sprintf("%s %s %s (ID: %d)", subject, action, object, index)
}

func (g *Generator) generateParaphrasedQuery(fact string) string {
	subject, action, object := g.parseFact(fact)
	id := ""
	if parts := strings.SplitN(fact, "(ID:", 2); len(parts) == 2 {
		id = strings.TrimSuffix(strings.TrimSpace(parts[1]), ")")
	}
	cleanSubject := strings.TrimPrefix(subject, "The ")
	switch action {
	case "is located in":
		return fmt.Sprintf("Where is %s based? The location is %s (record %s).", cleanSubject, object, id)
	case "communicates through":
		return fmt.Sprintf("What does %s use to communicate? Look for %s in record %s.", cleanSubject, object, id)
	case "originated from":
		return fmt.Sprintf("Where did %s come from? Look for %s in record %s.", cleanSubject, object, id)
	case "protects":
		return fmt.Sprintf("What does %s safeguard? The protected thing is %s (record %s).", cleanSubject, object, id)
	case "controls":
		return fmt.Sprintf("What is governed by %s? Look for %s in record %s.", cleanSubject, object, id)
	default:
		return fmt.Sprintf("What fact connects %s with %s? Check record %s.", cleanSubject, object, id)
	}
}

func (g *Generator) parseFact(fact string) (string, string, string) {
	parts := strings.Split(fact, " (ID:")
	if len(parts) == 0 {
		return "", "", ""
	}

	content := parts[0]
	subjects := []string{"The planet", "A mysterious entity", "The ancient artifact", "The lost civilization", "A digital consciousness"}
	actions := []string{"is located in", "communicates through", "originated from", "protects", "controls"}

	for _, s := range subjects {
		if strings.HasPrefix(content, s) {
			remaining := strings.TrimPrefix(content, s)
			remaining = strings.TrimSpace(remaining)
			for _, a := range actions {
				if strings.HasPrefix(remaining, a) {
					obj := strings.TrimSpace(strings.TrimPrefix(remaining, a))
					return s, a, obj
				}
			}
		}
	}

	words := strings.Fields(content)
	if len(words) >= 5 {
		return words[0] + " " + words[1], words[2] + " " + words[3], words[4]
	}

	return content, "", ""
}

func (g *Generator) getRandomObject() string {
	objects := []string{"the Andromeda galaxy", "a quantum processor", "the deep sea trenches", "a forgotten dimension", "the center of the sun"}
	return objects[g.rng.Intn(len(objects))]
}

func (g *Generator) generateContentWithFact(fact string, complexity int) string {
	filler := g.generateRandomText(25 + g.rng.Intn(complexity*10))
	id := ""
	if parts := strings.SplitN(fact, "(ID:", 2); len(parts) == 2 {
		id = strings.TrimSuffix(strings.TrimSpace(parts[1]), ")")
	}
	return fmt.Sprintf("Record ID %s. Verified fact: %s. Context: %s", id, fact, filler)
}

func (g *Generator) generateRandomText(size int) string {
	sentences := []string{
		"The quick brown fox jumps over the lazy dog.",
		"In a land far away, adventure awaits those who seek it.",
		"Technological advancements continue to reshape our world every day.",
		"Research suggests that consistent practice leads to mastery.",
		"A quiet moment in the forest can be truly rejuvenating.",
		"The stars twinkle brightly in the clear night sky.",
		"Deep within the ocean, strange creatures dwell in darkness.",
		"History is often written by those who witness its turning points.",
		"Artificial intelligence is transforming how we interact with data.",
		"Every sunrise brings a new opportunity for growth and discovery.",
		"The mountain peaks were covered in a thick blanket of snow.",
		"Ancient ruins tell stories of civilizations long past.",
		"Quantum computing promises to revolutionize computational speed.",
		"A gentle breeze rustled the leaves of the old oak tree.",
		"Ocean currents influence global climate patterns significantly.",
	}

	if size <= 0 {
		return ""
	}

	var builder strings.Builder
	for builder.Len() < size && builder.Len() < size*2 {
		sentence := sentences[g.rng.Intn(len(sentences))]
		builder.WriteString(sentence)
		builder.WriteString(" ")
		if builder.Len() > size && builder.Len() < size+50 {
			break
		}
	}

	res := builder.String()
	if len(res) > size {
		return res[:size]
	}
	return res
}
