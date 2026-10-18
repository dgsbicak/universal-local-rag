// Package mcpserver provides MCP server implementation.
package mcpserver

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"time"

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

// HandleSearchKnowledge is an exported method for testing that returns the search results.
func (s *Server) HandleSearchKnowledge(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return s.handleSearchKnowledge(ctx, request)
}

func (s *Server) Run(transport string) error {
	switch transport {
	case "sse":
		return s.runSSE()
	default:
		return server.ServeStdio(s.mcpServer)
	}
}

func (s *Server) runSSE() error {
	mux := http.NewServeMux()
	mux.HandleFunc("/sse", s.handleSSE)
	mux.HandleFunc("/messages", s.handleMessages)

	server := &http.Server{
		Addr:    fmt.Sprintf(":%d", s.config.ServerPort),
		Handler: mux,
	}

	log.Printf("Starting MCP SSE server on port %d", s.config.ServerPort)
	return server.ListenAndServe()
}

func (s *Server) handleSSE(w http.ResponseWriter, r *http.Request) {
	log.Printf("SSE connection attempt: %s %s from %s", r.Method, r.URL.Path, r.RemoteAddr)
	flusher, ok := w.(http.Flusher)
	if !ok {
		log.Printf("Error: Streaming not supported for request from %s", r.RemoteAddr)
		http.Error(w, "Streaming not supported", http.StatusTemporaryRedirect)
		return
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")

	// Send initial message to client
	fmt.Fprintf(w, "data: {\"jsonrpc\": \"2.0\", \"method\": \"notifications/message\", \"params\": {\"message\": \"connected\"}}\n\n")
	flusher.Flush()

	// Keep connection open
	for {
		select {
		case <-r.Context().Done():
			log.Printf("SSE connection closed for %s", r.RemoteAddr)
			return
		default:
			time.Sleep(time.Second)
		}
	}
}

func (s *Server) handleMessages(w http.ResponseWriter, r *http.Request) {
	log.Printf("Messages request: %s %s from %s", r.Method, r.URL.Path, r.RemoteAddr)
	if r.Method != http.MethodPost {
		log.Printf("Method not allowed: %s %s", r.Method, r.URL.Path)
		http.Error(w, "Only POST supported", http.StatusMethodNotAllowed)
		return
	}

	var rawReq struct {
		JSONRPC string          `json:"jsonrpc"`
		ID      string          `json:"id,omitempty"`
		Method  string          `json:"method"`
		Params  json.RawMessage `json:"params"`
	}

	if err := json.NewDecoder(r.Body).Decode(&rawReq); err != nil {
		log.Printf("Error decoding request: %v", err)
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	log.Printf("Received JSON-RPC request: Method=%s, ID=%s", rawReq.Method, rawReq.ID)

	var result *mcp.CallToolResult
	var err error

	switch rawReq.Method {
	case "tools/call":
		var params mcp.CallToolParams
		if err := json.Unmarshal(rawReq.Params, &params); err != nil {
			log.Printf("Error unmarshaling tool params: %v", err)
			http.Error(w, "Invalid tool params", http.StatusBadRequest)
			return
		}

		switch params.Name {
		case "search_knowledge":
			result, err = s.handleSearchKnowledge(r.Context(), mcp.CallToolRequest{Params: params})
		case "read_document_chunk":
			result, err = s.handleReadDocumentChunk(r.Context(), mcp.CallToolRequest{Params: params})
		default:
			log.Printf("Unknown tool requested: %s", params.Name)
			result = mcp.NewToolResultError("unknown tool")
		}
	case "initialize", "notifications/message", "resources/list", "prompts/list":
		log.Printf("Received other MCP method: %s", rawReq.Method)
		result = mcp.NewToolResultText("success")
	default:
		log.Printf("Received unknown method: %s", rawReq.Method)
		result = mcp.NewToolResultError("unknown method")
	}

	if err != nil {
		log.Printf("Error handling request %s: %v", rawReq.Method, err)
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	resp := map[string]interface{}{
		"jsonrpc": "2.0",
		"id":      rawReq.ID,
		"result":  result,
	}
	log.Printf("Successfully processed request %s", rawReq.Method)
	json.NewEncoder(w).Encode(resp)
}
