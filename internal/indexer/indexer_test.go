package indexer

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"local-rag-mcp/internal/chunker"
	"local-rag-mcp/internal/embedder"
	"local-rag-mcp/internal/storage"
	"local-rag-mcp/internal/storage/fake"
)

type recordingEmbedder struct {
	batches [][]string
	err     error
}

func (e *recordingEmbedder) EmbedText(_ context.Context, texts []string) ([][]float32, error) {
	e.batches = append(e.batches, append([]string(nil), texts...))
	if e.err != nil {
		return nil, e.err
	}
	result := make([][]float32, len(texts))
	for i := range result {
		result[i] = []float32{1}
	}
	return result, nil
}

func (*recordingEmbedder) EmbedQuery(context.Context, string) ([]float32, error) { return nil, nil }
func (*recordingEmbedder) Close() error                                          { return nil }

var _ embedder.Embedder = (*recordingEmbedder)(nil)

func TestIndexFileEmbedsInBoundedBatches(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "notes.txt")
	if err := os.WriteFile(path, []byte("abcdefghijkl"), 0o600); err != nil {
		t.Fatal(err)
	}
	engine := fake.NewFakeEngine()
	embeddings := &recordingEmbedder{}
	idx := New(embeddings, engine, chunker.NewChunker(4, 0, 1), 2)
	if err := idx.IndexFile(context.Background(), path, root); err != nil {
		t.Fatalf("IndexFile failed: %v", err)
	}
	if len(embeddings.batches) != 2 || len(embeddings.batches[0]) != 2 || len(embeddings.batches[1]) != 1 {
		t.Fatalf("expected batches [2, 1], got %v", embeddings.batches)
	}
	for chunkID := 0; chunkID < 3; chunkID++ {
		if _, err := engine.GetChunk(context.Background(), path, chunkID); err != nil {
			t.Fatalf("missing indexed chunk %d: %v", chunkID, err)
		}
	}
	files, err := engine.ListFilesUnderRoot(context.Background(), root)
	if err != nil || len(files) != 1 || files[0] != path {
		t.Fatalf("expected indexed source file under root, got %v, %v", files, err)
	}
}

func TestIndexFileEmbeddingFailurePreservesPriorVersion(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "notes.txt")
	if err := os.WriteFile(path, []byte("new content"), 0o600); err != nil {
		t.Fatal(err)
	}
	engine := fake.NewFakeEngine()
	if err := engine.Insert(context.Background(), []storage.ChunkRecord{{
		Filepath: path, SourceRoot: root, ChunkID: 0, Content: "old content", Vector: []float32{1},
	}}); err != nil {
		t.Fatal(err)
	}
	embeddings := &recordingEmbedder{err: errors.New("embedding failed")}
	idx := New(embeddings, engine, chunker.NewChunker(4, 0, 1), 2)
	if err := idx.IndexFile(context.Background(), path, root); err == nil {
		t.Fatal("expected indexing failure")
	}
	content, err := engine.GetChunk(context.Background(), path, 0)
	if err != nil || content != "old content" {
		t.Fatalf("prior version was not preserved: content=%q err=%v", content, err)
	}
}

func TestIndexFileReplacementRemovesStaleChunks(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "notes.txt")
	if err := os.WriteFile(path, []byte("abcdefghijkl"), 0o600); err != nil {
		t.Fatal(err)
	}
	engine := fake.NewFakeEngine()
	idx := New(&recordingEmbedder{}, engine, chunker.NewChunker(4, 0, 1), 2)
	if err := idx.IndexFile(context.Background(), path, root); err != nil {
		t.Fatalf("initial IndexFile failed: %v", err)
	}
	if err := os.WriteFile(path, []byte("new"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := idx.IndexFile(context.Background(), path, root); err != nil {
		t.Fatalf("replacement IndexFile failed: %v", err)
	}
	if _, err := engine.GetChunk(context.Background(), path, 1); !errors.Is(err, storage.ErrChunkNotFound) {
		t.Fatalf("stale chunk remained after replacement: %v", err)
	}
}
