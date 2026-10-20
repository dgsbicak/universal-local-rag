package tokenizer

import (
	"testing"
)

func TestNewFromVocabFile_Basic(t *testing.T) {
	tokenizer, err := NewFromVocabFile("testfixtures/mini-vocab.txt", 512, "[PAD]", "[UNK]", "wordpiece")
	if err != nil {
		t.Fatalf("Failed to create tokenizer: %v", err)
	}

	maxLen := tokenizer.GetMaxSeqLen()
	if maxLen != 512 {
		t.Errorf("Expected MaxSeqLen=512, got %d", maxLen)
	}
}
