package generator

import (
	"fmt"
	"strings"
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

func TestGenerator_GenerateAccuracyCorpusQueriesIdentifyFacts(t *testing.T) {
	gen := New(42)
	cases, docs := gen.GenerateAccuracyCorpus(20, 50)
	if len(cases) != 20 || len(docs) != 90 {
		t.Fatalf("got %d cases and %d documents, want 20 and 90", len(cases), len(docs))
	}

	queries := make(map[string]struct{}, len(cases))
	facts := make(map[string]struct{}, len(cases))
	for i, testCase := range cases {
		if _, exists := queries[testCase.Query]; exists {
			t.Errorf("query %q is duplicated", testCase.Query)
		}
		queries[testCase.Query] = struct{}{}
		if _, exists := facts[testCase.Fact]; exists {
			t.Errorf("fact %q is duplicated", testCase.Fact)
		}
		facts[testCase.Fact] = struct{}{}

		_, _, object := gen.parseFact(testCase.Fact)
		if !strings.Contains(testCase.Query, object) || strings.Contains(testCase.Query, strings.SplitN(testCase.Fact, " (ID:", 2)[0]) {
			t.Errorf("query %q does not paraphrase and disambiguate its target fact %q", testCase.Query, testCase.Fact)
		}
		if !strings.Contains(testCase.Query, fmt.Sprintf("record %d", i)) {
			t.Errorf("query %q does not identify its record", testCase.Query)
		}
		if !strings.Contains(testCase.Doc.Content, testCase.Fact) {
			t.Errorf("document does not contain its ground-truth fact %q", testCase.Fact)
		}
	}
}
