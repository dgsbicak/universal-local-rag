package memory

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"strings"
	"unicode/utf8"

	"local-rag-mcp/internal/chunker"
	"local-rag-mcp/internal/config"
	"local-rag-mcp/internal/embedder"
	"local-rag-mcp/internal/storage"
)

// Memorizer defines the high-level API for managing knowledge.
type Memorizer interface {
	Store(ctx context.Context, text string, key string) (string, error)
	Forget(ctx context.Context, key string) error
	Search(ctx context.Context, query string, limit int) ([]storage.SearchResult, error)
}

// memorizer implements the Memorizer interface.
type memorizer struct {
	cfg      *config.Config
	embedder embedder.Embedder
	storage  storage.Engine
	chunker  *chunker.Chunker
}

// New creates a new Memorizer instance.
func New(cfg *config.Config, e embedder.Embedder, s storage.Engine) Memorizer {
	return &memorizer{
		cfg:      cfg,
		embedder: e,
		storage:  s,
		chunker:  chunker.NewChunker(cfg.ChunkSize, cfg.ChunkOverlap, cfg.MinTokensPerChunk),
	}
}

// Store adds text to the knowledge base under a specified key or an auto-generated one.
func (m *memorizer) Store(ctx context.Context, text string, key string) (string, error) {
	if utf8.RuneCountInString(text) > m.cfg.MaxStoreChars {
		return "", fmt.Errorf("text exceeds maximum allowed characters (%d runes)", m.cfg.MaxStoreChars)
	}

	var filepath string
	if key == "" || strings.TrimSpace(key) == "" {
		filepath = "memory/" + m.generateAutoKey()
	} else {
		sanitized := m.sanitizeKey(key)
		if sanitized == "" {
			// If sanitization results in an empty string, treat as no key (auto).
			filepath = "memory/" + m.generateAutoKey()
		} else {
			filepath = "memory/" + sanitized
		}
	}

	// 1. Split text into chunks
	chunks := m.chunker.SplitText(text)
	if len(chunks) == 0 {
		if err := m.storage.ReplaceFile(ctx, filepath, "", nil); err != nil {
			return "", fmt.Errorf("failed to replace stored knowledge: %w", err)
		}
		return filepath, nil
	}

	// 2. Prepare texts for embedding
	chunkTexts := make([]string, len(chunks))
	for i, c := range chunks {
		chunkTexts[i] = c.Text
	}

	// 3. Embed text using EmbedText (doc-side embeddings)
	embeddings, err := m.embedder.EmbedText(ctx, chunkTexts)
	if err != nil {
		return "", fmt.Errorf("failed to embed chunks: %w", err)
	}
	if len(embeddings) != len(chunks) {
		return "", fmt.Errorf("mismatch between embeddings (%d) and chunks (%d)", len(embeddings), len(chunks))
	}

	// 4. Prepare records for insertion
	records := make([]storage.ChunkRecord, len(chunks))
	for i, c := range chunks {
		records[i] = storage.ChunkRecord{
			Filepath: filepath,
			ChunkID:  i,
			Content:  c.Text,
			Vector:   embeddings[i],
		}
	}

	// 5. Insert into storage
	if err := m.storage.ReplaceFile(ctx, filepath, "", records); err != nil {
		return "", fmt.Errorf("failed to replace stored knowledge: %w", err)
	}

	return filepath, nil
}

// Forget removes all knowledge associated with the given key.
func (m *memorizer) Forget(ctx context.Context, key string) error {
	sanitized := m.sanitizeKey(key)
	if sanitized == "" {
		return fmt.Errorf("invalid or empty key for forgetting")
	}

	filepath := "memory/" + sanitized
	if err := m.storage.DeleteFile(ctx, filepath); err != nil {
		return fmt.Errorf("failed to delete memory: %w", err)
	}

	return nil
}

// Search performs a semantic search over the indexed knowledge.
func (m *memorizer) Search(ctx context.Context, query string, limit int) ([]storage.SearchResult, error) {
	embedding, err := m.embedder.EmbedQuery(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("failed to embed query: %w", err)
	}

	results, err := m.storage.Search(ctx, embedding, limit)
	if err != nil {
		return nil, fmt.Errorf("failed to search storage: %w", err)
	}

	return results, nil
}

func (m *memorizer) sanitizeKey(key string) string {
	// lowercase
	k := strings.ToLower(key)

	// keep only [a-z0-9._], every other char becomes '-'
	var sb strings.Builder
	for _, r := range k {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '.' || r == '_' {
			sb.WriteRune(r)
		} else {
			sb.WriteRune('-')
		}
	}
	res := sb.String()

	// collapse consecutive '-'
	for strings.Contains(res, "--") {
		res = strings.ReplaceAll(res, "--", "-")
	}

	// trim leading/trailing '-' and '.'
	res = strings.Trim(res, "-.")

	// cap 100 chars
	if len(res) > 100 {
		res = res[:100]
	}

	return res
}

func (m *memorizer) generateAutoKey() string {
	b := make([]byte, 4) // 8 hex chars
	_, err := rand.Read(b)
	if err != nil {
		// fallback to something predictable if rand fails
		return "auto-fallback"
	}
	return "auto-" + hex.EncodeToString(b)
}
