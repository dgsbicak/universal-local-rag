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
	Doc          GeneratedDocument // The document containing the fact.
	Query        string            // The natural language query to test against the doc.
	Fact         string            // The ground truth fact used for verification.
	NegativeFact string            // A same-subject fact with a different relation.
	QueryType    string            // "easy" or "paraphrase".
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
	cases := make([]AccuracyCase, 0, factCount*2)
	allDocs := make([]GeneratedDocument, 0, factCount*2+distractorCount)
	negativeFacts := make([]string, factCount)

	// 1. Generate Facts and Accuracy Cases
	for i := 0; i < factCount; i++ {
		fact := g.generateFact(i, 2) // moderate complexity
		content := g.generateContentWithFact(fact, 2)
		doc := GeneratedDocument{
			Content: content,
			Fact:    fact,
		}
		cases = append(cases,
			AccuracyCase{Doc: doc, Query: g.generateEasyQuery(fact), Fact: fact, QueryType: "easy"},
			AccuracyCase{Doc: doc, Query: g.generateParaphrasedQuery(fact), Fact: fact, QueryType: "paraphrase"},
		)
		allDocs = append(allDocs, doc)
	}

	// 2. Generate hard negatives with the same subject and a different relation.
	for i := 0; i < factCount; i++ {
		subject, action, object := g.parseFact(cases[i*2].Fact)
		negativeAction := g.getDifferentAction(action)
		negativeObject := g.getDifferentObject(object)
		negFact := fmt.Sprintf("%s %s %s (ID: %d)", subject, negativeAction, negativeObject, i+1000)
		negativeFacts[i] = negFact
		content := g.generateContentWithFact(negFact, 2)
		allDocs = append(allDocs, GeneratedDocument{
			Content: content,
			Fact:    negFact,
		})
	}
	for i := range cases {
		cases[i].NegativeFact = negativeFacts[i/2]
	}

	// 3. Generate Distractors (pure noise docs to fill volume)
	for i := 0; i < distractorCount; i++ {
		content := g.generateRandomText(200 + g.rng.Intn(300))
		if i%2 == 0 && factCount > 0 {
			_, action, object := g.parseFact(cases[(i%factCount)*2].Fact)
			content = fmt.Sprintf("Archive note: records about the relation %q and %s appear in this section. %s", action, object, content)
		}
		doc := GeneratedDocument{Content: content}
		allDocs = append(allDocs, doc)
	}

	return cases, allDocs
}

func (g *Generator) generateEasyQuery(fact string) string {
	subject, action, _ := g.parseFact(fact)
	switch action {
	case "is located in":
		return fmt.Sprintf("Where is %s located?", subject)
	case "communicates through":
		return fmt.Sprintf("How does %s communicate?", subject)
	case "originated from":
		return fmt.Sprintf("What is the origin of %s?", subject)
	case "protects":
		return fmt.Sprintf("What does %s protect?", subject)
	case "controls":
		return fmt.Sprintf("What does %s control?", subject)
	default:
		return fmt.Sprintf("What is known about %s?", subject)
	}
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

	subject := fmt.Sprintf("%s %04d", subjects[g.rng.Intn(len(subjects))], index)
	action := actions[g.rng.Intn(len(actions))]
	object := objects[g.rng.Intn(len(objects))]

	return fmt.Sprintf("%s %s %s (ID: %d)", subject, action, object, index)
}

func (g *Generator) generateParaphrasedQuery(fact string) string {
	subject, action, _ := g.parseFact(fact)
	switch action {
	case "is located in":
		return fmt.Sprintf("In what region can %s be found?", subject)
	case "communicates through":
		return fmt.Sprintf("What channel does %s use to communicate?", subject)
	case "originated from":
		return fmt.Sprintf("What is the point of origin for %s?", subject)
	case "protects":
		return fmt.Sprintf("Which thing is under %s's protection?", subject)
	case "controls":
		return fmt.Sprintf("Which thing is governed by %s?", subject)
	default:
		return fmt.Sprintf("What is known about %s?", subject)
	}
}

func (g *Generator) getDifferentAction(action string) string {
	actions := []string{"is located in", "communicates through", "originated from", "protects", "controls"}
	choices := make([]string, 0, len(actions)-1)
	for _, candidate := range actions {
		if candidate != action {
			choices = append(choices, candidate)
		}
	}
	return choices[g.rng.Intn(len(choices))]
}

func (g *Generator) getDifferentObject(object string) string {
	for {
		candidate := g.getRandomObject()
		if candidate != object {
			return candidate
		}
	}
}

func (g *Generator) parseFact(fact string) (string, string, string) {
	content := strings.SplitN(fact, " (ID:", 2)[0]
	actions := []string{"is located in", "communicates through", "originated from", "protects", "controls"}
	for _, action := range actions {
		if index := strings.Index(content, action); index >= 0 {
			subject := strings.TrimSpace(content[:index])
			object := strings.TrimSpace(content[index+len(action):])
			return subject, action, object
		}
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
