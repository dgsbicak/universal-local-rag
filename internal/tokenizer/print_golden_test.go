package tokenizer

import (
	"fmt"
	"strings"
	"testing"
)

func TestPrintGoldenValues(t *testing.T) {
	vocabPath := "/home/dogus/.cache/universal-local-rag/models/bge-small-en-v1.5/vocab.txt"
	tokenizer, err := NewFromVocabFile(vocabPath, 512, "[PAD]", "[UNK]", "wordpiece")
	if err != nil {
		t.Fatalf("failed to load vocab: %v", err)
	}

	cases := []struct {
		name string
		text string
	}{
		{"plain", "hello"},
		{"unicode", "Hello 世界"},
		{"long", strings.Repeat("a", 2000)},
		{"unknown", "asdfghjklqwertyuiop"},
		{"punctuation", "hello, world!"},
	}

	for _, tc := range cases {
		ids, mask, _ := tokenizer.Encode(tc.text, true)
		fmt.Printf("CASE:%s\nIDS:%v\nMASK:%v\n", tc.name, ids, mask)
	}
}
