package fake

import (
"context"
"sync"
"testing"

"local-rag-mcp/internal/storage"
)

func TestFakeEngine_New(t *testing.T) {
engine := NewFakeEngine()
if engine == nil {
t.Fatal("Expected non-nil FakeEngine")
}
if !engine.isReady {
t.Errorf("Expected isReady=true after creation, got false")
}
if len(engine.chunks) != 0 {
t.Errorf("Expected empty chunks map, got %d entries", len(engine.chunks))
}
if len(engine.files) != 0 {
t.Errorf("Expected empty files map, got %d entries", len(engine.files))
}
}

func TestFakeEngine_EnsureCollection_Idempotent(t *testing.T) {
engine := NewFakeEngine()
ctx := context.Background()
err := engine.EnsureCollection(ctx)
if err != nil {
t.Fatalf("First EnsureCollection failed: %v", err)
}
err = engine.EnsureCollection(ctx)
if err != nil {
t.Fatalf("Second EnsureCollection failed: %v", err)
}
if !engine.isReady {
t.Error("Expected isReady=true after EnsureCollection")
}
}

func TestFakeEngine_InsertAndGetChunk(t *testing.T) {
engine := NewFakeEngine()
ctx := context.Background()
filepath := "/test/file.txt"
chunkID := 0
content := "Hello, this is test content!"
vector := []float32{0.1, 0.2, 0.3}
record := storage.ChunkRecord{
Filepath: filepath,
ChunkID:  chunkID,
Vector:   vector,
Content:  content,
}
err := engine.Insert(ctx, []storage.ChunkRecord{record})
if err != nil {
t.Fatalf("Insert failed: %v", err)
}
retrieved, err := engine.GetChunk(ctx, filepath, chunkID)
if err != nil {
t.Fatalf("GetChunk failed: %v", err)
}
if retrieved != content {
t.Errorf("Expected content=%q, got %q", content, retrieved)
}
}

func TestFakeEngine_InsertMultipleChunks(t *testing.T) {
engine := NewFakeEngine()
ctx := context.Background()
filepath := "/test/file.txt"
chunkCount := 10
var records []storage.ChunkRecord
for i := 0; i < chunkCount; i++ {
content := "Chunk content number " + string(rune('A'+i))
vector := make([]float32, 3)
vector[0] = float32(float64(i) * 0.1)
record := storage.ChunkRecord{
Filepath: filepath,
ChunkID:  i,
Vector:   vector,
Content:  content,
}
records = append(records, record)
}
err := engine.Insert(ctx, records)
if err != nil {
t.Fatalf("Insert failed: %v", err)
}
for i := 0; i < chunkCount; i++ {
retrieved, err := engine.GetChunk(ctx, filepath, i)
if err != nil {
t.Fatalf("GetChunk for chunk %d failed: %v", i, err)
}
expectedContent := "Chunk content number " + string(rune('A'+i))
if retrieved != expectedContent {
t.Errorf("Chunk %d: Expected %q, got %q", i, expectedContent, retrieved)
}
}
}

func TestFakeEngine_Search_LimitRespecting(t *testing.T) {
engine := NewFakeEngine()
ctx := context.Background()
filepath := "/test/file.txt"
chunkCount := 50
for i := 0; i < chunkCount; i++ {
content := "Chunk content number " + string(rune('A'+i))
vector := make([]float32, 3)
vector[0] = float32(float64(i) * 0.1)
record := storage.ChunkRecord{
Filepath: filepath,
ChunkID:  i,
Vector:   vector,
Content:  content,
}
engine.Insert(ctx, []storage.ChunkRecord{record})
}
tests := []struct {
name     string
limit    int
expected int
}{
{"NoLimit", 1000, chunkCount},
{"SmallLimit", 5, 5},
{"ExactLimit", 25, 25},
}
for _, tt := range tests {
t.Run(tt.name, func(t *testing.T) {
results, err := engine.Search(ctx, make([]float32, 3), tt.limit)
if err != nil {
t.Fatalf("Search failed: %v", err)
}
if len(results) != tt.expected {
t.Errorf("Expected %d results with limit=%d, got %d", tt.expected, tt.limit, len(results))
}
for _, res := range results {
if res.Score != 1.0 {
t.Errorf("Expected score=1.0 for fake search, got %.4f", res.Score)
}
}
})
}
}

func TestFakeEngine_Search_Empty(t *testing.T) {
engine := NewFakeEngine()
ctx := context.Background()
results, err := engine.Search(ctx, make([]float32, 3), 10)
if err != nil {
t.Fatalf("Search on empty engine failed: %v", err)
}
if len(results) != 0 {
t.Errorf("Expected 0 results for empty engine, got %d", len(results))
}
}

func TestFakeEngine_Close(t *testing.T) {
engine := NewFakeEngine()
ctx := context.Background()
filepath := "/test/file.txt"
record := storage.ChunkRecord{Filepath: filepath, ChunkID: 0, Vector: []float32{1}, Content: "content"}
engine.Insert(ctx, []storage.ChunkRecord{record})
err := engine.Close()
if err != nil {
t.Errorf("Close failed: %v", err)
}
}

func TestFakeEngine_Concurrency(t *testing.T) {
engine := NewFakeEngine()
ctx := context.Background()
var wg sync.WaitGroup

for i := 0; i < 10; i++ {
wg.Add(1)
go func(idx int) {
defer wg.Done()
record := storage.ChunkRecord{
Filepath: "/test/concurrent.txt",
ChunkID:  idx,
Vector:   []float32{0.1},
Content:  "concurrent content",
}
_ = engine.Insert(ctx, []storage.ChunkRecord{record})
}(i)
}

for i := 0; i < 5; i++ {
wg.Add(1)
go func() {
defer wg.Done()
_, _ = engine.Search(ctx, []float32{0.1}, 5)
}()
}

wg.Wait()

for i := 0; i < 10; i++ {
_, err := engine.GetChunk(ctx, "/test/concurrent.txt", i)
if err != nil {
t.Errorf("Expected chunk %d to exist after concurrent inserts, got error: %v", i, err)
}
}
}
