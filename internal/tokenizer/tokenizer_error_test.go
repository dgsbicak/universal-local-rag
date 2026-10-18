package tokenizer_test

import (
	"os"
	"strings"
	"testing"
)

func TestTokenizer_NewFromVocabFile_ErrorCases(t *testing.T) {
	t.Run("MissingPadToken", func(t *testing.T) {
		vocabContent := []byte(`word1 0
word2 1
[UNK] 100`)
		
		tempFile := t.TempDir() + "/vocab_no_pad.txt"
		if err := os.WriteFile(tempFile, vocabContent, 0644); err != nil {
			t.Fatalf("Failed to create temp file: %v", err)
		}

		tokenizer, err := NewFromVocabFile(tempFile, 512, "[PAD]", "[UNK]")
		if err == nil {
			t.Errorf("Expected error for missing [PAD] token, got tokenizer: %v", tokenizer)
		} else if !strings.Contains(err.Error(), "missing pad token") {
			t.Errorf("Unexpected error message: %s", err.Error())
		}
	})

	t.Run("MissingCLSAndSEP", func(t *testing.T) {
		vocabContent := []byte(`[PAD] 0
word1 1
[UNK] 2`)

		tempFile := t.TempDir() + "/vocab_no_special.txt"
		if err := os.WriteFile(tempFile, vocabContent, 0644); err != nil {
			t.Fatalf("Failed to create temp file: %v", err)
		}

		tokenizer, err := NewFromVocabFile(tempFile, 512, "[PAD]", "[UNK]")
		if err == nil {
			t.Errorf("Expected error for missing [CLS] and [SEP] tokens")
		} else if !strings.Contains(err.Error(), "missing [CLS]") && !strings.Contains(err.Error(), "missing [SEP]") {
			t.Errorf("Unexpected error message: %s", err.Error())
		}
	})

	t.Run("InvalidPADTokenPosition", func(t *testing.T) {
		vocabContent := []byte(`[PAD] 5
word1 0
[UNK] 100`)

		tempFile := t.TempDir() + "/vocab_bad_pad.txt"
		if err := os.WriteFile(tempFile, vocabContent, 0644); err != nil {
			t.Fatalf("Failed to create temp file: %v", err)
		}

		tokenizer, err := NewFromVocabFile(tempFile, 512, "[PAD]", "[UNK]")
		if err == nil {
			t.Errorf("Expected error for [PAD] not at ID 0")
		} else if !strings.Contains(err.Error(), "must be at ID 0") {
			t.Errorf("Unexpected error message: %s", err.Error())
		}
	})

	t.Run("NonExistentFile", func(t *testing.T) {
		tokenizer, err := NewFromVocabFile("/nonexistent/path/vocab.txt", 512, "[PAD]", "[UNK]")
		if err == nil {
			t.Errorf("Expected error for nonexistent file")
		} else if !strings.Contains(err.Error(), "failed to open vocab") {
			t.Errorf("Unexpected error message: %s", err.Error())
		}
	})
}
