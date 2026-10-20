package memory

import (
	"context"
	"errors"
	"strings"
	"testing"

	"local-rag-mcp/internal/config"
	"local-rag-mcp/internal/embedder"
	"local-rag-mcp/internal/storage"
	"local-rag-mcp/internal/storage/fake"
)

// mockEmbedder implements embedder.Embedder for testing.
type mockEmbedder struct{}

func (m *mockEmbedder) EmbedText(ctx context.Context, texts []string) ([][]float32, error) {
	res := make([][]float32, len(texts))
	for i := range texts {
		res[i] = make([]float32, 384)
		for j := 0; j < 384; j++ {
			res[i][j] = float32(len(texts[i]))
		}
	}
	return res, nil
}

func (m *mockEmbedder) EmbedQuery(ctx context.Context, query string) ([]float32, error) {
	return make([]float32, 384), nil
}

func (m *mockEmbedder) Close() error { return nil }

type failingEmbedder struct{ mockEmbedder }

func (f *failingEmbedder) EmbedText(context.Context, []string) ([][]float32, error) {
	return nil, errors.New("embedding failed")
}

func TestMemorizer(t *testing.T) {
	cfg := &config.Config{
		MaxStoreChars:     100,
		ChunkSize:         1024,
		ChunkOverlap:      128,
		MinTokensPerChunk: 1,
	}
	var e embedder.Embedder = &mockEmbedder{}
	var s storage.Engine = fake.NewFakeEngine()
	m := New(cfg, e, s)

	ctx := context.Background()

	t.Run(`Store with key`, func(t *testing.T) {
		key := `test-key`
		text := `This is some test text.`
		path, err := m.Store(ctx, text, key)
		if err != nil {
			t.Fatalf("expected no error, got %v", err)
		}

		expectedPath := `memory/test-key`
		if path != expectedPath {
			t.Errorf("expected path %s, got %s", expectedPath, path)
		}

		// Verify content exists in storage
		chunk, err := s.GetChunk(ctx, expectedPath, 0)
		if err != nil {
			t.Fatalf("failed to get chunk: %v", err)
		}
		if !strings.Contains(chunk, `This is some test text`) {
			t.Errorf("expected content to contain `This is some test text`, got %s", chunk)
		}
	})

	t.Run(`Store with replacement (idempotent)`, func(t *testing.T) {
		key := `test-key`
		text := `New updated text.`
		path, err := m.Store(ctx, text, key)
		if err != nil {
			t.Fatalf("expected no error, got %v", err)
		}

		if path != `memory/test-key` {
			t.Errorf("expected path memory/test-key, got %s", path)
		}

		chunk, err := s.GetChunk(ctx, `memory/test-key`, 0)
		if err != nil {
			t.Fatalf("failed to get chunk: %v", err)
		}
		if !strings.Contains(chunk, `New updated text`) {
			t.Errorf("expected content to contain `New updated text`, got %s", chunk)
		}
	})

	t.Run(`Failed replacement preserves prior note`, func(t *testing.T) {
		_, err := New(cfg, &failingEmbedder{}, s).Store(ctx, `replacement should fail`, `test-key`)
		if err == nil {
			t.Fatal("expected embedding error")
		}
		chunk, err := s.GetChunk(ctx, `memory/test-key`, 0)
		if err != nil || !strings.Contains(chunk, `New updated text`) {
			t.Fatalf("previous keyed note was not preserved: content=%q error=%v", chunk, err)
		}
	})

	t.Run(`Store without key (auto)`, func(t *testing.T) {
		text := `Auto generated knowledge.`
		path, err := m.Store(ctx, text, "")
		if err != nil {
			t.Fatalf("expected no error, got %v", err)
		}

		if !strings.HasPrefix(path, `memory/auto-`) {
			t.Errorf("expected path to start with memory/auto-, got %s", path)
		}

		chunk, err := s.GetChunk(ctx, path, 0)
		if err != nil {
			t.Fatalf("failed to get chunk: %v", err)
		}
		if !strings.Contains(chunk, `Auto generated knowledge`) {
			t.Errorf("expected content to contain `Auto generated knowledge`, got %s", chunk)
		}
	})

	t.Run(`Store exceeding size cap`, func(t *testing.T) {
		text := strings.Repeat(`a`, 101)
		_, err := m.Store(ctx, text, `too-long`)
		if err == nil {
			t.Fatal("expected error for exceeding size cap, got nil")
		}
		if !strings.Contains(err.Error(), `exceeds maximum allowed characters`) {
			t.Errorf("unexpected error message: %v", err)
		}
	})

	t.Run(`Sanitize key`, func(t *testing.T) {
		key := `  My Project: v2!  `
		expectedPath := `memory/my-project-v2`
		path, err := m.Store(ctx, `some text`, key)
		if err != nil {
			t.Fatalf("expected no error, got %v", err)
		}
		if path != expectedPath {
			t.Errorf("expected sanitized path %s, got %s", expectedPath, path)
		}
	})

	t.Run(`Forget`, func(t *testing.T) {
		key := `to-be-forgotten`
		_, err := m.Store(ctx, `forget me`, key)
		if err != nil {
			t.Fatalf("failed to store: %v", err)
		}

		err = m.Forget(ctx, key)
		if err != nil {
			t.Fatalf("expected no error for forget, got %v", err)
		}

		_, err = s.GetChunk(ctx, `memory/to-be-forgotten`, 0)
		if err == nil {
			t.Fatal("expected error getting forgotten chunk, got nil")
		}
	})

	t.Run(`Forget invalid key`, func(t *testing.T) {
		err := m.Forget(ctx, `!!!`)
		if err == nil {
			t.Fatal("expected error for invalid key, got nil")
		}
	})
}
