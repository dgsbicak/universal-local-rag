package fake_test

import (
	"context"
	"testing"

	"local-rag-mcp/internal/storage"
)

func TestFakeEngine_DeleteFile_Cleanup(t *testing.T) {
	engine := NewFakeEngine()
	ctx := context.Background()
	
	filepath1 := "/test/file1.txt"
	filepath2 := "/test/file2.txt"
	
	content1 := "Content of file 1"
	content2 := "Content of file 2"
	
	record1 := storage.ChunkRecord{Filepath: filepath1, ChunkID: 0, Vector: []float32{1}, Content: content1}
	record2 := storage.ChunkRecord{Filepath: filepath2, ChunkID: 0, Vector: []float32{2}, Content: content2}
	
	err := engine.Insert(ctx, []storage.ChunkRecord{record1, record2})
	if err != nil {
		t.Fatalf("Insert failed: %v", err)
	}
	
	// Verify both exist initially
	retrieved1, _ := engine.GetChunk(ctx, filepath1, 0)
	retrieved2, _ := engine.GetChunk(ctx, filepath2, 0)
	if retrieved1 != content1 {
		t.Errorf("Expected to find file1 content")
	}
	if retrieved2 != content2 {
		t.Errorf("Expected to find file2 content")
	}
	
	// Delete file1
	err = engine.DeleteFile(ctx, filepath1)
	if err != nil {
		t.Fatalf("DeleteFile failed: %v", err)
	}
	
	// Verify file1 is gone
	retrieved1, err = engine.GetChunk(ctx, filepath1, 0)
	if err == nil || retrieved1 != "" {
		t.Errorf("Expected error or empty string after deleting file1")
	}
	
	// Verify file2 still exists
	retrieved2, err = engine.GetChunk(ctx, filepath2, 0)
	if err != nil || retrieved2 != content2 {
		t.Errorf("Expected to still find file2 content after deleting file1")
	}
}

func TestFakeEngine_DeleteFile_MissingFile(t *testing.T) {
	engine := NewFakeEngine()
	ctx := context.Background()
	
	err := engine.DeleteFile(ctx, "/nonexistent/file.txt")
	if err != nil {
		t.Errorf("DeleteFile on non-existent file should not error: %v", err)
	}
}

func TestFakeEngine_GetChunk_Missing(t *testing.T) {
	engine := NewFakeEngine()
	ctx := context.Background()
	
	_, err := engine.GetChunk(ctx, "/nonexistent/file.txt", 0)
	if err != storage.ErrChunkNotFound {
		t.Errorf("Expected ErrChunkNotFound for missing chunk, got %v", err)
	}
}

func TestFakeEngine_InsertAndGetMultipleChunksPerFile(t *testing.T) {
	engine := NewFakeEngine()
	ctx := context.Background()
	
	filepath := "/test/multi_chunk.txt"
	
	for i := 0; i < 5; i++ {
		content := "Line " + string(rune('A'+i))
		vector := make([]float32, 3)
		vector[0] = float32(i * 0.1)
		
		record := storage.ChunkRecord{
			Filepath: filepath,
			ChunkID:  i,
			Vector:   vector,
			Content:  content,
		}
		engine.Insert(ctx, []storage.ChunkRecord{record})
	}
	
	for i := 0; i < 5; i++ {
		retrieved, err := engine.GetChunk(ctx, filepath, i)
		if err != nil {
			t.Fatalf("GetChunk failed for chunk %d: %v", i, err)
		}
		
		expected := "Line " + string(rune('A'+i))
		if retrieved != expected {
			t.Errorf("Chunk %d: Expected %q, got %q", i, expected, retrieved)
		}
	}
}

func TestFakeEngine_Search_ReturnsAllChunks(t *testing.T) {
	engine := NewFakeEngine()
	ctx := context.Background()
	
	filepath := "/test/search_test.txt"
	chunkCount := 20
	
	for i := 0; i < chunkCount; i++ {
		content := "Chunk " + string(rune('A'+i))
		vector := make([]float32, 1)
		vector[0] = float32(i * 0.1)
		
		record := storage.ChunkRecord{
			Filepath: filepath,
			ChunkID:  i,
			Vector:   vector,
			Content:  content,
		}
		engine.Insert(ctx, []storage.ChunkRecord{record})
	}
	
	results, err := engine.Search(ctx, make([]float32, 1), 100)
	if err != nil {
		t.Fatalf("Search failed: %v", err)
	}
	
	if len(results) != chunkCount {
		t.Errorf("Expected all %d chunks to be returned, got %d", chunkCount, len(results))
	}
}

func TestFakeEngine_SnippetTruncation(t *testing.T) {
	engine := NewFakeEngine()
	ctx := context.Background()
	
	filepath := "/test/long_content.txt"
	longContent := "A very long content that should be truncated in search results. "
	for i := 0; i < 100; i++ {
		longContent += string(rune('A'+i)) + " more text to make it longer. "
	}
	
	record := storage.ChunkRecord{
		Filepath: filepath,
		ChunkID:  0,
		Vector:   []float32{1},
		Content:  longContent,
	}
	engine.Insert(ctx, []storage.ChunkRecord{record})
	
	results, err := engine.Search(ctx, make([]float32, 1), 5)
	if err != nil {
		t.Fatalf("Search failed: %v", err)
	}
	
	if len(results) == 0 {
		t.Fatal("Expected at least one result")
	}
	
	if len(results[0].Snippet) > 200 {
		t.Errorf("Expected snippet to be truncated to 200 chars, got %d", len(results[0].Snippet))
	}
}
