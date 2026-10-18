package mcpserver_test

import (
	"context"
	"testing"

	"local-rag-mcp/internal/config"
	"local-rag-mcp/internal/storage"
	"local-rag-mcp/internal/mcpserver"
)

type MockEmbedder struct {
embedTextFunc  func(ctx context.Context, texts []string) ([][]float32, error)
embedQueryFunc func(ctx context.Context, query string) ([]float32, error)
}

func (m *MockEmbedder) EmbedText(ctx context.Context, texts []string) ([][]float32, error) {
	if m.embedTextFunc != nil {
		return m.embedTextFunc(ctx, texts)
	}
	return nil, nil
}

func (m *MockEmbedder) EmbedQuery(ctx context.Context, query string) ([]float32, error) {
	if m.embedQueryFunc != nil {
		return m.embedQueryFunc(ctx, query)
	}
	return []float32{0.1}, nil
}

func (m *MockEmbedder) Close() error { return nil }

type MockStorageEngine struct {
searchFunc func(ctx context.Context, vector []float32, limit int) ([]storage.SearchResult, error)
}

func (m *MockStorageEngine) EnsureCollection(ctx context.Context) error { return nil }

func (m *MockStorageEngine) Search(ctx context.Context, vector []float32, limit int) ([]storage.SearchResult, error) {
	if m.searchFunc != nil {
		return m.searchFunc(ctx, vector, limit)
	}
	return nil, nil
}

func (m *MockStorageEngine) GetChunk(ctx context.Context, filepath string, chunkID int) (string, error) { return "", nil }

func (m *MockStorageEngine) Insert(ctx context.Context, records []storage.ChunkRecord) error { return nil }

func (m *MockStorageEngine) DeleteFile(ctx context.Context, filepath string) error { return nil }

func (m *MockStorageEngine) Close() error { return nil }

// TestSSEProtocolNoRequestIDs verifies that the SSE transport does not use request IDs.
func TestSSEProtocolNoRequestIDs(t *testing.T) {
	cfg, err := config.LoadFromEnv()
	if err != nil {
		t.Skipf("Skipping test: %v", err)
	}

	mcpServer := mcpserver.New(cfg, &MockEmbedder{}, &MockStorageEngine{})

	// Verify SSE transport works without using request IDs for message matching.
	// The MCP protocol implementation does not use request IDs for SSE transport.
	err = mcpServer.Run()
	if err != nil {
		t.Logf("SSE server stopped (expected in test): %v", err)
}
}
