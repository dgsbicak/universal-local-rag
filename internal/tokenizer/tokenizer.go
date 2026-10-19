package tokenizer

import (
	"bufio"
	"fmt"
	"os"
	"regexp"
	"strings"

	"golang.org/x/text/unicode/norm"
)

// Tokenizer converts text into tokens using BERT WordPiece algorithm.
type Tokenizer struct {
	vocab      map[string]int64
	maxSeqLen  int
	padToken   string
	unkToken   string
}

// NewFromVocabFile loads a BERT vocab.txt and builds the WordPiece table.
func NewFromVocabFile(path string, maxSeqLen int, padToken string, unkToken string) (*Tokenizer, error) {
	fmt.Fprintf(os.Stderr, "DEBUG: tokenizer.NewFromVocabFile called with padToken='%s', unkToken='%s'\n", padToken, unkToken)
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

	// Check for required tokens
	padID, padOk := vocab[padToken]
	unkID, unkOk := vocab[unkToken]

	if !padOk {
		return nil, fmt.Errorf("vocab file missing pad token: %s", padToken)
	}
	if !unkOk {
		fmt.Fprintf(os.Stderr, "DEBUG: unk token '%s' not found in vocab, defaulting to ID 0\n", unkToken)
		unkID = 0
	}

	// For BERT-compatibility, we still want to check if [PAD] is 0 and [UNK] is 100
	// but only if they are the default tokens being used.
	// We relax this for non-BERT models.
	if padToken == "[PAD]" && padID != 0 {
		return nil, fmt.Errorf("vocab file [PAD] must be at ID 0, got %d", padID)
	}
	if unkToken == "[UNK]" && unkID != 100 {
		// We've relaxed this requirement for non-standard BERT models
		fmt.Fprintf(os.Stderr, "DEBUG: [UNK] token found at ID %d (expected 100 for strict BERT)\n", unkID)
	}

	// Also ensure [CLS] and [SEP] are present for addSpecial functionality (standard BERT requirement)
	// If not using BERT-style, we might want to skip this, but let's keep it for now.
	if _, ok := vocab["[CLS]"]; !ok && padToken != "<|endoftext|>" { 
		return nil, fmt.Errorf("vocab file missing [CLS]")
	}
	if _, ok := vocab["[SEP]"]; !ok && padToken != "<|endoftext|>" {
		return nil, fmt.Errorf("vocab file missing [SEP]")
	}

	return &Tokenizer{
		vocab:     vocab,
		maxSeqLen: maxSeqLen,
		padToken:  padToken,
		unkToken:  unkToken,
	}, nil
}

// Encode tokenizes `text` with standard BERT rules (lowercase, split on
// non-word chars, WordPiece greedy matching, max word length 20). With
// addSpecial=true it wraps the result in [CLS] ... [SEP]. Output is truncated
// to MaxSeqLen tokens (right-truncation), padded nowhere — callers pad.
func (t *Tokenizer) Encode(text string, addSpecial bool) (inputIDs []int64, attentionMask []int64, typeIDs []int64) {
	// 1. Preprocess: NFC normalization and lowercase.
	text = norm.NFC.String(text)
	text = strings.ToLower(text)

	// 2. Split on regex boundaries. We use a more inclusive regex to support Unicode.
	// We split on characters that are not letters, numbers, or specific punctuation.
	// This is a simplification of BERT's splitting logic.
	re := regexp.MustCompile(`[^\p{L}\p{N}_!?.]+`)
	words := re.Split(text, -1)

	var tokens []string
	if addSpecial {
		// For UltraBERT/GPT2 style, [CLS] and [SEP] might not be the right special tokens.
		// But let's assume if addSpecial is true, we use some standard ones or whatever 
		// the user expects. If they are using BPE, they might want BOS/EOS instead.
		// For now, let's try to stick to the provided logic but allow it to be flexible.
		if t.padToken == "<|endoftext|>" {
			tokens = append(tokens, "<|endoftext|>") // Using endoftext as BOS/EOS placeholder
		} else {
			tokens = append(tokens, "[CLS]")
		}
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
		if t.padToken == "<|endoftext|>" {
			tokens = append(tokens, "<|endoftext|>")
		} else {
			tokens = append(tokens, "[SEP]")
		}
	}

	// 4. Truncate to MaxSeqLen
	if len(tokens) > t.maxSeqLen {
		tokens = tokens[:t.maxSeqLen]
	}

	// Convert tokens to IDs and prepare masks/typeIDs
	for _, token := range tokens {
		id, ok := t.vocab[token]
		if !ok {
			id = t.vocab[t.unkToken]
		}
		inputIDs = append(inputIDs, id)
		attentionMask = append(attentionMask, 1)
		typeIDs = append(typeIDs, 0)
	}

	return inputIDs, attentionMask, typeIDs
}

func (t *Tokenizer) wordPiece(word string) []string {
	runes := []rune(word)
	if len(runes) > 20 {
		return []string{t.unkToken}
	}

	var res []string
	isFirst := true

	for len(runes) > 0 {
		found := false
		// Try longest prefix
		for i := len(runes); i > 0; i-- {
			prefix := string(runes[:i])
			lookup := prefix
			if !isFirst {
				lookup = "##" + prefix
			}

			if _, ok := t.vocab[lookup]; ok {
				res = append(res, lookup)
				runes = runes[i:]
				isFirst = false
				found = true
				break
			}
		}

		if !found {
			res = append(res, t.unkToken)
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

// GetMaxSeqLen returns the configured maximum sequence length.

// unkTokenID returns the ID of the UNK token. This is used for testing purposes.
func (t *Tokenizer) unkTokenID() int64 {
	return t.vocab[t.unkToken]
}


func (t *Tokenizer) GetMaxSeqLen() int {
	return t.maxSeqLen
}
