package main

import (
	"context"
	"crypto/sha256"
	"flag"
	"fmt"
	"io"
	"log"
	"math"
	"os"
	"path/filepath"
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
	verbose := flag.Bool("verbose", false, "Print detailed accuracy results")
	keepCollection := flag.Bool("keep-collection", false, "Keep the isolated Qdrant collection after the benchmark")
	accuracyCount := flag.Int("accuracy-count", 100, "Number of accuracy testing facts")
	accuracyDistractors := flag.Int("accuracy-distractors", 250, "Number of distractors for accuracy test")
	accuracyRuns := flag.Int("accuracy-runs", 3, "Independent accuracy corpus runs using consecutive seeds")
	accuracyTopK := flag.Int("accuracy-topk", 3, "Minimum results to retrieve (at least 5 for @5 metrics)")
	flag.Parse()
	if *accuracyCount <= 0 {
		log.Fatal("-accuracy-count must be greater than zero")
	}
	if *accuracyTopK <= 0 {
		log.Fatal("-accuracy-topk must be greater than zero")
	}
	if *count <= 0 {
		log.Fatal("-count must be greater than zero")
	}
	if *accuracyDistractors < 0 {
		log.Fatal("-accuracy-distractors cannot be negative")
	}
	if *accuracyRuns <= 0 {
		log.Fatal("-accuracy-runs must be greater than zero")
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

	// Each Qdrant run gets a new collection so old or application data cannot
	// influence the measurements. The collection name is printed in metadata.
	runID := time.Now().UTC().Format("20060102_150405_000000000")
	baseCollection := cfg.DatabaseName
	if cfg.StorageType == "qdrant" {
		cfg.DatabaseName = fmt.Sprintf("%s_bench_%s", baseCollection, runID)
	}

	fmt.Println("🚀 Starting Benchmark Session")
	fmt.Printf("   Seed:          %d\n", *seed)
	fmt.Printf("   Storage:       %s\n", cfg.StorageType)
	fmt.Printf("   Model Type:    %s\n", cfg.ModelType)
	fmt.Printf("   Dimensions:    %d\n", cfg.ModelDimensions)
	fmt.Printf("   Count:         %d\n", *count)
	fmt.Printf("   Mock Embedder: %v\n", *mockEmbedder)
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

	err = s.EnsureCollection(ctx)
	if err != nil {
		log.Fatalf("failed to ensure collection: %v", err)
	}
	if cfg.StorageType == "qdrant" && !*keepCollection {
		defer func() {
			if err := s.DeleteCollection(context.Background()); err != nil {
				log.Printf("failed to remove isolated benchmark collection %q: %v", cfg.DatabaseName, err)
			}
		}()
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
	queryCorpus := make([]string, 0, 250)

	start := time.Now()
	for _, doc := range docs {
		docStart := time.Now()
		_, err := m.Store(ctx, doc.Content, "")
		if err != nil {
			log.Fatalf("Store failed: %v", err)
		}
		report.Record("Store", time.Since(docStart))
		queryCorpus = append(queryCorpus, doc.Content)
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
		if step < currentCount {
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
			queryCorpus = append(queryCorpus, d.Content)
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
			query := representativeQuery(queryCorpus[i%len(queryCorpus)])

			_, err := m.Search(ctx, query, 5)
			if err != nil {
				log.Fatalf("Scaling search failed: %v", err)
			}
			report.Record(fmt.Sprintf("Search_Scale_%d", step), time.Since(qStart))
		}
		elapsed := time.Since(searchStart)
		fmt.Printf("   ✅ Scale %d: %d searches in %v (Avg %.2fms)\n", currentCount, numSearches, elapsed, float64(elapsed)/float64(numSearches)/float64(time.Millisecond))
	}

	// --- SUITE 3: Accuracy (Semantic Paraphrasing & Hard Negatives) ---
	fmt.Println("\n🧪 Running Suite: Retrieval Accuracy...")

	if *mockEmbedder {
		fmt.Println("⚠️ Skipping Accuracy Suite (Mock Embedder provides no semantic value)")
	} else {
		runs := make([][4]float64, *accuracyRuns)
		for run := 0; run < *accuracyRuns; run++ {
			// The collection is unique to this benchmark invocation; reset it so
			// each independently seeded corpus is evaluated in isolation.
			if err := s.DeleteCollection(ctx); err != nil {
				log.Fatalf("failed to reset benchmark collection before accuracy run %d: %v", run+1, err)
			}
			if err := s.EnsureCollection(ctx); err != nil {
				log.Fatalf("failed to recreate benchmark collection for accuracy run %d: %v", run+1, err)
			}

			runSeed := *seed + int64(run)
			accuracyCases, allDocs := generator.New(runSeed).GenerateAccuracyCorpus(*accuracyCount, *accuracyDistractors)
			for i, doc := range allDocs {
				if _, err := m.Store(ctx, doc.Content, fmt.Sprintf("accuracy-%06d", i)); err != nil {
					log.Fatalf("accuracy ingestion failed: %v", err)
				}
			}

			hitsAt1, hitsAt3, hitsAt5 := 0, 0, 0
			sumMRR := 0.0
			for _, ac := range accuracyCases {
				results, err := m.Search(ctx, ac.Query, accuracySearchK)
				if err != nil {
					log.Fatalf("accuracy search failed: %v", err)
				}

				foundAtRank := -1
				for rank, result := range results {
					fullContent, err := s.GetChunk(ctx, result.Filepath, result.ChunkID)
					if err != nil {
						continue
					}
					if strings.Contains(fullContent, ac.Fact) {
						foundAtRank = rank + 1
						break
					}
					if *verbose {
						fmt.Printf("      [Miss] Rank %d: Score %.4f, File %s (Expected fact: %q)\n", rank+1, result.Score, result.Filepath, ac.Fact)
					}
				}

				if foundAtRank > 0 {
					if foundAtRank <= 1 {
						hitsAt1++
					}
					if foundAtRank <= 3 {
						hitsAt3++
					}
					if foundAtRank <= 5 {
						hitsAt5++
					}
					sumMRR += 1 / float64(foundAtRank)
				} else if *verbose {
					fmt.Printf("      [Miss] Fact not in top %d results\n", accuracySearchK)
				}
			}

			queryCount := float64(len(accuracyCases))
			runs[run] = [4]float64{
				float64(hitsAt1) / queryCount,
				float64(hitsAt3) / queryCount,
				float64(hitsAt5) / queryCount,
				sumMRR / queryCount,
			}
			fmt.Printf("   Run %d (seed %d): Hit@1 %.3f, @3 %.3f, @5 %.3f, MRR %.3f\n", run+1, runSeed, runs[run][0], runs[run][1], runs[run][2], runs[run][3])
			fmt.Printf("      Corpus: %d docs (%d facts, %d hard negatives, %d distractors), %d queries\n", len(allDocs), *accuracyCount, *accuracyCount, *accuracyDistractors, len(accuracyCases))
			if *verbose {
				fmt.Printf("      Hits: @1=%d/%d, @3=%d, @5=%d\n", hitsAt1, *accuracyCount, hitsAt3, hitsAt5)
			}
		}

		labels := []string{"Hit@1", "Hit@3", "Hit@5", "MRR"}
		for metric, label := range labels {
			mean, stddev := meanAndStdDev(runs, metric)
			fmt.Printf("✅ Accuracy %s across %d runs: %.3f ± %.3f (mean ± SD)\n", label, len(runs), mean, stddev)
		}
	}

	// --- SUITE 4: Resource Telemetry ---
	fmt.Println("\n🧪 Running Suite: Resource Telemetry...")
	var mStats runtime.MemStats
	runtime.ReadMemStats(&mStats)
	fmt.Printf("📊 Go runtime memory: HeapAlloc=%d MB, Sys=%d MB (current, not peak process RSS)\n", mStats.HeapAlloc/1024/1024, mStats.Sys/1024/1024)

	// Print Summary
	fmt.Println("\n--------------------------------------------------")
	report.Summary()

	fmt.Println("\n📋 Benchmark Metadata")
	fmt.Printf("   Model:         %s (%d dims)\n", cfg.ModelType, cfg.ModelDimensions)
	fmt.Printf("   Checkpoint:    %s\n", filepath.Base(cfg.ModelPath))
	if digest, err := fileSHA256(cfg.ModelPath); err == nil {
		fmt.Printf("   Model SHA256:  %x\n", digest)
	}
	fmt.Printf("   Storage:       %s\n", cfg.StorageType)
	if cfg.StorageType == "qdrant" {
		fmt.Printf("   Collection:    %s (base: %s)\n", cfg.DatabaseName, baseCollection)
	}
	fmt.Printf("   Chunk Size:    %d\n", cfg.ChunkSize)
	fmt.Printf("   Chunk Overlap: %d\n", cfg.ChunkOverlap)
	fmt.Printf("   Seed:          %d\n", *seed)
	fmt.Printf("   Run ID:        %s\n", runID)
	fmt.Printf("   Scaling docs:  %d\n", currentCount)
	fmt.Printf("   Accuracy:      facts=%d, hard_negatives=%d, distractors=%d, queries/run=%d, runs=%d, result_limit=%d\n", *accuracyCount, *accuracyCount, *accuracyDistractors, *accuracyCount, *accuracyRuns, accuracySearchK)
	fmt.Println("--------------------------------------------------")
}

func accuracySearchLimit(requested int) int {
	if requested < 5 {
		return 5
	}
	return requested
}

func representativeQuery(content string) string {
	words := strings.Fields(content)
	if len(words) > 12 {
		words = words[:12]
	}
	return strings.Join(words, " ")
}

func fileSHA256(path string) ([]byte, error) {
	if path == "" {
		return nil, fmt.Errorf("model path is empty")
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	hash := sha256.New()
	if _, err := io.Copy(hash, file); err != nil {
		return nil, err
	}
	return hash.Sum(nil), nil
}

func meanAndStdDev(runs [][4]float64, metric int) (float64, float64) {
	var mean float64
	for _, run := range runs {
		mean += run[metric]
	}
	mean /= float64(len(runs))

	var variance float64
	for _, run := range runs {
		delta := run[metric] - mean
		variance += delta * delta
	}
	variance /= float64(len(runs))
	return mean, math.Sqrt(variance)
}
