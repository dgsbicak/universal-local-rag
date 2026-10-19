package tokenizer

import (
	"testing"
)

func TestWordPiece_NonASCII(t *testing.T) {
	// Mock vocab
	vocab := map[string]int64{
		"[PAD]": 0,
		"[UNK]": 100,
		"[CLS]": 10,
		"[SEP]": 11,
		"caf":   20,
		"é":     21,
		"##é":   22,
	}
	tokenizer := &Tokenizer{vocab: vocab, unkToken: "[UNK]", padToken: "[PAD]", maxSeqLen: 512, strategy: &WordPieceStrategy{}}

	tests := []struct {
		word     string
		expected []string
	}{
		{"café", []string{"caf", "##é"}},
		{"é", []string{"é"}},
		{"caféé", []string{"caf", "##é", "##é"}},
	}

	for _, tt := range tests {
		t.Run(tt.word, func(t *testing.T) {
			got := tokenizer.wordPiece(tt.word)
			if len(got) != len(tt.expected) {
				t.Fatalf("wordPiece(%q) len = %d, want %d", tt.word, len(got), len(tt.expected))
			}
			for i := range got {
				if got[i] != tt.expected[i] {
					t.Errorf("wordPiece(%q) at index %d = %q, want %q", tt.word, i, got[i], tt.expected[i])
				}
			}
		})
	}
}

func TestEncode_NonASCII(t *testing.T) {
	vocab := map[string]int64{
		"[PAD]": 0,
		"[UNK]": 100,
		"[CLS]": 10,
		"[SEP]": 11,
		"caf":   20,
		"é":     21,
		"##é":   22,
	}
	tokenizer := &Tokenizer{vocab: vocab, unkToken: "[UNK]", padToken: "[PAD]", maxSeqLen: 512, strategy: &WordPieceStrategy{}}

	t.Run("Non-ASCII sentence", func(t *testing.T) {
		text := "café"
		// Expected: [CLS], caf, ##é, [SEP]
		// IDs: 10, 20, 22, 11
		inputIDs, _, _ := tokenizer.Encode(text, true)
		expectedIDs := []int64{10, 20, 22, 11}
		if len(inputIDs) != len(expectedIDs) {
			t.Fatalf("got %d IDs, want %d", len(inputIDs), len(expectedIDs))
		}
		for i := range inputIDs {
			if inputIDs[i] != expectedIDs[i] {
				t.Errorf("at index %d: got %d, want %d", i, inputIDs[i], expectedIDs[i])
			}
		}
	})
}
