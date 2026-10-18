// Package chunker provides text chunking functionality.
package chunker

import (
	"unicode/utf8"
)

// ChunkResult represents a chunk of text with metadata.
type ChunkResult struct {
	Text   string
	Offset int
	Length int
}

// Chunker splits text into overlapping chunks.
type Chunker struct {
	chunkSize int
	overlap   int
	minTokens int
}

// NewChunker creates a new chunker instance.
func NewChunker(chunkSize, overlap, minTokens int) *Chunker {
	return &Chunker{
		chunkSize: chunkSize,
		overlap:   overlap,
		minTokens: minTokens,
	}
}

// SplitText divides input text into overlapping chunks based on rune count.
func (c *Chunker) SplitText(text string) []ChunkResult {
	return c.splitTextRobust(text)
}

func (c *Chunker) splitTextRobust(text string) []ChunkResult {
	runes := []rune(text)
	numRunes := len(runes)
	if numRunes == 0 {
		return nil
	}

	// Pre-calculate byte offsets for each rune position
	byteOffsets := make([]int, numRunes+1)
	currentByte := 0
	for i, r := range runes {
		byteOffsets[i] = currentByte
		currentByte += utf8.RuneLen(r)
	}
	byteOffsets[numRunes] = currentByte

	var results []ChunkResult
	startRune := 0

	for startRune < numRunes {
		endRune := startRune + c.chunkSize
		if endRune > numRunes {
			endRune = numRunes
		}

		startByte := byteOffsets[startRune]
		endByte := byteOffsets[endRune]

		results = append(results, ChunkResult{
			Text:   text[startByte:endByte],
			Offset: startByte,
			Length: endByte - startByte,
		})

		if c.overlap >= c.chunkSize {
			break
		}
		startRune += c.chunkSize - c.overlap
	}

	return results
}
