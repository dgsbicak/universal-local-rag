package tokenizer

import (
	"bufio"
	"fmt"
	"os"
	"regexp"
	"strings"
)

const MaxSeqLen = 512

// Tokenizer converts text into tokens using BERT WordPiece algorithm.
type Tokenizer struct {
	vocab map[string]int64
}

// NewFromVocabFile loads a BERT vocab.txt and builds the WordPiece table.
func NewFromVocabFile(path string) (*Tokenizer, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("failed to open vocab file: %w", err)
	}
	defer file.Close()

	vocab := make(map[string]int64)
	scanner := bufio.NewScanner(file)
	var id int64 = 0
	for scanner.Scan() {
		token := strings.TrimSpace(scanner.Text())
		if token != "" {
			vocab[token] = id
			id++
		}
	}

	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("failed to read vocab file: %w", err)
	}

	// Requirement: [PAD]=0, [UNK]=100 must exist.
	padID, ok := vocab["[PAD]"]
	if !ok {
		return nil, fmt.Errorf("vocab file missing [PAD]")
	}
	if padID != 0 {
		return nil, fmt.Errorf("vocab file [PAD] must be at ID 0, got %d", padID)
	}

	unkID, ok := vocab["[UNK]"]
	if !ok {
		return nil, fmt.Errorf("vocab file missing [UNK]")
	}
	if unkID != 100 {
		return nil, fmt.Errorf("vocab file [UNK] must be at ID 100, got %d", unkID)
	}

	// Also ensure [CLS] and [SEP] are present for addSpecial functionality
	if _, ok := vocab["[CLS]"]; !ok {
		return nil, fmt.Errorf("vocab file missing [CLS]")
	}
	if _, ok := vocab["[SEP]"]; !ok {
		return nil, fmt.Errorf("vocab file missing [SEP]")
	}

	return &Tokenizer{vocab: vocab}, nil
}

// Encode tokenizes `text` with standard BERT rules (lowercase, split on
// non-word chars, WordPiece greedy matching, max word length 20). With
// addSpecial=true it wraps the result in [CLS] ... [SEP]. Output is truncated
// to MaxSeqLen tokens (right-truncation), padded nowhere — callers pad.
func (t *Tokenizer) Encode(text string, addSpecial bool) (inputIDs []int64, attentionMask []int64, typeIDs []int64) {
	// 1. Preprocess: lowercase.
	// NFC normalization is omitted as per simplicity, assuming standard input.
	text = strings.ToLower(text)

	// 2. Split on regex `[^a-z0-9_!?.]+` boundaries
	re := regexp.MustCompile(`[^a-z0-9_!?.]+`)
	words := re.Split(text, -1)

	var tokens []string
	if addSpecial {
		tokens = append(tokens, "[CLS]")
	}

	for _, word := range words {
		if word == "" {
			continue
		}
		// 3. WordPiece greedy match per word chunk
		wordTokens := t.wordPiece(word)
		tokens = append(tokens, wordTokens...)
	}

	if addSpecial {
		tokens = append(tokens, "[SEP]")
	}

	// 4. Truncate to MaxSeqLen
	if len(tokens) > MaxSeqLen {
		tokens = tokens[:MaxSeqLen]
	}

	// Convert tokens to IDs and prepare masks/typeIDs
	for _, token := range tokens {
		id, ok := t.vocab[token]
		if !ok {
			id = t.vocab["[UNK]"]
		}
		inputIDs = append(inputIDs, id)
		attentionMask = append(attentionMask, 1)
		typeIDs = append(typeIDs, 0)
	}

	return inputIDs, attentionMask, typeIDs
}

func (t *Tokenizer) wordPiece(word string) []string {
	if len(word) > 20 {
		return []string{"[UNK]"}
	}

	var res []string
	curr := word
	isFirst := true

	for len(curr) > 0 {
		found := false
		// Try longest prefix
		for i := len(curr); i > 0; i-- {
			prefix := curr[:i]
			lookup := prefix
			if !isFirst {
				lookup = "##" + prefix
			}

			if _, ok := t.vocab[lookup]; ok {
				res = append(res, lookup)
				curr = curr[i:]
				isFirst = false
				found = true
				break
			}
		}

		if !found {
			res = append(res, "[UNK]")
			break
		}
	}

	return res
}

// TokenFromID returns the token string for a given ID.
func (t *Tokenizer) TokenFromID(id int64) (string, bool) {
	for tok, tokID := range t.vocab {
		if tokID == id {
			return tok, true
		}
	}
	return "", false
}
