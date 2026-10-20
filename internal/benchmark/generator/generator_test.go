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
	if len(cases) != 40 || len(docs) != 90 {
		t.Fatalf("got %d cases and %d documents, want 40 and 90", len(cases), len(docs))
	}

	queries := make(map[string]struct{}, len(cases))
	facts := make(map[string]struct{}, len(cases)/2)
	for i, testCase := range cases {
		if _, exists := queries[testCase.Query]; exists {
			t.Errorf("query %q is duplicated", testCase.Query)
		}
		queries[testCase.Query] = struct{}{}
		if testCase.QueryType == "easy" {
			if _, exists := facts[testCase.Fact]; exists {
				t.Errorf("fact %q is duplicated", testCase.Fact)
			}
			facts[testCase.Fact] = struct{}{}
		}

		_, _, object := gen.parseFact(testCase.Fact)
		if strings.Contains(testCase.Query, object) || strings.Contains(testCase.Query, fmt.Sprintf("record %d", i/2)) {
			t.Errorf("query %q leaks the answer or record ID for fact %q", testCase.Query, testCase.Fact)
		}
		if subject, _, _ := gen.parseFact(testCase.Fact); !strings.Contains(testCase.Query, subject) {
			t.Errorf("query %q does not identify its target entity %q", testCase.Query, subject)
		}
		if !strings.Contains(testCase.Doc.Content, testCase.Fact) {
			t.Errorf("document does not contain its ground-truth fact %q", testCase.Fact)
		}
		targetSubject, targetAction, _ := gen.parseFact(testCase.Fact)
		negativeSubject, negativeAction, _ := gen.parseFact(testCase.NegativeFact)
		if targetSubject != negativeSubject || targetAction == negativeAction {
			t.Errorf("negative fact %q must share subject %q and use a different relation from %q", testCase.NegativeFact, targetSubject, targetAction)
		}
	}
	if len(facts) != 20 {
		t.Errorf("got %d unique target facts, want 20", len(facts))
	}
}
