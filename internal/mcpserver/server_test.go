package mcpserver_test

import (
"bytes"
"context"
"encoding/json"
"fmt"
"io"
"net"
"net/http"
"strings"
"testing"
"time"

"local-rag-mcp/internal/config"
"local-rag-mcp/internal/mcpserver"
"local-rag-mcp/internal/memory"
"local-rag-mcp/internal/storage"
)

type MockEmbedder struct {
embedTextFunc  func(ctx context.Context, texts []string) ([][]float32, error)
embedQueryFunc func(ctx context.Context, query string) ([]float32, error)
}

func (m *MockEmbedder) EmbedText(ctx context.Context, texts []string) ([][]float32, error) {
if m.embedTextFunc != nil {
return m.embedTextFunc(ctx, texts)
}
return nil, nil
}

func (m *MockEmbedder) EmbedQuery(ctx context.Context, query string) ([]float32, error) {
if m.embedQueryFunc != nil {
return m.embedQueryFunc(ctx, query)
}
return []float32{0.1}, nil
}

func (m *MockEmbedder) Close() error { return nil }

type MockStorageEngine struct {
searchFunc func(ctx context.Context, vector []float32, limit int) ([]storage.SearchResult, error)
}

func (m *MockStorageEngine) EnsureCollection(ctx context.Context) error { return nil }

func (m *MockStorageEngine) Search(ctx context.Context, vector []float32, limit int) ([]storage.SearchResult, error) {
if m.searchFunc != nil {
return m.searchFunc(ctx, vector, limit)
}
return nil, nil
}

func (m *MockStorageEngine) GetChunk(ctx context.Context, filepath string, chunkID int) (string, error) { return "", nil }

func (m *MockStorageEngine) Insert(ctx context.Context, records []storage.ChunkRecord) error { return nil }

func (m *MockStorageEngine) ReplaceFile(ctx context.Context, filepath, sourceRoot string, records []storage.ChunkRecord) error {
	return nil
}

func (m *MockStorageEngine) ListFilesUnderRoot(ctx context.Context, sourceRoot string) ([]string, error) {
	return nil, nil
}

func (m *MockStorageEngine) DeleteCollection(ctx context.Context) error { return nil }
func (m *MockStorageEngine) DeleteFile(ctx context.Context, filepath string) error { return nil }

func (m *MockStorageEngine) Close() error { return nil }
// freePort reserves an unused TCP port on localhost.
func freePort(t *testing.T) int {
t.Helper()
ln, err := net.Listen("tcp", "127.0.0.1:0")
if err != nil {
t.Fatalf("reserving port: %v", err)
}
defer ln.Close()
return ln.Addr().(*net.TCPAddr).Port
}

// postJSONRPC posts a JSON-RPC request to the streamable HTTP endpoint and
// decodes the response, handling both plain JSON and SSE replies.
func postJSONRPC(t *testing.T, url string, body interface{}) (map[string]interface{}, error) {
t.Helper()
payload, err := json.Marshal(body)
if err != nil {
t.Fatalf("marshaling request: %v", err)
}
req, err := http.NewRequest(http.MethodPost, url, bytes.NewReader(payload))
if err != nil {
t.Fatalf("creating request: %v", err)
}
req.Header.Set("Content-Type", "application/json")
req.Header.Set("Accept", "application/json, text/event-stream")

client := &http.Client{Timeout: 10 * time.Second}
resp, err := client.Do(req)
if err != nil {
return nil, err
}
defer resp.Body.Close()
data, err := io.ReadAll(resp.Body)
if err != nil {
return nil, err
}
if resp.StatusCode != http.StatusOK {
return nil, fmt.Errorf("unexpected status %d: %s", resp.StatusCode, string(data))
}

var decoded map[string]interface{}
if strings.Contains(resp.Header.Get("Content-Type"), "text/event-stream") {
// SSE reply: decode the first data: payload.
for _, line := range strings.Split(string(data), "\n") {
if strings.HasPrefix(line, "data: ") {
if err := json.Unmarshal([]byte(strings.TrimPrefix(line, "data: ")), &decoded); err == nil {
break
}
}
}
return decoded, nil
}
if err := json.Unmarshal(data, &decoded); err != nil {
return nil, err
}
return decoded, nil
}

// TestStreamableHTTPHandshake verifies the MCP initialize handshake and tool
// listing over the streamable HTTP transport (spec 2025-03-26) that Cline
// connects to with transport type "streamableHttp".
func TestStreamableHTTPHandshake(t *testing.T) {
cfg, err := config.LoadFromEnv()
if err != nil {
t.Fatalf("loading config: %v", err)
}
cfg.ServerPort = freePort(t)

srv := mcpserver.New(cfg, &MockEmbedder{}, &MockStorageEngine{}, memory.New(cfg, &MockEmbedder{}, &MockStorageEngine{}))
go func() { _ = srv.Run("streamable-http") }()

baseURL := fmt.Sprintf("http://127.0.0.1:%d/mcp", cfg.ServerPort)

// Wait until the server accepts connections.
deadline := time.Now().Add(5 * time.Second)
for time.Now().Before(deadline) {
conn, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", cfg.ServerPort), 100*time.Millisecond)
if err == nil {
conn.Close()
break
}
time.Sleep(50 * time.Millisecond)
}

// 1. initialize handshake.
initResp, err := postJSONRPC(t, baseURL, map[string]interface{}{
"jsonrpc": "2.0",
"id":      1,
"method":  "initialize",
"params": map[string]interface{}{
"protocolVersion": "2025-03-26",
"capabilities":    map[string]interface{}{},
"clientInfo": map[string]interface{}{
"name":    "unit-test",
"version": "0.0.0",
},
},
})
if err != nil {
t.Fatalf("initialize failed: %v", err)
}
result, _ := initResp["result"].(map[string]interface{})
if result == nil {
t.Fatalf("initialize returned no result: %v", initResp)
}
if _, ok := result["serverInfo"]; !ok {
t.Errorf("initialize result missing serverInfo: %v", result)
}
if _, ok := result["capabilities"]; !ok {
t.Errorf("initialize result missing capabilities: %v", result)
}

// 2. tools/list must expose both tools.
listResp, err := postJSONRPC(t, baseURL, map[string]interface{}{
"jsonrpc": "2.0",
"id":      2,
"method":  "tools/list",
"params":  map[string]interface{}{},
})
if err != nil {
t.Fatalf("tools/list failed: %v", err)
}
result, _ = listResp["result"].(map[string]interface{})
if result == nil {
t.Fatalf("tools/list returned no result: %v", listResp)
}
tools, _ := result["tools"].([]interface{})
names := make(map[string]bool)
for _, tool := range tools {
if m, ok := tool.(map[string]interface{}); ok {
if name, ok := m["name"].(string); ok {
names[name] = true
}
}

}
if !names["search_knowledge"] || !names["read_document_chunk"] {
t.Errorf("expected both tools to be listed, got %v", names)
}
}
