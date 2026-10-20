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
	accuracyCount := flag.Int("accuracy-count", 20, "Number of accuracy testing facts")
	accuracyDistractors := flag.Int("accuracy-distractors", 50, "Number of distractors for accuracy test")
	accuracyTopK := flag.Int("accuracy-topk", 3, "Minimum results to retrieve (at least 5 for @5 metrics)")
	flag.Parse()
	if *accuracyCount <= 0 {
		log.Fatal("-accuracy-count must be greater than zero")
	}
	if *accuracyTopK <= 0 {
		log.Fatal("-accuracy-topk must be greater than zero")
	}
	accuracySearchK := accuracySearchLimit(*accuracyTopK)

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

	fmt.Println("🚀 Starting Benchmark Session")
	fmt.Printf("   Seed:          %d\n", *seed)
	fmt.Printf("   Storage:       %s\n", cfg.StorageType)
	fmt.Printf("   Model Type:    %s\n", cfg.ModelType)
	fmt.Printf("   Dimensions:    %d\n", cfg.ModelDimensions)
	fmt.Printf("   Count:         %d\n", *count)
	fmt.Printf("   Mock Embedder: %v\n", *mockEmbedder)
	fmt.Printf("   Clean:         %v\n", *clean)
	fmt.Printf("   Verbose:       %v\n", *verbose)
	fmt.Printf("   Accuracy:      Facts=%d, Distractors=%d, TopK=%d\n", *accuracyCount, *accuracyDistractors, accuracySearchK)
	fmt.Println()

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

	// --- SUITE 3: Accuracy (Semantic Paraphrasing & Hard Negatives) ---
	fmt.Println("\n🧪 Running Suite: Retrieval Accuracy...")

	if *mockEmbedder {
		fmt.Println("⚠️ Skipping Accuracy Suite (Mock Embedder provides no semantic value)")
	} else {
		// Generate accuracy corpus
		accuracyCases, allDocs := gen.GenerateAccuracyCorpus(*accuracyCount, *accuracyDistractors)

		// Ingest documents (including hard negatives and distractors)
		for _, doc := range allDocs {
			_, err := m.Store(ctx, doc.Content, "")
			if err != nil {
				log.Fatalf("Accuracy ingestion failed: %v", err)
			}
		}

		hitsAt1 := 0
		hitsAt3 := 0
		hitsAt5 := 0
		sumMRR := 0.0

		for _, ac := range accuracyCases {
			// Query using the paraphrased query from the case
			results, err := m.Search(ctx, ac.Query, accuracySearchK)
			if err != nil {
				log.Fatalf("Accuracy search failed: %v", err)
			}

			foundAtRank := -1
			for rank, res := range results {
				// Fetch full content to verify match
				fullContent, err := s.GetChunk(ctx, res.Filepath, res.ChunkID)
				if err != nil {
					continue
				}

				// Check if the ground truth fact is in the chunk
				if strings.Contains(fullContent, ac.Fact) {
					foundAtRank = rank + 1
					break
				} else if *verbose {
					fmt.Printf("      [Miss] Rank %d: Score %.4f, File %s (Expected fact: %q)\n", rank+1, res.Score, res.Filepath, ac.Fact)
				}
			}

			if foundAtRank != -1 {
				if foundAtRank <= 1 {
					hitsAt1++
				}
				if foundAtRank <= 3 {
					hitsAt3++
				}
				if foundAtRank <= 5 {
					hitsAt5++
				}
				sumMRR += 1.0 / float64(foundAtRank)
			} else if *verbose {
				fmt.Printf("      [Miss] Fact not in top %d results\n", accuracySearchK)
			}
		}

		count := float64(len(accuracyCases))
		hitRate1 := float64(hitsAt1) / count
		hitRate3 := float64(hitsAt3) / count
		hitRate5 := float64(hitsAt5) / count
		mrr := sumMRR / count

		fmt.Printf("✅ Accuracy: Hit Rate @1: %.2f, @3: %.2f, @5: %.2f, MRR: %.2f\n", hitRate1, hitRate3, hitRate5, mrr)
		if *verbose {
			fmt.Printf("   Details: Hits@1=%d/%d, @3=%d, @5=%d, sumMRR=%.4f\n", hitsAt1, *accuracyCount, hitsAt3, hitsAt5, sumMRR)
		}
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

	fmt.Println("\n📋 Benchmark Metadata")
	fmt.Printf("   Model:         %s (%d dims)\n", cfg.ModelType, cfg.ModelDimensions)
	fmt.Printf("   Storage:       %s\n", cfg.StorageType)
	fmt.Printf("   Chunk Size:    %d\n", cfg.ChunkSize)
	fmt.Printf("   Chunk Overlap: %d\n", cfg.ChunkOverlap)
	fmt.Printf("   Seed:          %d\n", *seed)
	fmt.Println("--------------------------------------------------")
}

func accuracySearchLimit(requested int) int {
	if requested < 5 {
		return 5
	}
	return requested
}
