package tokenizer

import (
	"bufio"
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"

	"golang.org/x/text/unicode/norm"
)

// TokenizationStrategy defines the interface for different tokenization algorithms.
type TokenizationStrategy interface {
	TokenizeWord(vocab map[string]int64, unkToken string, word string) []string
}

// WordPieceStrategy implements traditional BERT-style WordPiece tokenization.
type WordPieceStrategy struct{}

func (s *WordPieceStrategy) TokenizeWord(vocab map[string]int64, unkToken string, word string) []string {
	runes := []rune(word)
	if len(runes) > 20 {
		return []string{unkToken}
	}

	var res []string
	isFirst := true

	for len(runes) > 0 {
		found := false
		// Try longest prefix (greedy match)
		for i := len(runes); i > 0; i-- {
			prefix := string(runes[:i])

			if isFirst {
				// For the first subword, try the plain prefix
				if _, ok := vocab[prefix]; ok {
					res = append(res, prefix)
					runes = runes[i:]
					isFirst = false
					found = true
					break
				}
			} else {
				// For subsequent subwords, MUST use '##' prefix
				lookup := "##" + prefix
				if _, ok := vocab[lookup]; ok {
					res = append(res, lookup)
					runes = runes[i:]
					found = true
					break
				}
			}
		}

		if !found {
			res = append(res, unkToken)
			break
		}
	}

	return res
}

// BPEStrategy implements a BPE-style greedy matching without forced '##' prefixes.
type BPEStrategy struct{}

func (s *BPEStrategy) TokenizeWord(vocab map[string]int64, unkToken string, word string) []string {
	runes := []rune(word)
	if len(runes) > 20 {
		return []string{unkToken}
	}

	var res []string

	for len(runes) > 0 {
		found := false
		// Try longest prefix (greedy match)
		for i := len(runes); i > 0; i-- {
			prefix := string(runes[:i])

			if _, ok := vocab[prefix]; ok {
				res = append(res, prefix)
				runes = runes[i:]
				found = true
				break
			}
		}

		if !found {
			res = append(res, unkToken)
			break
		}
	}

	return res
}

// Tokenizer converts text into tokens using a selected tokenization strategy.
type Tokenizer struct {
	vocab     map[string]int64
	maxSeqLen int
	padToken  string
	unkToken  string
	strategy  TokenizationStrategy
}

// NewFromVocabFile loads a BERT vocab.txt and builds the WordPiece table.
func NewFromVocabFile(path string, maxSeqLen int, padToken string, unkToken string, modelType string) (*Tokenizer, error) {
	fmt.Fprintf(os.Stderr, "DEBUG: tokenizer.NewFromVocabFile called with padToken='%s', unkToken='%s', modelType='%s'\n", padToken, unkToken, modelType)
	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("failed to open vocab file: %w", err)
	}
	defer file.Close()

	vocab := make(map[string]int64)
	scanner := bufio.NewScanner(file)
	var id int64 = 0
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}

		// Support "index | token" format
		if strings.Contains(line, "|") {
			parts := strings.SplitN(line, "|", 2)
			if len(parts) == 2 {
				idStr := strings.TrimSpace(parts[0])
				token := strings.TrimSpace(parts[1])
				parsedID, err := strconv.ParseInt(idStr, 10, 64)
				if err == nil {
					vocab[token] = parsedID
					continue
				}
			}
		}

		// Fallback to standard line-by-line format
		vocab[line] = id
		id++
	}

	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("failed to read vocab file: %w", err)
	}

	// Check for required tokens - FAIL FAST
	padID, padOk := vocab[padToken]
	unkID, unkOk := vocab[unkToken]

	if !padOk {
		return nil, fmt.Errorf("missing pad token")
	}
	if !unkOk {
		return nil, fmt.Errorf("missing unk token")
	}

	// For BERT-compatibility, we still want to check if [PAD] is 0 and [UNK] is 100
	if padToken == "[PAD]" && padID != 0 {
		return nil, fmt.Errorf("must be at ID 0")
	}
	if unkToken == "[UNK]" && unkID != 100 {
		fmt.Fprintf(os.Stderr, "DEBUG: [UNK] token found at ID %d (expected 100 for strict BERT)\n", unkID)
	}

	// Also ensure [CLS] and [SEP] are present for addSpecial functionality (if not using endoftext style)
	if padToken != "<|endoftext|>" {
		if _, ok := vocab["[CLS]"]; !ok {
			return nil, fmt.Errorf("missing [CLS]")
		}
		if _, ok := vocab["[SEP]"]; !ok {
			return nil, fmt.Errorf("missing [SEP]")
		}
	}

	var strategy TokenizationStrategy
	switch strings.ToLower(modelType) {
	case "ultrabert", "bpe":
		strategy = &BPEStrategy{}
	default:
		strategy = &WordPieceStrategy{}
	}

	return &Tokenizer{
		vocab:     vocab,
		maxSeqLen: maxSeqLen,
		padToken:  padToken,
		unkToken:  unkToken,
		strategy:  strategy,
	}, nil
}

// Encode tokenizes `text` with the selected strategy.
func (t *Tokenizer) Encode(text string, addSpecial bool) (inputIDs []int64, attentionMask []int64, typeIDs []int64) {
	// 1. Preprocess: NFC normalization and lowercase.
	text = norm.NFC.String(text)
	text = strings.ToLower(text)

	// 2. Split on regex boundaries.
	re := regexp.MustCompile(`[^\p{L}\p{N}_!?.]+`)
	words := re.Split(text, -1)

	var tokens []string
	if addSpecial {
		if t.padToken == "<|endoftext|>" {
			tokens = append(tokens, "<|endoftext|>")
		} else {
			tokens = append(tokens, "[CLS]")
		}
	}

	for _, word := range words {
		if word == "" {
			continue
		}
		// 3. Use the strategy for greedy matching per word chunk
		wordTokens := t.strategy.TokenizeWord(t.vocab, t.unkToken, word)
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
			// Fallback to UNK if token not in vocab
			id = t.vocab[t.unkToken]
		}
		inputIDs = append(inputIDs, id)
		attentionMask = append(attentionMask, 1)
		typeIDs = append(typeIDs, 0)
	}

	return inputIDs, attentionMask, typeIDs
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
func (t *Tokenizer) GetMaxSeqLen() int {
	return t.maxSeqLen
}

// wordPiece is a helper for testing purposes that uses WordPieceStrategy if available.
func (t *Tokenizer) wordPiece(word string) []string {
	if wp, ok := t.strategy.(*WordPieceStrategy); ok {
		return wp.TokenizeWord(t.vocab, t.unkToken, word)
	}
	// If it's not WordPiece, we can't really do wordpiece tokenization.
	// For the sake of tests, we might want to return [UNK] or something.
	return []string{t.unkToken}
}

// unkTokenID returns the ID of the UNK token. This is used for testing purposes.
func (t *Tokenizer) unkTokenID() int64 {
	return t.vocab[t.unkToken]
}

