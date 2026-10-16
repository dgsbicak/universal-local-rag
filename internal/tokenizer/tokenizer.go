// Package tokenizer provides text tokenization functionality.
package tokenizer

import (
	"strings"
)

// Tokenizer converts text into tokens.
type Tokenizer struct {
	splitOnWhitespace bool
}

// NewTokenizer creates a new tokenizer.
func NewTokenizer() *Tokenizer {
	return &Tokenizer{
		splitOnWhitespace: true,
	}
}

// Tokenize splits text into tokens.
func (t *Tokenizer) Tokenize(text string) []string {
	if t.splitOnWhitespace {
		return strings.Fields(text)
	}
	return []string{text}
}
