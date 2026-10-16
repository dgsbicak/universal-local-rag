// Package mcpserver provides MCP server implementation.
package mcpserver

import (
	"local-rag-mcp/internal/config"
)

type Server struct {
	config *config.Config
}

func New(cfg *config.Config) *Server { return &Server{config: cfg} }
func (s *Server) Run() error         { return nil }
