package tokenizer

import (
	"path/filepath"
	"testing"
)

// Golden IDs were checked against the UltraBERT-Embed-150M tokenizer metadata
// at Hub revision 932b2b7639699d25bb60621b74897d665d238fd5.

func newUltraBERTReferenceTokenizer(t *testing.T, maxSeqLen int) *Tokenizer {
	t.Helper()

	tokenizer, err := NewFromVocabFile(
		filepath.Join("..", "..", "models", "ultrabert", "vocab.txt"),
		maxSeqLen,
		"<|endoftext|>",
		"<|endoftext|>",
		"ultrabert",
	)
	if err != nil {
		t.Fatalf("load UltraBERT vocabulary: %v", err)
	}
	return tokenizer
}

func TestUltraBERTReferenceTokenIDs(t *testing.T) {
	tokenizer := newUltraBERTReferenceTokenizer(t, 64)
	tests := []struct {
		text string
		want []int64
	}{
		{text: "Hello world", want: []int64{19556, 905}},
		{text: "  leading space", want: []int64{216, 2899, 1898}},
		{text: "What's 2026?", want: []int64{1780, 506, 216, 34, 32, 34, 38, 47}},
		{text: "café", want: []int64{83, 1939, 2756}},
		{text: "cafe\u0301", want: []int64{83, 9980, 151, 219}},
	}

	for _, tt := range tests {
		t.Run(tt.text, func(t *testing.T) {
			got, _, _ := tokenizer.Encode(tt.text, false)
			if !equalIntSlices(got, tt.want) {
				t.Fatalf("Encode(%q) IDs = %v, want reference IDs %v", tt.text, got, tt.want)
			}
		})
	}
}

func TestUltraBERTSingleTextUsesOnlyBOSAndTruncates(t *testing.T) {
	tokenizer := newUltraBERTReferenceTokenizer(t, 64)
	ids, mask, typeIDs := tokenizer.Encode("Hello world", true)
	want := []int64{0, 19556, 905}
	if !equalIntSlices(ids, want) {
		t.Fatalf("Encode() IDs = %v, want reference IDs %v (BOS plus text, no trailing EOS)", ids, want)
	}
	if !equalIntSlices(mask, []int64{1, 1, 1}) {
		t.Fatalf("attention mask = %v, want all ones", mask)
	}
	if !equalIntSlices(typeIDs, []int64{0, 0, 0}) {
		t.Fatalf("type IDs = %v, want all zeros", typeIDs)
	}

	truncated := newUltraBERTReferenceTokenizer(t, 2)
	truncatedIDs, _, _ := truncated.Encode("Hello world", true)
	if !equalIntSlices(truncatedIDs, []int64{0, 19556}) {
		t.Fatalf("truncated IDs = %v, want [BOS Hello]", truncatedIDs)
	}
}
