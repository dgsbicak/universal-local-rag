package tokenizer

import (
"testing"
)

func TestTokenize_EdgeCases(t *testing.T) {
tokenizer, err := NewFromVocabFile("testfixtures/mini-vocab.txt", 512, "[PAD]", "[UNK]", "wordpiece")
if err != nil {
t.Skipf("Skipping tests: vocab file not found at %q", "testfixtures/mini-vocab.txt")
}

t.Run("EmptyString", func(t *testing.T) {
ids, mask, _ := tokenizer.Encode("", false)
if len(ids) != 0 {
t.Errorf("Expected empty IDs for empty string, got %d tokens: %v", len(ids), ids)
}
if len(mask) != 0 {
t.Errorf("Expected empty mask for empty string")
}
})

t.Run("SingleCharacter", func(t *testing.T) {
ids, _, _ := tokenizer.Encode("a", false)
if len(ids) == 0 {
t.Errorf("Expected at least one token for single character")
} else if ids[0] != 8 { // 'a' should be token ID 8 in mini vocab
t.Errorf("Expected token ID 8 for 'a', got %d", ids[0])
}
})

t.Run("WordLongerThanMaxWordLength", func(t *testing.T) {
longWord := "abcdefghijklmnopqrstuvwxyz" // 26 chars > 20
ids, _, _ := tokenizer.Encode(longWord, false)

if len(ids) == 0 || ids[0] != tokenizer.vocab[tokenizer.unkToken] {
t.Errorf("Expected UNK token for word > 20 chars, got IDs: %v", ids)
}
})

t.Run("UnicodeEmoji", func(t *testing.T) {
text := "Hello 🌍 World"
ids, mask, typeIDs := tokenizer.Encode(text, false)

if len(ids) == 0 {
t.Errorf("Expected tokens for unicode text")
} else if len(mask) != len(ids) {
t.Errorf("Mask length %d doesn't match IDs length %d", len(mask), len(ids))
} else if len(typeIDs) != len(ids) {
t.Errorf("TypeIDs length %d doesn't match IDs length %d", len(typeIDs), len(ids))
}
})

t.Run("TrailingSpaces", func(t *testing.T) {
text := "hello   world"
ids, mask, typeIDs := tokenizer.Encode(text, false)

if len(ids) == 0 {
t.Errorf("Expected tokens for text with trailing spaces")
} else if len(mask) != len(ids) || len(typeIDs) != len(ids) {
t.Errorf("Mask/TypeIDs lengths don't match IDs length: %d vs %d/%d", len(ids), len(mask), len(typeIDs))
}
})

t.Run("SpecialCharacters", func(t *testing.T) {
text := "Hello! How are you? I'm fine."
ids, mask, typeIDs := tokenizer.Encode(text, false)

if len(ids) == 0 {
t.Errorf("Expected tokens for text with special characters")
} else if len(mask) != len(ids) || len(typeIDs) != len(ids) {
t.Errorf("Mask/TypeIDs lengths don't match IDs length: %d vs %d/%d", len(ids), len(mask), len(typeIDs))
}
})

t.Run("MaxSequenceLengthTruncation", func(t *testing.T) {
longText := ""
for i := 0; i < 600; i++ {
longText += "word "
}

ids, mask, typeIDs := tokenizer.Encode(longText, false)

if len(ids) > 512 {
t.Errorf("Expected truncation to maxSeqLen=512, got %d tokens", len(ids))
} else if len(mask) != len(ids) || len(typeIDs) != len(ids) {
t.Errorf("Mask/TypeIDs lengths don't match")
}
})
}
