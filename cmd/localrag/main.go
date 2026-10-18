// Package main is the entry point for local-rag-mcp.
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
	"local-rag-mcp/internal/mcpserver"
	"local-rag-mcp/internal/storage/qdrant"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Println("Usage: localrag <command> [args]")
		fmt.Println("Commands:")
		fmt.Println("  serve          Run the MCP server")
		fmt.Println("  index <dir>    Index a directory")
		os.Exit(1)
	}

	cfg, err := config.LoadFromEnv()
	if err != nil {
		log.Fatalf("Failed to load config: %v", err)
	}

	command := os.Args[1]

	switch command {
	case "serve":
		runServe(cfg)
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

func runServe(cfg *config.Config) {
	// Setup dependencies for the server
	// 1. Embedder
	e, err := embedder.New(cfg.ModelPath, cfg.MaxBatchSize, cfg.ModelDimensions)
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

	server := mcpserver.New(cfg, e, s)
	if err := server.Run(); err != nil {
		log.Fatalf("Server error: %v", err)
	}
}

func runIndex(cfg *config.Config, dir string) {
	// Setup dependencies
	// 1. Embedder
	e, err := embedder.New(cfg.ModelPath, cfg.MaxBatchSize, cfg.ModelDimensions)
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
		if isSupportedExtension(ext) {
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

func isSupportedExtension(ext string) bool {
	switch ext {
	case ".md", ".txt", ".py", ".go", ".js", ".ts", ".json", ".rst", ".html":
		return true
	}
	return false
}
