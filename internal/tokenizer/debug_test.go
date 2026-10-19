package tokenizer

import (
	"fmt"
	"testing"
)

func TestDebug(t *testing.T) {
	vocab := map[string]int64{
		"[PAD]": 0,
		"[UNK]": 100,
		"[CLS]": 10,
		"[SEP]": 11,
		"hello": 20,
		"world": 21,
	}
	tokenizer := &Tokenizer{
		vocab:     vocab,
		unkToken:  "[UNK]",
		padToken:  "[PAD]",
		maxSeqLen: 512,
		strategy:  &WordPieceStrategy{},
	}

	text := "Hello world"
	inputIDs, attentionMask, typeIDs := tokenizer.Encode(text, true)
	fmt.Printf("Tokens count: %d\n", len(inputIDs))
	fmt.Printf("InputIDs: %v\n", inputIDs)
	_ = attentionMask
	_ = typeIDs
}
