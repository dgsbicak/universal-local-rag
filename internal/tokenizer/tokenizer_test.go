package tokenizer

import (
	"testing"
)

func TestNewFromVocabFile_Error(t *testing.T) {
	// Test with non-existent file
	_, err := NewFromVocabFile("non_existent_file.txt")
	if err == nil {
		t.Error("expected error for non-existent file, got nil")
	}
}

func TestWordPiece(t *testing.T) {
	// Mock vocab
	vocab := map[string]int64{
		"[PAD]": 0,
		"[UNK]": 100,
		"[CLS]": 10,
		"[SEP]": 11,
		"play":  20,
		"##ing": 21,
		"un":    22,
		"##happy": 23,
		"a":     24,
		"##b":   25,
		"##c":   26,
	}
	tokenizer := &Tokenizer{vocab: vocab}

	tests := []struct {
		word     string
		expected []string
	}{
		{"play", []string{"play"}},
		{"playing", []string{"play", "##ing"}},
		{"unhappy", []string{"un", "##happy"}},
		{"abc", []string{"a", "##b", "##c"}},
		{"extremelylongwordthatisovertwenty", []string{"[UNK]"}},
		{"unknown", []string{"un", "[UNK]"}},
	}

	for _, tt := range tests {
		t.Run(tt.word, func(t *testing.T) {
			got := tokenizer.wordPiece(tt.word)
			if len(got) != len(tt.expected) {
				t.Errorf("wordPiece(%q) len = %d, want %d", tt.word, len(got), len(tt.expected))
				return
			}
			for i := range got {
				if got[i] != tt.expected[i] {
					t.Errorf("wordPiece(%q) at index %d = %q, want %q", tt.word, i, got[i], tt.expected[i])
				}
			}
		})
	}
}

func TestEncode(t *testing.T) {
	vocab := map[string]int64{
		"[PAD]": 0,
		"[UNK]": 100,
		"[CLS]": 10,
		"[SEP]": 11,
		"hello": 20,
		"world": 21,
	}
	tokenizer := &Tokenizer{vocab: vocab}

	t.Run("Simple sentence", func(t *testing.T) {
		text := "Hello world"
		inputIDs, attentionMask, typeIDs := tokenizer.Encode(text, true)

		// Expected tokens: [CLS], hello, world, [SEP]
		// IDs: 10, 20, 21, 11
		expectedIDs := []int64{10, 20, 21, 11}
		if len(inputIDs) != len(expectedIDs) {
			t.Fatalf("got %d IDs, want %d", len(inputIDs), len(expectedIDs))
		}
		for i := range inputIDs {
			if inputIDs[i] != expectedIDs[i] {
				t.Errorf("at index %d: got %d, want %d", i, inputIDs[i], expectedIDs[i])
			}
		}
		if len(attentionMask) != len(inputIDs) || len(typeIDs) != len(inputIDs) {
			t.Errorf("mask/typeIDs length mismatch")
		}
		for _, m := range attentionMask {
			if m != 1 {
				t.Errorf("attentionMask should be 1, got %d", m)
			}
		}
		for _, tid := range typeIDs {
			if tid != 0 {
				t.Errorf("typeID should be 0, got %d", tid)
			}
		}
	})

	t.Run("Without special tokens", func(t *testing.T) {
		text := "hello"
		inputIDs, _, _ := tokenizer.Encode(text, false)
		expectedIDs := []int64{20}
		if len(inputIDs) != len(expectedIDs) {
			t.Fatalf("got %d IDs, want %d", len(inputIDs), len(expectedIDs))
		}
		if inputIDs[0] != expectedIDs[0] {
			t.Errorf("got %d, want %d", inputIDs[0], expectedIDs[0])
		}
	})
}
