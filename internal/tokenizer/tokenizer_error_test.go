package tokenizer

import (
"os"
"strings"
"testing"
)

func TestTokenizer_NewFromVocabFile_ErrorCases(t *testing.T) {
t.Run("MissingPadToken", func(t *testing.T) {
vocabContent := []byte("word1\nword2\n[UNK]\n")
tempDir := t.TempDir()
tempFile := tempDir + "/vocab_no_pad.txt"
if err := os.WriteFile(tempFile, vocabContent, 0644); err != nil {
t.Fatalf("Failed to create temp file: %v", err)
}

_, err := NewFromVocabFile(tempFile, 512, "[PAD]", "[UNK]", "wordpiece")
if err == nil {
t.Errorf("Expected error for missing [PAD] token")
} else if !strings.Contains(err.Error(), "missing pad token") {
t.Errorf("Unexpected error message: %s", err.Error())
}
})

t.Run("MissingCLSAndSEP", func(t *testing.T) {
vocabContent := []byte("[PAD]\nword1\n[UNK]\n")
tempDir := t.TempDir()
tempFile := tempDir + "/vocab_no_special.txt"
if err := os.WriteFile(tempFile, vocabContent, 0644); err != nil {
t.Fatalf("Failed to create temp file: %v", err)
}

_, err := NewFromVocabFile(tempFile, 512, "[PAD]", "[UNK]", "wordpiece")
if err == nil {
t.Errorf("Expected error for missing [CLS] and [SEP] tokens")
} else if !strings.Contains(err.Error(), "missing [CLS]") && !strings.Contains(err.Error(), "missing [SEP]") {
t.Errorf("Unexpected error message: %s", err.Error())
}
})

t.Run("InvalidPADTokenPosition", func(t *testing.T) {
vocabContent := []byte("word1\n[PAD]\n[UNK]\n")
tempDir := t.TempDir()
tempFile := tempDir + "/vocab_bad_pad.txt"
if err := os.WriteFile(tempFile, vocabContent, 0644); err != nil {
t.Fatalf("Failed to create temp file: %v", err)
}

_, err := NewFromVocabFile(tempFile, 512, "[PAD]", "[UNK]", "wordpiece")
if err == nil {
t.Errorf("Expected error for [PAD] not at ID 0")
} else if !strings.Contains(err.Error(), "must be at ID 0") {
t.Errorf("Unexpected error message: %s", err.Error())
}
})

t.Run("NonExistentFile", func(t *testing.T) {
_, err := NewFromVocabFile("/nonexistent/path/vocab.txt", 512, "[PAD]", "[UNK]", "wordpiece")
if err == nil {
t.Errorf("Expected error for nonexistent file")
} else if !strings.Contains(err.Error(), "failed to open vocab") {
t.Errorf("Unexpected error message: %s", err.Error())
}
})
}
