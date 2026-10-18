package mcpserver

import (
	"context"
	"testing"

	"github.com/mark3labs/mcp-go/mcp"
	"local-rag-mcp/internal/config"
	"local-rag-mcp/internal/storage"
)

// MockEmbedder implements embedder.Embedder
type MockEmbedder struct {
	EmbedQueryFunc func(ctx context.Context, query string) ([]float32, error)
}

func (m *MockEmbedder) EmbedText(ctx context.Context, texts []string) ([][]float32, error) {
	return nil, nil
}
func (m *MockEmbedder) EmbedQuery(ctx context.Context, query string) ([]float32, error) {
	return m.EmbedQueryFunc(ctx, query)
}
func (m *MockEmbedder) Close() error { return nil }

// MockEngine implements storage.Engine
type MockEngine struct {
	SearchFunc func(ctx context.Context, vector []float32, limit int) ([]storage.SearchResult, error)
}

func (m *MockEngine) EnsureCollection(ctx context.Context) error { return nil }
func (m *MockEngine) Search(ctx context.Context, vector []float32, limit int) ([]storage.SearchResult, error) {
	return m.SearchFunc(ctx, vector, limit)
}
func (m *MockEngine) GetChunk(ctx context.Context, filepath string, chunkID int) (string, error) {
	return "", nil
}
func (m *MockEngine) Insert(ctx context.Context, records []storage.ChunkRecord) error { return nil }
func (m *MockEngine) DeleteFile(ctx context.Context, filepath string) error { return nil }
func (m *MockEngine) Close() error { return nil }

func TestHandleSearchKnowledge_LimitBounding(t *testing.T) {
	ctx := context.Background()
	cfg := &config.Config{
		MaxSearchLimit: 20,
	}
	mockE := &MockEmbedder{
		EmbedQueryFunc: func(ctx context.Context, query string) ([]float32, error) {
			return []float32{0.1, 0.2}, nil
		},
	}

	var capturedLimit int
	mockS := &MockEngine{
		SearchFunc: func(ctx context.Context, vector []float32, limit int) ([]storage.SearchResult, error) {
			capturedLimit = limit
			return []storage.SearchResult{}, nil
		},
	}

	s := New(cfg, mockE, mockS)

	// Case 1: No limit provided (should default to 5)
	req1 := mcp.CallToolRequest{
		Params: mcp.CallToolParams{
			Arguments: map[string]any{
				"query": "test query",
			},
		},
	}
	_, err := s.handleSearchKnowledge(ctx, req1)
	if err != nil {
		t.Fatalf("handleSearchKnowledge failed: %v", err)
	}
	if capturedLimit != 5 {
		t.Errorf("Expected default limit 5, got %d", capturedLimit)
	}

	// Case 2: Limit provided is within range (e.g., 10)
	req2 := mcp.CallToolRequest{
		Params: mcp.CallToolParams{
			Arguments: map[string]any{
				"query": "test query",
				"limit": 10.0,
			},
		},
	}
	_, err = s.handleSearchKnowledge(ctx, req2)
	if err != nil {
		t.Fatalf("handleSearchKnowledge failed: %v", err)
	}
	if capturedLimit != 10 {
		t.Errorf("Expected limit 10, got %d", capturedLimit)
	}

	// Case 3: Limit provided exceeds max (e.g., 999)
	req3 := mcp.CallToolRequest{
		Params: mcp.CallToolParams{
			Arguments: map[string]any{
				"query": "test query",
				"limit": 999.0,
			},
		},
	}
	_, err = s.handleSearchKnowledge(ctx, req3)
	if err != nil {
		t.Fatalf("handleSearchKnowledge failed: %v", err)
	}
	if capturedLimit != 20 {
		t.Errorf("Expected capped limit 20, got %d", capturedLimit)
	}

	// Case 4: Negative limit (should default to 5 or use the provided logic)
	// In current code: if l > 0 { limit = int(l) } else { limit stays 5 }
	req4 := mcp.CallToolRequest{
		Params: mcp.CallToolParams{
			Arguments: map[string]any{
				"query": "test query",
				"limit": -1.0,
			},
		},
	}
	_, err = s.handleSearchKnowledge(ctx, req4)
	if err != nil {
		t.Fatalf("handleSearchKnowledge failed: %v", err)
	}
	if capturedLimit != 5 {
		t.Errorf("Expected default limit 5 for negative input, got %d", capturedLimit)
	}
}
