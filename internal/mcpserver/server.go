// Package mcpserver provides MCP server implementation.
package mcpserver

import (
	"context"
	"fmt"
	"log"
	"net/http"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
	"local-rag-mcp/internal/config"
	"local-rag-mcp/internal/embedder"
	"local-rag-mcp/internal/memory"
	"local-rag-mcp/internal/storage"
)

type Server struct {
	config    *config.Config
	embedder  embedder.Embedder
	storage   storage.Engine
	memorizer *memory.Memorizer
	mcpServer *server.MCPServer
}

func New(cfg *config.Config, e embedder.Embedder, s storage.Engine, m *memory.Memorizer) *Server {
	// Create MCP server
	srv := server.NewMCPServer("local-rag-mcp", "1.0.0")

	serverObj := &Server{
		config:    cfg,
		embedder:  e,
		storage:   s,
		memorizer: m,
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

	// Tool: store_knowledge
	s.mcpServer.AddTool(mcp.NewTool("store_knowledge",
		mcp.WithDescription("Store information in the local knowledge base."),
		mcp.WithString("text", mcp.Description("The text to store."), mcp.Required()),
		mcp.WithString("key", mcp.Description("An optional key for the stored information.")),
	), s.handleStoreKnowledge)

	// Tool: forget_knowledge
	s.mcpServer.AddTool(mcp.NewTool("forget_knowledge",
		mcp.WithDescription("Forget information from the knowledge base by key."),
		mcp.WithString("key", mcp.Description("The key of the information to forget."), mcp.Required()),
	), s.handleForgetKnowledge)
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

func (s *Server) handleStoreKnowledge(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	text := request.GetString("text", "")
	if text == "" {
		return mcp.NewToolResultError("missing or invalid 'text' argument"), nil
	}
	key := request.GetString("key", "")

	path, err := s.memorizer.Store(ctx, text, key)
	if err != nil {
		return mcp.NewToolResultError(fmt.Sprintf("failed to store knowledge: %v", err)), nil
	}

	return mcp.NewToolResultText(fmt.Sprintf("Knowledge stored successfully at: %s", path)), nil
}

func (s *Server) handleForgetKnowledge(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	key := request.GetString("key", "")
	if key == "" {
		return mcp.NewToolResultError("missing or invalid 'key' argument"), nil
	}

	err := s.memorizer.Forget(ctx, key)
	if err != nil {
		return mcp.NewToolResultError(fmt.Sprintf("failed to forget knowledge: %v", err)), nil
	}

	return mcp.NewToolResultText("Knowledge forgotten successfully."), nil
}

// HandleSearchKnowledge is an exported method for testing that returns the search results.
func (s *Server) HandleSearchKnowledge(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return s.handleSearchKnowledge(ctx, request)
}

func (s *Server) Run(transport string) error {
	switch transport {
	case "sse":
		return s.runSSE()
	case "http", "streamable", "streamable-http":
		return s.runStreamableHTTP()
	default:
		return server.ServeStdio(s.mcpServer)
	}
}

// runStreamableHTTP serves the modern MCP Streamable HTTP transport
// (spec 2025-03-26) on :SERVER_PORT at /mcp. Clients such as Cline
// (transport type "streamableHttp") POST JSON-RPC directly to /mcp and
// receive the response in the same HTTP response.
func (s *Server) runStreamableHTTP() error {
	streamable := server.NewStreamableHTTPServer(s.mcpServer,
		server.WithStateLess(true),
	)

	mux := http.NewServeMux()
	mux.Handle("/mcp", streamable)

	server := &http.Server{
		Addr:    fmt.Sprintf(":%d", s.config.ServerPort),
		Handler: mux,
	}

	log.Printf("Starting MCP streamable HTTP server on port %d (endpoint: /mcp)", s.config.ServerPort)
	return server.ListenAndServe()
}

// runSSE serves the legacy MCP SSE transport (spec 2024-11-05) on
// :SERVER_PORT at /sse (with messages posted to /message).
func (s *Server) runSSE() error {
	sseServer := server.NewSSEServer(s.mcpServer)
	log.Printf("Starting MCP SSE server on port %d (endpoint: /sse)", s.config.ServerPort)
	return sseServer.Start(fmt.Sprintf(":%d", s.config.ServerPort))
}


