package chunker

import (
	"testing"
)

func TestSplitText(t *testing.T) {
	t.Run("EmptyText", func(t *testing.T) {
		c := NewChunker(10, 2, 0)
		results := c.SplitText("")
		if len(results) != 0 {
			t.Errorf("expected 0 results, got %d", len(results))
		}
	})

	t.Run("ASCII", func(t *testing.T) {
		c := NewChunker(5, 2, 0)
		text := "abcdefghij" // 10 chars
		// chunkSize=5, overlap=2 => step=3
		// 1. start=0, end=5. text[0:5] = "abcde"
		// 2. start=3, end=8. text[3:8] = "defgh"
		// 3. start=6, end=10. text[6:10] = "ghij"
		// 4. start=9, end=10. text[9:10] = "j"
		results := c.SplitText(text)
		if len(results) != 4 {
			t.Errorf("expected 4 results, got %d", len(results))
		}
		if results[0].Text != "abcde" {
			t.Errorf("expected 'abcde', got '%s'", results[0].Text)
		}
		if results[1].Text != "defgh" {
			t.Errorf("expected 'defgh', got '%s'", results[1].Text)
		}
		if results[2].Text != "ghij" {
			t.Errorf("expected 'ghij', got '%s'", results[2].Text)
		}
		if results[3].Text != "j" {
			t.Errorf("expected 'j', got '%s'", results[3].Text)
		}
	})

	t.Run("Unicode", func(t *testing.T) {
		c := NewChunker(2, 1, 0)
		text := "🚀⭐abc" // 5 runes
		// chunkSize=2, overlap=1 => step=1
		// 1. start=0, end=2. text[0:7] = "🚀⭐"
		// 2. start=1, end=3. text[4:8] = "⭐a"
		// 3. start=2, end=4. text[7:9] = "ab"
		// 4. start=3, end=5. text[8:10] = "bc"
		// 5. start=4, end=5. text[9:10] = "c"
		results := c.SplitText(text)
		if len(results) != 5 {
			t.Errorf("expected 5 results, got %d", len(results))
		}
		if results[0].Text != "🚀⭐" {
			t.Errorf("expected '🚀⭐', got '%s'", results[0].Text)
		}
		if results[1].Text != "⭐a" {
			t.Errorf("expected '⭐a', got '%s'", results[1].Text)
		}
		if results[2].Text != "ab" {
			t.Errorf("expected 'ab', got '%s'", results[2].Text)
		}
		if results[3].Text != "bc" {
			t.Errorf("expected 'bc', got '%s'", results[3].Text)
		}
		if results[4].Text != "c" {
			t.Errorf("expected 'c', got '%s'", results[4].Text)
		}
	})

	t.Run("OverlapLargerThanChunkSize", func(t *testing.T) {
		c := NewChunker(5, 10, 0)
		text := "abcdefghij"
		results := c.SplitText(text)
		if len(results) != 1 {
			t.Errorf("expected 1 result, got %d", len(results))
		}
	})
}
