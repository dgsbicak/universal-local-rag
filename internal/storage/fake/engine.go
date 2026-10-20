package fake

import (
"context"
"fmt"
"math"
"sort"
"sync"

"local-rag-mcp/internal/storage"
)

type FakeEngine struct {
mu      sync.RWMutex
chunks  map[string]storage.ChunkRecord // key: filepath:chunkID
files   map[string]bool                // set of filepaths
isReady bool
}

func NewFakeEngine() *FakeEngine {
return &FakeEngine{
chunks:  make(map[string]storage.ChunkRecord),
files:   make(map[string]bool),
isReady: true,
}
}

func (f *FakeEngine) EnsureCollection(ctx context.Context) error {
f.mu.Lock()
defer f.mu.Unlock()
f.isReady = true
return nil
}

func (f *FakeEngine) Search(ctx context.Context, vector []float32, limit int) ([]storage.SearchResult, error) {
f.mu.RLock()
defer f.mu.RUnlock()

type scoredResult struct {
res   storage.SearchResult
score float32
}
var scoredResults []scoredResult

for _, chunk := range f.chunks {
// Calculate cosine similarity: dot(A,B) / (||A|| * ||B||)
// Assuming vectors are already normalized by the embedder, but let's be safe.
dotProduct := float32(0.0)
normA := float32(0.0)
normB := float32(0.0)

// Check dimension mismatch defensively (though should not happen in a sane system)
if len(chunk.Vector) != len(vector) {
continue
}

for i := 0; i < len(vector); i++ {
dotProduct += vector[i] * chunk.Vector[i]
normA += vector[i] * vector[i]
normB += chunk.Vector[i] * chunk.Vector[i]
}

similarity := float32(0.0)
if normA > 0 && normB > 0 {
similarity = dotProduct / (float32(math.Sqrt(float64(normA))) * float32(math.Sqrt(float64(normB))))
}

snippet := chunk.Content
if len(snippet) > 200 {
snippet = snippet[:200]
}

scoredResults = append(scoredResults, scoredResult{
score: similarity,
res: storage.SearchResult{
Filepath: chunk.Filepath,
ChunkID:  chunk.ChunkID,
Snippet:  snippet,
Score:    similarity,
},
})
}

// Sort by score descending, then tie-break with filepath and chunkID for determinism
sort.Slice(scoredResults, func(i, j int) bool {
if math.Abs(float64(scoredResults[i].score-scoredResults[j].score)) > 1e-6 {
return scoredResults[i].score > scoredResults[j].score
}
if scoredResults[i].res.Filepath != scoredResults[j].res.Filepath {
return scoredResults[i].res.Filepath < scoredResults[j].res.Filepath
}
return scoredResults[i].res.ChunkID < scoredResults[j].res.ChunkID
})

// Apply limit
finalCount := len(scoredResults)
if finalCount > limit {
finalCount = limit
}

results := make([]storage.SearchResult, 0, finalCount)
for i := 0; i < finalCount; i++ {
results = append(results, scoredResults[i].res)
}

return results, nil
}

func (f *FakeEngine) GetChunk(ctx context.Context, filepath string, chunkID int) (string, error) {
f.mu.RLock()
defer f.mu.RUnlock()

key := fmt.Sprintf("%s:%d", filepath, chunkID)
chunk, ok := f.chunks[key]
if !ok {
return "", storage.ErrChunkNotFound
}
return chunk.Content, nil
}

func (f *FakeEngine) Insert(ctx context.Context, records []storage.ChunkRecord) error {
f.mu.Lock()
defer f.mu.Unlock()

for _, r := range records {
key := fmt.Sprintf("%s:%d", r.Filepath, r.ChunkID)
f.chunks[key] = r
f.files[r.Filepath] = true
}
return nil
}

func (f *FakeEngine) ReplaceFile(ctx context.Context, filepath, sourceRoot string, records []storage.ChunkRecord) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	for key, record := range f.chunks {
		if record.Filepath == filepath {
			delete(f.chunks, key)
		}
	}
	for _, record := range records {
		record.Filepath = filepath
		record.SourceRoot = sourceRoot
		key := fmt.Sprintf("%s:%d", filepath, record.ChunkID)
		f.chunks[key] = record
	}
	if len(records) == 0 {
		delete(f.files, filepath)
	} else {
		f.files[filepath] = true
	}
	return nil
}

func (f *FakeEngine) ListFilesUnderRoot(ctx context.Context, sourceRoot string) ([]string, error) {
	f.mu.RLock()
	defer f.mu.RUnlock()
	files := make(map[string]struct{})
	for _, record := range f.chunks {
		if record.SourceRoot == sourceRoot {
			files[record.Filepath] = struct{}{}
		}
	}
	result := make([]string, 0, len(files))
	for filepath := range files {
		result = append(result, filepath)
	}
	return result, nil
}

func (f *FakeEngine) DeleteFile(ctx context.Context, filepath string) error {
f.mu.Lock()
defer f.mu.Unlock()

for key, chunk := range f.chunks {
if chunk.Filepath == filepath {
delete(f.chunks, key)
}
}
delete(f.files, filepath)
return nil
}

func (f *FakeEngine) DeleteCollection(ctx context.Context) error {
f.mu.Lock()
defer f.mu.Unlock()
f.chunks = make(map[string]storage.ChunkRecord)
f.files = make(map[string]bool)
return nil
}

func (f *FakeEngine) Close() error {
return nil
}
