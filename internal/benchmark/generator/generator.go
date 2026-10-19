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

// GenerateSemanticFacts generates documents that contain specific, verifiable facts.
// This is used to test retrieval accuracy (Hit Rate, MRR, etc.).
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

func (g *Generator) generateContentWithFact(fact string, complexity int) string {
filler := g.generateRandomText(100 + g.rng.Intn(complexity*50))
return fmt.Sprintf("%s %s %s", filler, fact, filler)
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
"Exploring the unknown is a fundamental human instinct.",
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
