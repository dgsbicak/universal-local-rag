// Package mcpserver provides MCP server implementation.
package mcpserver

import (
	"context"
	"fmt"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
	"local-rag-mcp/internal/config"
	"local-rag-mcp/internal/embedder"
	"local-rag-mcp/internal/storage"
)

type Server struct {
	config    *config.Config
	embedder  embedder.Embedder
	storage   storage.Engine
	mcpServer *server.MCPServer
}

func New(cfg *config.Config, e embedder.Embedder, s storage.Engine) *Server {
	// Create MCP server
	srv := server.NewMCPServer("local-rag-mcp", "1.0.0")

	serverObj := &Server{
		config:    cfg,
		embedder:  e,
		storage:   s,
		mcpServer: srv,
	}

	serverObj.registerTools()

	return serverObj
}

func (s *Server) registerTools() {
	// Tool: search_knowledge
	s.mcpServer.AddTool(mcp.NewTool("search_knowledge",
		mcp.WithDescription("Find relevant snippets from the indexed knowledge base."),
		mcp.WithString("query", mcp.Description("The search query"), mcp.Required()),
		mcp.WithNumber("limit", mcp.Description("Number of results to return")),
	), s.handleSearchKnowledge)

	// Tool: read_document_chunk
	s.mcpServer.AddTool(mcp.NewTool("read_document_chunk",
		mcp.WithDescription("Fetch the full content of a specific document chunk."),
		mcp.WithString("filepath", mcp.Description("The relative path to the file."), mcp.Required()),
		mcp.WithNumber("chunk_id", mcp.Description("The 0-based index of the chunk."), mcp.Required()),
	), s.handleReadDocumentChunk)
}

func (s *Server) handleSearchKnowledge(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	query := request.GetString("query", "")
	if query == "" {
		return mcp.NewToolResultError("missing or invalid 'query' argument"), nil
	}

	limit := 5
	if l := request.GetFloat("limit", float64(5)); l > 0 {
		limit = int(l)
	}
	if limit > s.config.MaxSearchLimit {
		limit = s.config.MaxSearchLimit
	}

	embedding, err := s.embedder.EmbedQuery(ctx, query)
	if err != nil {
		return mcp.NewToolResultError(fmt.Sprintf("embedding failed: %v", err)), nil
	}

	results, err := s.storage.Search(ctx, embedding, limit)
	if err != nil {
		return mcp.NewToolResultError(fmt.Sprintf("search failed: %v", err)), nil
	}

	if len(results) == 0 {
		return mcp.NewToolResultText("No relevant results found."), nil
	}

	var output string
	for i, res := range results {
		output += fmt.Sprintf("[%d] File: %s (Chunk %d)\nSnippet: %s\nScore: %.4f\n\n",
			i+1, res.Filepath, res.ChunkID, res.Snippet, res.Score)
	}

	return mcp.NewToolResultText(output), nil
}

func (s *Server) handleReadDocumentChunk(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	filepath := request.GetString("filepath", "")
	if filepath == "" {
		return mcp.NewToolResultError("missing or invalid 'filepath' argument"), nil
	}

	chunkID := int(request.GetFloat("chunk_id", 0))

	content, err := s.storage.GetChunk(ctx, filepath, chunkID)
	if err != nil {
		return mcp.NewToolResultError(fmt.Sprintf("failed to get chunk: %v", err)), nil
	}

	return mcp.NewToolResultText(content), nil
}

func (s *Server) Run() error {
	return server.ServeStdio(s.mcpServer)
}
