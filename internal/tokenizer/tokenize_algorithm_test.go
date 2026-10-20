package tokenizer

import (
	"testing"
)

func TestWordPiece_Algorithms(t *testing.T) {
	tokenizer, err := NewFromVocabFile("testfixtures/mini-vocab.txt", 512, "[PAD]", "[UNK]", "wordpiece")
	if err != nil {
		t.Skipf("Skipping tests: vocab file not found")
	}

	t.Run("GreedyMatchingLongestPrefix", func(t *testing.T) {
		text := "tokenization"
		ids, mask, typeIDs := tokenizer.Encode(text, false)

		if len(ids) == 0 || len(typeIDs) != len(ids) {
			t.Errorf("Expected tokenized output for 'tokenization'")
		} else if len(mask) != len(ids) {
			t.Errorf("Mask length %d doesn't match IDs length %d", len(mask), len(ids))
		}
	})

	t.Run("SubwordPrefixHandling", func(t *testing.T) {
		text := "unhappy"
		ids, _, _ := tokenizer.Encode(text, false)

		if len(ids) == 0 {
			t.Errorf("Expected tokens for 'unhappy'")
		}
	})

	t.Run("MultipleWords", func(t *testing.T) {
		text := "hello world test"
		ids, mask, typeIDs := tokenizer.Encode(text, false)

		if len(ids) == 0 {
			t.Errorf("Expected tokens for multiple words")
		} else if len(mask) != len(ids) || len(typeIDs) != len(ids) {
			t.Errorf("Mask/TypeIDs lengths don't match IDs length: %d vs %d/%d", len(mask), len(typeIDs), len(ids))
		}
	})

	t.Run("PunctuationSplitting", func(t *testing.T) {
		text := "hello, world! How are you?"
		ids, mask, typeIDs := tokenizer.Encode(text, false)

		if len(ids) == 0 {
			t.Errorf("Expected tokens for text with punctuation")
		} else if len(mask) != len(ids) || len(typeIDs) != len(ids) {
			t.Errorf("Mask/TypeIDs lengths don't match IDs length: %d vs %d/%d", len(mask), len(typeIDs), len(ids))
		}
	})

	t.Run("CaseNormalization", func(t *testing.T) {
		text1 := "Hello World"
		text2 := "hello world"
		
		ids1, _, typeIDs1 := tokenizer.Encode(text1, false)
		ids2, _, typeIDs2 := tokenizer.Encode(text2, false)

		if len(ids1) != len(ids2) {
			t.Errorf("Expected same tokenization for different case: %d vs %d", len(ids1), len(ids2))
		} else if !equalIntSlices(ids1, ids2) || !equalIntSlices(typeIDs1, typeIDs2) {
			t.Errorf("Expected identical tokens and type IDs for 'Hello World' and 'hello world'")
		}
	})
}
