package tokenizer

import (
	"bufio"
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"
	"unicode"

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

// BPEStrategy implements byte-level BPE with vocabulary IDs as merge ranks.
type BPEStrategy struct{}

func (s *BPEStrategy) TokenizeWord(vocab map[string]int64, unkToken string, word string) []string {
	return s.TokenizeText(vocab, word)
}

// TokenizeText applies byte-level BPE using vocabulary IDs as merge ranks.
func (s *BPEStrategy) TokenizeText(vocab map[string]int64, text string) []string {
	var tokens []string
	for _, pretoken := range byteLevelPretokenize(text) {
		encoded := byteLevelEncode(pretoken)
		pieces := make([]string, 0, len(encoded))
		for _, symbol := range encoded {
			pieces = append(pieces, string(symbol))
		}
		for {
			mergeIndex := -1
			mergeRank := int64(^uint64(0) >> 1)
			for i := 0; i+1 < len(pieces); i++ {
				if rank, ok := vocab[pieces[i]+pieces[i+1]]; ok && rank < mergeRank {
					mergeIndex = i
					mergeRank = rank
				}
			}
			if mergeIndex == -1 {
				break
			}
			pieces[mergeIndex] += pieces[mergeIndex+1]
			pieces = append(pieces[:mergeIndex+1], pieces[mergeIndex+2:]...)
		}
		tokens = append(tokens, pieces...)
	}
	return tokens
}

// This follows the GPT-2 byte-level pre-tokenization pattern used by the
// UltraBERT tokenizer.json. Go's regexp package does not support lookahead, so
// the final whitespace alternatives are simplified to a single whitespace run.
var byteLevelPretokenizer = regexp.MustCompile(`(?i:'s|'t|'re|'ve|'m|'ll|'d)|[^\r\n\p{L}\p{N}]?\p{L}+|\p{N}{1,3}| ?[^\s\p{L}\p{N}]+[\r\n]*|\s*[\r\n]+|\s+`)

func byteLevelPretokenize(text string) []string {
	pretokens := byteLevelPretokenizer.FindAllString(text, -1)
	for i := 0; i+1 < len(pretokens); i++ {
		whitespace := []rune(pretokens[i])
		next := []rune(pretokens[i+1])
		if len(whitespace) <= 1 || strings.TrimSpace(pretokens[i]) != "" || len(next) == 0 || !unicode.IsLetter(next[0]) {
			continue
		}
		lastWhitespace := whitespace[len(whitespace)-1]
		if lastWhitespace == '\n' || lastWhitespace == '\r' {
			continue
		}
		pretokens[i] = string(whitespace[:len(whitespace)-1])
		pretokens[i+1] = string(lastWhitespace) + pretokens[i+1]
	}
	return pretokens
}

var byteLevelEncoder = newByteLevelEncoder()

func byteLevelEncode(text string) []rune {
	encoded := make([]rune, 0, len(text))
	for _, value := range []byte(text) {
		encoded = append(encoded, byteLevelEncoder[value])
	}
	return encoded
}

func newByteLevelEncoder() [256]rune {
	var byteToRune [256]rune
	var printable []int
	for value := 33; value <= 126; value++ {
		printable = append(printable, value)
	}
	for value := 161; value <= 172; value++ {
		printable = append(printable, value)
	}
	for value := 174; value <= 255; value++ {
		printable = append(printable, value)
	}

	printableSet := make(map[int]bool, len(printable))
	for _, value := range printable {
		printableSet[value] = true
		byteToRune[value] = rune(value)
	}
	extraRune := 256
	for value := 0; value < 256; value++ {
		if printableSet[value] {
			continue
		}
		byteToRune[value] = rune(extraRune)
		extraRune++
	}

	return byteToRune
}

// Tokenizer converts text into tokens using a selected tokenization strategy.
type Tokenizer struct {
	vocab     map[string]int64
	maxSeqLen int
	padToken  string
	unkToken  string
	strategy  TokenizationStrategy
}

// NewFromVocabFile loads a line-oriented model vocabulary and selects its tokenizer strategy.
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
	if _, ok := strategy.(*BPEStrategy); ok {
		if err := validateByteLevelVocabulary(vocab); err != nil {
			return nil, err
		}
	}

	return &Tokenizer{
		vocab:     vocab,
		maxSeqLen: maxSeqLen,
		padToken:  padToken,
		unkToken:  unkToken,
		strategy:  strategy,
	}, nil
}

func validateByteLevelVocabulary(vocab map[string]int64) error {
	for value := 9; value <= 126; value++ {
		if value > 13 && value < 32 {
			continue
		}
		symbol := string(byteLevelEncode(string([]byte{byte(value)}))[0])
		if _, ok := vocab[symbol]; !ok {
			return fmt.Errorf("byte-level BPE vocabulary is missing byte symbol %q", symbol)
		}
	}
	return nil
}

// Encode tokenizes `text` with the selected strategy.
func (t *Tokenizer) Encode(text string, addSpecial bool) (inputIDs []int64, attentionMask []int64, typeIDs []int64) {
	var tokens []string
	if strategy, ok := t.strategy.(*BPEStrategy); ok {
		if addSpecial {
			// UltraBERT's tokenizer post-processor adds only the BOS token for
			// single text inputs. Its pad/EOS token is not appended to each input.
			tokens = append(tokens, "<|endoftext|>")
		}
		tokens = append(tokens, strategy.TokenizeText(t.vocab, text)...)
	} else {
		// BERT-style tokenizers use their established Unicode normalization and
		// CLS/SEP framing. UltraBERT's tokenizer.json has no normalizer.
		text = norm.NFC.String(text)
		text = strings.ToLower(text)
		if addSpecial {
			tokens = append(tokens, "[CLS]")
		}
		re := regexp.MustCompile(`[^\p{L}\p{N}_!?.]+`)
		for _, word := range re.Split(text, -1) {
			if word != "" {
				tokens = append(tokens, t.strategy.TokenizeWord(t.vocab, t.unkToken, word)...)
			}
		}
	}

	if addSpecial {
		if _, isBPE := t.strategy.(*BPEStrategy); !isBPE {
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
