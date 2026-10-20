package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"

	"local-rag-mcp/internal/chunker"
	"local-rag-mcp/internal/config"
	"local-rag-mcp/internal/embedder"
	"local-rag-mcp/internal/indexer"
	"local-rag-mcp/internal/mcpserver"
	"local-rag-mcp/internal/memory"
	"local-rag-mcp/internal/storage/qdrant"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Println("Usage: localrag <command> [args]")
		fmt.Println("Commands:")
		fmt.Println("  serve [-t transport]   Run the MCP server (transport: stdio [default], sse, streamable-http)")
		fmt.Println("  index <dir>            Index a directory")
		os.Exit(1)
	}

	cfg, err := config.LoadFromEnv()
	if err != nil {
		log.Fatalf("Failed to load config: %v", err)
	}

	command := os.Args[1]

	switch command {
	case "serve":
		transport := "stdio"
		for i, arg := range os.Args[2:] {
			if arg == "-t" || arg == "--transport" {
				if i+1 < len(os.Args[2:]) {
					transport = os.Args[2:][i+1]
				}
				break
			}
		}
		runServe(cfg, transport)
	case "index":
		if len(os.Args) < 3 {
			log.Fatal("Usage: localrag index <directory>")
		}
		if err := runIndex(cfg, os.Args[2]); err != nil {
			log.Fatal(err)
		}
	default:
		fmt.Printf("Unknown command: %s\n", command)
		os.Exit(1)
	}
}

func runServe(cfg *config.Config, transport string) {
	if isHTTPTransport(transport) {
		if err := cfg.ValidateHTTPAccess(); err != nil {
			log.Fatalf("Invalid HTTP MCP access configuration: %v", err)
		}
	}
	// Setup dependencies for the server
	// 1. Embedder
	e, err := embedder.New(cfg)
	if err != nil {
		log.Fatalf("Failed to create embedder: %v", err)
	}
	defer e.Close()

	// 2. Storage
	s, err := qdrant.NewQdrantEngine(cfg.QdrantHost, cfg.QdrantPort, cfg.DatabaseName, cfg.ModelDimensions)
	if err != nil {
		log.Fatalf("Failed to create storage engine: %v", err)
	}
	defer s.Close()
	if err := s.EnsureCollection(context.Background()); err != nil {
		log.Fatalf("Failed to ensure collection: %v", err)
	}

	// 3. Memorizer
	m := memory.New(cfg, e, s)

	server := mcpserver.New(cfg, e, s, m)
	if err := server.Run(transport); err != nil {
		log.Fatalf("Server error: %v", err)
	}
}

func isHTTPTransport(transport string) bool {
	switch transport {
	case "http", "streamable", "streamable-http", "sse":
		return true
	default:
		return false
	}
}

func runIndex(cfg *config.Config, dir string) error {
	// Setup dependencies
	// 1. Embedder
	e, err := embedder.New(cfg)
	if err != nil {
		return fmt.Errorf("failed to create embedder: %w", err)
	}
	defer e.Close()

	// 2. Storage
	s, err := qdrant.NewQdrantEngine(cfg.QdrantHost, cfg.QdrantPort, cfg.DatabaseName, cfg.ModelDimensions)
	if err != nil {
		return fmt.Errorf("failed to create storage engine: %w", err)
	}
	defer s.Close()
	if err := s.EnsureCollection(context.Background()); err != nil {
		return fmt.Errorf("failed to ensure collection: %w", err)
	}

	// 3. Chunker
	c := chunker.NewChunker(cfg.ChunkSize, cfg.ChunkOverlap, cfg.MinTokensPerChunk)

	// 4. Indexer
	idx := indexer.New(e, s, c, cfg.MaxBatchSize)

	root, err := filepath.Abs(dir)
	if err != nil {
		return fmt.Errorf("failed to resolve source root: %w", err)
	}
	var indexed, skipped, failed int
	var operationErrors []string
	scanSucceeded := true
	err = filepath.Walk(root, func(path string, info os.FileInfo, walkErr error) error {
		if walkErr != nil {
			scanSucceeded = false
			failed++
			operationErrors = append(operationErrors, fmt.Sprintf("scan %s: %v", path, walkErr))
			return nil
		}
		if info.IsDir() {
			return nil
		}

		// Basic extension filtering
		ext := filepath.Ext(path)
		if isSupportedExtension(ext, cfg.SupportedExtensions) {
			if err := idx.IndexFile(context.Background(), path, root); err != nil {
				failed++
				operationErrors = append(operationErrors, fmt.Sprintf("index %s: %v", path, err))
			} else {
				indexed++
			}
		} else {
			skipped++
		}
		return nil
	})

	if err != nil {
		return fmt.Errorf("index scan failed: %w", err)
	}
	if scanSucceeded && failed == 0 {
		files, err := s.ListFilesUnderRoot(context.Background(), root)
		if err != nil {
			failed++
			operationErrors = append(operationErrors, fmt.Sprintf("list indexed files for pruning: %v", err))
		} else {
			for _, path := range files {
				if _, err := os.Stat(path); os.IsNotExist(err) {
					if err := s.DeleteFile(context.Background(), path); err != nil {
						failed++
						operationErrors = append(operationErrors, fmt.Sprintf("prune %s: %v", path, err))
					}
				} else if err != nil {
					failed++
					operationErrors = append(operationErrors, fmt.Sprintf("check %s before pruning: %v", path, err))
				}
			}
		}
	}
	fmt.Printf("Indexing finished: %d indexed, %d skipped, %d failed.\n", indexed, skipped, failed)
	if failed > 0 {
		return fmt.Errorf("indexing completed with failures: %s", strings.Join(operationErrors, "; "))
	}
	return nil
}

func isSupportedExtension(ext string, supported []string) bool {
	for _, s := range supported {
		if s == ext {
			return true
		}
	}
	return false
}
