package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"path/filepath"

	"local-rag-mcp/internal/chunker"
	"local-rag-mcp/internal/config"
	"local-rag-mcp/internal/embedder"
	"local-rag-mcp/internal/indexer"
	"local-rag-mcp/internal/memory"
	"local-rag-mcp/internal/mcpserver"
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
		runIndex(cfg, os.Args[2])
	default:
		fmt.Printf("Unknown command: %s\n", command)
		os.Exit(1)
	}
}

func runServe(cfg *config.Config, transport string) {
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

func runIndex(cfg *config.Config, dir string) {
	// Setup dependencies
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

	// 3. Chunker
	c := chunker.NewChunker(cfg.ChunkSize, cfg.ChunkOverlap, cfg.MinTokensPerChunk)

	// 4. Indexer
	idx := indexer.New(e, s, c)

	// Walk and index
	err = filepath.Walk(dir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() {
			return nil
		}

		// Basic extension filtering
		ext := filepath.Ext(path)
		if isSupportedExtension(ext, cfg.SupportedExtensions) {
			fmt.Printf("Indexing: %s\n", path)
			if err := idx.IndexFile(context.Background(), path); err != nil {
				fmt.Fprintf(os.Stderr, "Error indexing %s: %v\n", path, err)
			}
		}
		return nil
	})

	if err != nil {
		log.Fatalf("Indexing failed: %v", err)
	}
	fmt.Println("Indexing completed successfully.")
}

func isSupportedExtension(ext string, supported []string) bool {
	for _, s := range supported {
		if s == ext {
			return true
		}
	}
	return false
}
