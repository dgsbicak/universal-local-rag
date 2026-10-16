// Package main is the entry point for local-rag-mcp.
package main

import (
	"log"

	"local-rag-mcp/internal/config"
	"local-rag-mcp/internal/mcpserver"
)

func main() {
	cfg, err := config.LoadFromEnv()
	if err != nil {
		log.Fatalf("Failed to load config: %v", err)
	}

	server := mcpserver.New(cfg)
	if err := server.Run(); err != nil {
		log.Fatalf("Server error: %v", err)
	}
}
