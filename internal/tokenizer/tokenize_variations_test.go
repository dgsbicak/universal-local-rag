package tokenizer_test

import (
	"testing"
)

func TestTokenizer_Encode_Variations(t *testing.T) {
	tokenizer, err := NewFromVocabFile("testfixtures/mini-vocab.txt", 512, "[PAD]", "[UNK]")
	if err != nil {
		t.Skipf("Skipping tests: vocab file not found")
	}

	t.Run("WithSpecialTokens", func(t *testing.T) {
		text := "hello world"
		ids, mask, typeIDs := tokenizer.Encode(text, true)

		if len(ids) == 0 {
			t.Errorf("Expected tokens with special tokens")
		} else if len(mask) != len(ids) || len(typeIDs) != len(ids) {
			t.Errorf("Mask/TypeIDs lengths don't match IDs length: %d vs %d/%d", len(mask), len(typeIDs), len(ids))
		}
	})

	t.Run("WithoutSpecialTokens", func(t *testing.T) {
		text := "hello world"
		ids, mask, typeIDs := tokenizer.Encode(text, false)

		if len(ids) == 0 {
			t.Errorf("Expected tokens without special tokens")
		} else if len(mask) != len(ids) || len(typeIDs) != len(ids) {
			t.Errorf("Mask/TypeIDs lengths don't match IDs length: %d vs %d/%d", len(mask), len(typeIDs), len(ids))
		}
	})

	t.Run("TruncationBehavior", func(t *testing.T) {
		longText := ""
		for i := 0; i < 600; i++ {
			longText += "word "
		}

		withSpecial, mask1, typeIDs1 := tokenizer.Encode(longText, true)
		withoutSpecial, mask2, typeIDs2 := tokenizer.Encode(longText, false)

		if len(withSpecial) > 512 {
			t.Errorf("With special tokens: Expected truncation to maxSeqLen=512, got %d tokens", len(withSpecial))
		}

		if len(withoutSpecial) > 512 {
			t.Errorf("Without special tokens: Expected truncation to maxSeqLen=512, got %d tokens", len(withoutSpecial))
		} else if len(mask1) != len(typeIDs1) || len(mask2) != len(typeIDs2) {
			t.Errorf("Mask/TypeIDs lengths don't match")
		}
	})

	t.Run("MaskValuesAreAllOnes", func(t *testing.T) {
		text := "hello world"
		_, mask, _ := tokenizer.Encode(text, false)

		for _, m := range mask {
			if m != 1 {
				t.Errorf("Expected all mask values to be 1, got %d", m)
			}
		}
	})

	t.Run("TypeIDsAreAllZeros", func(t *testing.T) {
		text := "hello world"
		_, _, typeIDs := tokenizer.Encode(text, false)

		for _, tid := range typeIDs {
			if tid != 0 {
				t.Errorf("Expected all type IDs to be 0, got %d", tid)
			}
		}
	})
}

func TestTokenize_Consistency(t *testing.T) {
	tokenizer, err := NewFromVocabFile("testfixtures/mini-vocab.txt", 512, "[PAD]", "[UNK]")
	if err != nil {
		t.Skipf("Skipping tests: vocab file not found")
	}

	t.Run("DeterministicResults", func(t *testing.T) {
		text := "Hello world this is a test"
		
		for i := 0; i < 5; i++ {
			ids1, mask1, typeIDs1 := tokenizer.Encode(text, false)
			ids2, mask2, typeIDs2 := tokenizer.Encode(text, true)

			if !equalIntSlices(ids1, ids2) || !equalIntSlices(mask1, mask2) || !equalIntSlices(typeIDs1, typeIDs2) {
				t.Errorf("Encoding is not deterministic")
			}
		}
	})

	t.Run("TokenFromIDLookup", func(t *testing.T) {
		tokenizer := &Tokenizer{
			vocab:     map[string]int64{"hello": 1, "world": 2},
			maxSeqLen: 512,
			padToken:  "[PAD]",
			unkToken:  "[UNK]",
		}

		token, found := tokenizer.TokenFromID(1)
		if !found || token != "hello" {
			t.Errorf("Expected to find 'hello' at ID 1")
		}

		token, found = tokenizer.TokenFromID(999)
		if found {
			t.Errorf("Expected not to find token at non-existent ID 999")
		}

		token, found = tokenizer.TokenFromID(tokenizer.unkTokenID())
		if !found || token != "[UNK]" {
			t.Errorf("Expected to find UNK token")
		}
	})
}

func equalIntSlices(a, b []int64) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func (tokenizer *Tokenizer) unkTokenID() int64 {
	for _, id := range tokenizer.vocab {
		if id == 0 || id == 100 { // UNK is typically at ID 0 or 100 in BERT
			for tok, _ := range tokenizer.vocab {
				if tok == "[UNK]" || tok == "##" {
					return id
				}
			}
		}
	}
	return tokenizer.unkTokenIDFromDefault()
}

func (tokenizer *Tokenizer) unkTokenIDFromDefault() int64 {
	if _, ok := tokenizer.vocab["[UNK]"]; ok {
		for id, tok := range tokenizer.ReversedVocab() {
			if tok == "[UNK]" {
				return int64(id)
			}
		}
	}
	return 0
}

func (tokenizer *Tokenizer) ReversedVocab() map[int64]string {
	reversed := make(map[int64]string)
	for tok, id := range tokenizer.vocab {
		reversed[id] = tok
	}
	return reversed
}