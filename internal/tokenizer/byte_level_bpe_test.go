package tokenizer

import "testing"

func TestByteLevelBPEUsesMergeOrderAndLeadingSpace(t *testing.T) {
	entries := []string{
		"<|endoftext|>", "h", "e", "l", "o", "w", "r", "d", "Ġ",
		"he", "hel", "hell", "hello", "Ġw", "Ġwo", "Ġwor", "Ġworl", "Ġworld",
	}
	vocab := make(map[string]int64, len(entries))
	for id, token := range entries {
		vocab[token] = int64(id)
	}

	tokenizer := &Tokenizer{
		vocab:     vocab,
		maxSeqLen: 32,
		padToken:  "<|endoftext|>",
		unkToken:  "<|endoftext|>",
		strategy:  &BPEStrategy{},
	}
	ids, _, _ := tokenizer.Encode("hello world", false)
	want := []int64{vocab["hello"], vocab["Ġworld"]}
	if !equalIntSlices(ids, want) {
		t.Fatalf("Encode() IDs = %v, want %v", ids, want)
	}
}
