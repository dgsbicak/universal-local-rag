package generator

import (
	"testing"
)

func TestGenerator_GenerateSemanticFacts(t *testing.T) {
	gen := New(42)
	count := 10
	docs := gen.GenerateSemanticFacts(count, 5)

	if len(docs) != count {
		t.Errorf("expected %d docs, got %d", count, len(docs))
	}

	for i, doc := range docs {
		if doc.Fact == "" {
			t.Errorf("doc %d has no fact", i)
		}
		if doc.Content == "" {
			t.Errorf("doc %d has no content", i)
		}
		// Basic check that the fact is in the content
		found := false
		for j := 0; j <= len(doc.Content)-len(doc.Fact); j++ {
			if doc.Content[j:j+len(doc.Fact)] == doc.Fact {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("doc %d content does not contain the fact", i)
		}
	}
}

func TestGenerator_GenerateBulkNoise(t *testing.T) {
	gen := New(42)
	size := int64(1000)
	noise := gen.GenerateBulkNoise(size)

	if len(noise) != int(size) {
		t.Errorf("expected %d bytes, got %d", size, len(noise))
	}
}

func TestGenerator_GenerateRandomDocuments(t *testing.T) {
	gen := New(42)
	count := 5
	avgSize := 100
	docs := gen.GenerateRandomDocuments(count, avgSize)

	if len(docs) != count {
		t.Errorf("expected %d docs, got %d", count, len(docs))
	}

	for _, doc := range docs {
		if len(doc.Content) == 0 {
			t.Error("document content is empty")
		}
	}
}
