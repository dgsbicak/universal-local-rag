// Package chunker provides text chunking functionality.
package chunker

// ChunkResult represents a chunk of text with metadata.
type ChunkResult struct {
	Text   string
	Offset int
	Length int
}

// NewChunker creates a new chunker instance.
func NewChunker(chunkSize, overlap int) *Chunker {
	return &Chunker{
		chunkSize: chunkSize,
		overlap:   overlap,
		minTokens: 64,
	}
}

// Chunker splits text into overlapping chunks.
type Chunker struct {
	chunkSize int
	overlap   int
	minTokens int
}

// SplitText divides input text into fixed-size byte chunks.
func (c *Chunker) SplitText(text string) []ChunkResult {
	if len(text) == 0 {
		return nil
	}
	var results []ChunkResult
	start := 0
	for start < len(text) {
		end := start + c.chunkSize
		if end > len(text) {
			end = len(text)
		}
		results = append(results, ChunkResult{
			Text:   text[start:end],
			Offset: start,
			Length: end - start,
		})
		start += c.chunkSize - c.overlap
	}
	return results
}
