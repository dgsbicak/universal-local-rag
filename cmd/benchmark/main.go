package main

import (
"context"
"flag"
"fmt"
"log"
"runtime"
"strings"
"time"

"local-rag-mcp/internal/benchmark/generator"
"local-rag-mcp/internal/benchmark/metrics"
"local-rag-mcp/internal/config"
"local-rag-mcp/internal/embedder"
"local-rag-mcp/internal/memory"
"local-rag-mcp/internal/storage"
"local-rag-mcp/internal/storage/fake"
"local-rag-mcp/internal/storage/qdrant"
)

func main() {
// 1. Parse Flags
seed := flag.Int64("seed", 42, "Seed for reproducibility")
storageType := flag.String("storage", "", "Storage type: 'fake' or 'qdrant' (empty uses .env)")
modelType := flag.String("model", "", "Model type: 'bge' or 'ultrabert' (empty uses .env)")
count := flag.Int("count", 10, "Number of documents to ingest")
mockEmbedder := flag.Bool("mock-embedder", false, "Use a mock embedder instead of ONNX")
clean := flag.Bool("clean", false, "Wipe the collection before starting")
verbose := flag.Bool("verbose", false, "Print detailed accuracy results")
flag.Parse()

// 2. Load Config from Env first
cfg, err := config.LoadFromEnv()
if err != nil {
log.Fatalf("failed to load config: %v", err)
}

// 3. Apply Flag Overrides
if *storageType != "" {
cfg.StorageType = *storageType
}
if *modelType != "" {
cfg.ModelType = *modelType
}

fmt.Printf("🚀 Starting Benchmark (Seed: %d, Storage: %s, Model: %s, Count: %d, MockEmbedder: %v, Clean: %v, Verbose: %v)\n", *seed, cfg.StorageType, cfg.ModelType, *count, *mockEmbedder, *clean, *verbose)

// 4. Initialize Components
ctx := context.Background()

// Embedder
var e embedder.Embedder
if *mockEmbedder {
fmt.Println("🤖 Using Mock Embedder")
e = embedder.NewMock(cfg.ModelDimensions)
} else {
fmt.Println("🧠 Initializing ONNX Embedder")
e, err = embedder.New(cfg)
if err != nil {
log.Fatalf("failed to init embedder: %v", err)
}
defer e.Close()
}

// Storage
var s storage.Engine
if cfg.StorageType == "qdrant" {
s, err = qdrant.NewQdrantEngine(cfg.QdrantHost, cfg.QdrantPort, cfg.DatabaseName, cfg.ModelDimensions)
} else {
s = fake.NewFakeEngine()
}
if err != nil {
log.Fatalf("failed to init storage: %v", err)
}
defer s.Close()

// Handle Clean flag
if *clean {
fmt.Println("🧹 Cleaning up collection...")
_ = s.DeleteCollection(ctx)
}

err = s.EnsureCollection(ctx)
if err != nil {
log.Fatalf("failed to ensure collection: %v", err)
}

// Memorizer
m := memory.New(cfg, e, s)

// Generator
gen := generator.New(*seed)

// Metrics
report := metrics.New()

// --- SUITE 1: Ingestion Speed ---
fmt.Println("\n🧪 Running Suite: Ingestion Speed...")
docs := gen.GenerateRandomDocuments(*count, 500)

start := time.Now()
for _, doc := range docs {
docStart := time.Now()
_, err := m.Store(ctx, doc.Content, "")
if err != nil {
log.Fatalf("Store failed: %v", err)
}
report.Record("Store", time.Since(docStart))
}
totalDuration := time.Since(start)

fmt.Printf("✅ Ingestion Speed: Processed %d docs in %v\n", *count, totalDuration)
if totalDuration > 0 {
fmt.Printf("📊 Throughput: %.2f docs/sec\n", float64(*count)/totalDuration.Seconds())
}

// --- SUITE 2: Search Scaling ---
fmt.Println("\n🧪 Running Suite: Search Scaling...")
scalingSteps := []int{10, 50, 100, 250}
currentCount := *count // start from where we are or reset? Let's just keep adding.

// For scaling, we want to measure latency at different scales.
// We will add more docs until we hit each step.
for _, step := range scalingSteps {
if step <= currentCount {
continue
}

needed := step - currentCount
fmt.Printf("   Adding %d more documents to reach scale %d...\n", needed, step)
newDocs := gen.GenerateRandomDocuments(needed, 500)
for _, d := range newDocs {
_, err := m.Store(ctx, d.Content, "")
if err != nil {
log.Fatalf("Scaling ingestion failed: %v", err)
}
}
currentCount = step

// Warmup
for i := 0; i < 3; i++ {
_, _ = m.Search(ctx, "warmup query", 1)
}

// Measure search latency at this scale
searchStart := time.Now()
numSearches := 20
for i := 0; i < numSearches; i++ {
qStart := time.Now()
// Use a query from the existing docs to ensure it's realistic
var query string
if i < len(docs) {
content := docs[i%len(docs)].Content
end := 50
if len(content) < end {
end = len(content)
}
query = content[:end]
} else {
// For scaling, we might need a more representative query from newDocs if they exist.
// Since newDocs is local to this loop, let's just use something generic or 
// try to grab from 'docs' which has the initial set.
query = "scaling search query"
}

_, err := m.Search(ctx, query, 5)
if err != nil {
log.Fatalf("Scaling search failed: %v", err)
}
report.Record(fmt.Sprintf("Search_Scale_%d", step), time.Since(qStart))
}
elapsed := time.Since(searchStart)
fmt.Printf("   ✅ Scale %d: %d searches in %v (Avg %.2fms)\n", step, numSearches, elapsed, float64(elapsed.Milliseconds())/float64(numSearches))
}

// --- SUITE 3: Accuracy (Semantic Facts) ---
fmt.Println("\n🧪 Running Suite: Retrieval Accuracy...")
const factCount = 20
const topK = 3
semanticDocs := gen.GenerateSemanticFacts(factCount, 5) // low complexity for faster test

// Ingest semantic docs
for _, sd := range semanticDocs {
_, err := m.Store(ctx, sd.Content, "")
if err != nil {
log.Fatalf("Semantic ingestion failed: %v", err)
}
}

hitsAtK := 0
sumMRR := 0.0

for _, sd := range semanticDocs {
// Query with the fact itself (or a part of it)
results, err := m.Search(ctx, sd.Fact, topK)
if err != nil {
log.Fatalf("Accuracy search failed: %v", err)
}

foundAtRank := -1
for rank, res := range results {
// Fetch full content to verify match
fullContent, err := s.GetChunk(ctx, res.Filepath, res.ChunkID)
if err != nil {
continue // might not be the right chunk if it's a partial hit
}

if strings.Contains(fullContent, sd.Fact) {
foundAtRank = rank + 1
break
} else if *verbose {
fmt.Printf("      [Miss] Rank %d: Score %.4f, File %s (Expected fact: %q)\n", rank+1, res.Score, res.Filepath, sd.Fact)
}
}

if foundAtRank != -1 {
hitsAtK++
sumMRR += 1.0 / float64(foundAtRank)
} else if *verbose {
fmt.Printf("      [Miss] Fact not in top %d results\n", topK)
}
}

hitRate := float64(hitsAtK) / float64(factCount)
mrr := 0.0
if factCount > 0 {
mrr = sumMRR / float64(factCount)
}

fmt.Printf("✅ Accuracy: Hit Rate @ %d: %.2f, MRR: %.2f\n", topK, hitRate, mrr)
if *verbose {
fmt.Printf("   Details: Hits=%d/%d, sumMRR=%.4f\n", hitsAtK, factCount, sumMRR)
}

// --- SUITE 4: Resource Telemetry ---
fmt.Println("\n🧪 Running Suite: Resource Telemetry...")
var mStats runtime.MemStats
runtime.ReadMemStats(&mStats)
peakRSS := mStats.Sys / 1024 / 1024 // System memory allocated in MB

fmt.Printf("📊 Peak Memory (System): %d MB\n", peakRSS)

// Print Summary
fmt.Println("\n--------------------------------------------------")
report.Summary()
}
