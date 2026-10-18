package tokenizer_test

import (
	"os"
	"testing"
)

func TestTokenize_EdgeCases(t *testing.T) {
	tokenizer, err := NewFromVocabFile("testfixtures/mini-vocab.txt", 512, "[PAD]", "[UNK]")
	if err != nil {
		t.Skipf("Skipping tests: vocab file not found at %q", "testfixtures/mini-vocab.txt")
	}

	t.Run("EmptyString", func(t *testing.T) {
		ids, mask, typeIDs := tokenizer.Encode("", false)
		if len(ids) != 0 {
			t.Errorf("Expected empty IDs for empty string, got %d tokens: %v", len(ids), ids)
		}
		if len(mask) != 0 {
			t.Errorf("Expected empty mask for empty string")
		}
	})

	t.Run("SingleCharacter", func(t *testing.T) {
		ids, mask, typeIDs := tokenizer.Encode("a", false)
		if len(ids) == 0 {
			t.Errorf("Expected at least one token for single character")
		} else if ids[0] != 1 { // 'a' should be token ID 1 in mini vocab
			t.Errorf("Expected token ID 1 for 'a', got %d", ids[0])
		}
	})

	t.Run("WordLongerThanMaxWordLength", func(t *testing.T) {
		longWord := "abcdefghijklmnopqrstuvwxyz" // 26 chars > 20
		ids, _, typeIDs := tokenizer.Encode(longWord, false)

		if len(ids) == 0 || ids[0] != tokenizer.unkToken {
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
		ids, _, typeIDs := tokenizer.Encode(text, false)

		if len(ids) == 0 {
			t.Errorf("Expected tokens for text with trailing spaces")
		} else if len(mask) != len(ids) || len(typeIDs) != len(ids) {
			t.Errorf("Mask/TypeIDs lengths don't match IDs length: %d vs %d/%d", len(mask), len(typeIDs), len(ids))
		}
	})

	t.Run("SpecialCharacters", func(t *testing.T) {
		text := "Hello! How are you? I'm fine."
		ids, mask, typeIDs := tokenizer.Encode(text, false)

		if len(ids) == 0 {
			t.Errorf("Expected tokens for text with special characters")
		} else if len(mask) != len(ids) || len(typeIDs) != len(ids) {
			t.Errorf("Mask/TypeIDs lengths don't match IDs length: %d vs %d/%d", len(mask), len(typeIDs), len(ids))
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
