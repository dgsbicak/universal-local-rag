# Implementation Plan: `store_knowledge` — agent memory for local-rag

*Date: 2026-10-18 · Status: approved for implementation · Target: Go module `local-rag-mcp`*

## 1. Goal

Add MCP tools so agents can **store** information in the local knowledge base at runtime and **forget** it by key — no disk files required. Retrieval then works with the existing `search_knowledge` and `read_document_chunk` tools, unchanged.

Tools to add:
1. `store_knowledge(text: required, key: optional)`
2. `forget_knowledge(key: required)`

## 2. System overview (read first)

| Component | Facts the implementer must know |
|---|---|
| `cmd/localrag/main.go` | `serve` builds embedder + qdrant engine + `mcpserver.New(cfg, e, s)`. **No changes needed here.** |
| `internal/config/config.go` | Env config via godotenv, `getEnvInt(key, default)` helpers. |
| `internal/embedder/embedder.go` | `EmbedText(ctx, []string)` = **doc-side** embeddings (no query prefix). `EmbedQuery` = query-side (prepends `QUERY_INSTRUCTION`). **Always use `EmbedText` for stored content.** Embedder batches internally (`MAX_BATCH_SIZE`). |
| `internal/chunker/chunker.go` | `NewChunker(size, overlap, minTokens)`, `SplitText(text) []ChunkResult{Text, Offset, Length}`. Rune-based (size 1024 = **runes**, despite Makefile `info` text saying bytes). |
| `internal/storage/engine.go` | `Engine` interface: `EnsureCollection`, `Search`, `GetChunk`, `Insert` (upsert of `ChunkRecord{Filepath, ChunkID, Content, Vector}`), `DeleteFile`, `Close`. **Already has everything needed — do NOT modify the storage layer.** |
| `internal/storage/qdrant/engine.go` | Point ID = `fnv64a("filepath:chunkID")` — deterministic, idempotent upsert per (filepath, chunkID). Payload: `filepath`, `chunk_id`, `snippet` (first 200 **bytes**), `content`. `DeleteFile` = filter-delete by exact `filepath`. **Do not change the ID scheme.** |
| `internal/indexer/indexer.go` | Reference write pipeline: `DeleteFile` → `SplitText` → `EmbedText` → `Insert`. Mirror this exactly. |
| `internal/mcpserver/server.go` | `Server{config, embedder, storage, mcpServer}`. `New(cfg, e, s)` constructs + `registerTools()`. Handler convention: parse args with `request.GetString(name, "")`, validate, call dep, return `mcp.NewToolResultText(...)` or `mcp.NewToolResultError(...), nil` (never a raw error). |
| `internal/storage/fake/engine.go` | In-memory `Engine` for tests. `GetChunk` returns `storage.ErrChunkNotFound` when absent. |

**Key invariant:** real indexed files are stored under **absolute** paths (start with `/`), so a virtual `memory/` prefix can never collide with a real file. Do not "fix" path handling to make it relative.

## 3. Design decisions

1. **Virtual namespace** — stored notes get `Filepath = "memory/<key>"`.
   - `key` given → `memory/<sanitized-key>`; re-storing the same key = **replace** (delete-then-insert) = idempotent update.
   - `key` omitted/empty → `memory/auto-<8 hex chars>` (crypto/rand) = append-only.
2. **Key sanitization** (prevents path tricks, keeps keys URL/MCP-safe):
   lowercase → keep only `[a-z0-9._]`, every other char becomes `-`, collapse consecutive `-` → trim leading/trailing `-` and `.` → cap 100 chars → if result empty, treat as no key (auto).
   Examples: `"My Project: v2!"` → `my-project-v2`; `"../etc/passwd"` → `etc-passwd`; `"  "` → `` (auto).
3. **Size cap** — `MAX_STORE_CHARS` env (new), default `100000`, counted in **runes** (`utf8.RuneCountInString`). Exceeding → clear error before any embedding work.
4. **Construction** — build the `Memorizer` **inside `mcpserver.New`** from the existing `cfg` + injected embedder/storage. No `main.go` change, no `New()` signature change (keeps existing tests compiling).
5. **No storage-layer changes, no new dependencies** (stdlib only: `crypto/rand`, `encoding/hex`, `strings`, `unicode/utf8`, `time`).
6. **Out of scope:** timestamps/source metadata in payload, listing/expiration of notes, partial edits (full replace only), hybrid lexical search. (Payload changes would touch the qdrant engine — deliberately deferred.)

---

# Implementation phases

Execute phases **in order**. Each phase is independently buildable and testable:
after each phase run `go build ./...` and the phase's own test command before moving on.

## Phase 0 — Baseline check (5 min)

Goal: confirm the starting state before touching anything.

```bash
go build ./...                       # must be clean
go test ./internal/mcpserver/...     # must pass (per HANDOFF.md)
```

Known pre-existing failures — **do not fix, do not be alarmed**:
- `go test ./...` fails to *build* in `internal/storage/fake` and `internal/tokenizer` (mechanical package-declaration/constant bugs documented in `HANDOFF.md` → "Test situation"). Leave both alone.

## Phase 1 — Config: `MAX_STORE_CHARS` (10 min)

**File:** `internal/config/config.go` (modify, 2 small edits)

1. In `struct Config`, inside the `// Search/Indexing settings` block, after `MaxSearchLimit int`:
   ```go
   	// Memory (store_knowledge) settings
   	MaxStoreChars int
   ```
2. In `LoadFromEnv`, in the returned `&Config{...}`, after the `MaxSearchLimit:` line:
   ```go
   		MaxStoreChars:     getEnvInt("MAX_STORE_CHARS", 100000),
   ```

**Verify:** `go build ./...`

## Phase 2 — New package `internal/memory` (core logic) (1 h)

**Files:** `internal/memory/memory.go` (NEW), `internal/memory/memory_test.go` (NEW)

This phase is self-contained: it imports only existing packages and adds no MCP surface. It is the heart of the feature — get the semantics right here.

### 2.1 `internal/memory/memory.go` — exact content

```go
// Package memory provides agent long-term memory on top of the storage
// engine. Notes are stored under the virtual "memory/" filepath namespace,
// which can never collide with indexed real files (stored by absolute path).
package memory

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"local-rag-mcp/internal/chunker"
	"local-rag-mcp/internal/embedder"
	"local-rag-mcp/internal/storage"
)

// VirtualPrefix is the filepath namespace reserved for stored agent notes.
const VirtualPrefix = "memory"

const maxKeyLen = 100

// Errors returned by Store.
var (
	ErrEmptyText   = fmt.Errorf("text must not be empty")
	ErrTextTooLong = fmt.Errorf("text exceeds the MAX_STORE_CHARS limit")
)

// Memorizer stores and forgets agent notes in the knowledge base.
type Memorizer interface {
	// Store chunks and embeds text and upserts it under "memory/<key>"
	// (or an auto-generated key when key is empty). Re-storing under an
	// existing key replaces the previous version. Returns the virtual
	// path and the number of chunks written.
	Store(ctx context.Context, key, text string) (path string, chunkCount int, err error)
	// Forget removes all chunks stored under "memory/<key>". No-op if absent.
	Forget(ctx context.Context, key string) error
}

type memorizer struct {
	embedder embedder.Embedder
	storage  storage.Engine
	chunker  *chunker.Chunker
	maxChars int
}

// New creates a Memorizer with the same dependencies as the file indexer.
func New(e embedder.Embedder, s storage.Engine, c *chunker.Chunker, maxChars int) Memorizer {
	return &memorizer{embedder: e, storage: s, chunker: c, maxChars: maxChars}
}
```

```go
func (m *memorizer) Store(ctx context.Context, key, text string) (string, int, error) {
	if strings.TrimSpace(text) == "" {
		return "", 0, ErrEmptyText
	}
	if utf8.RuneCountInString(text) > m.maxChars {
		return "", 0, ErrTextTooLong
	}

	key = SanitizeKey(key)
	if key == "" {
		key = "auto-" + randomHex(4)
	}
	path := VirtualPrefix + "/" + key

	// Replace semantics: a previous version may have produced more chunks
	// than this one; delete first so stale higher chunk IDs don't survive.
	if err := m.storage.DeleteFile(ctx, path); err != nil {
		return "", 0, fmt.Errorf("failed to delete previous note: %w", err)
	}

	chunks := m.chunker.SplitText(text)
	if len(chunks) == 0 {
		return "", 0, ErrEmptyText
	}

	var records []storage.ChunkRecord
	var texts []string
	for i, ch := range chunks {
		texts = append(texts, ch.Text)
		records = append(records, storage.ChunkRecord{Filepath: path, ChunkID: i, Content: ch.Text})
	}

	// Doc-side embeddings (no query instruction) — matches the file indexer.
	embeddings, err := m.embedder.EmbedText(ctx, texts)
	if err != nil {
		return "", 0, fmt.Errorf("failed to embed note: %w", err)
	}
	if len(embeddings) != len(records) {
		return "", 0, fmt.Errorf("embedding/chunk mismatch: %d != %d", len(embeddings), len(records))
	}
	for i := range records {
		records[i].Vector = embeddings[i]
	}

	if err := m.storage.Insert(ctx, records); err != nil {
		return "", 0, fmt.Errorf("failed to store note: %w", err)
	}
	return path, len(records), nil
}

func (m *memorizer) Forget(ctx context.Context, key string) error {
	return m.storage.DeleteFile(ctx, VirtualPrefix+"/"+SanitizeKey(key))
}

// SanitizeKey normalizes an agent-supplied key into [a-z0-9._-].
func SanitizeKey(key string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(strings.TrimSpace(key)) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '.' || r == '_' {
			b.WriteRune(r)
			continue
		}
		if b.Len() > 0 {
			last := b.String()[b.Len()-1]
			if last != '-' && last != '.' {
				b.WriteByte('-')
			}
		}
	}
	s := strings.Trim(b.String(), "-.")
	if len(s) > maxKeyLen {
		s = strings.Trim(s[:maxKeyLen], "-.")
	}
	return s
}

// randomHex returns nBytes of random data as a hex string (8 hex chars for 4 bytes).
func randomHex(nBytes int) string {
	b := make([]byte, nBytes)
	if _, err := rand.Read(b); err != nil {
		return fmt.Sprintf("%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(b)
}
```

**Notes for the implementer:**
- Mirror the pipeline order from `internal/indexer/indexer.go` (delete → chunk → embed → insert) deliberately.
- Keep the file under ~200 lines (project rule: < 1000 lines/file).
- The `SanitizeKey` collapse logic: only emit a `-` when the previous char isn't already `-` or `.`, so `"a--b"`/`"a..b"` collapse correctly and a leading `-` never appears.


### 2.2 `internal/memory/memory_test.go` — package `memory_test`

Setup: use `fake.NewFakeEngine()` (from `local-rag-mcp/internal/storage/fake`) and a small mock embedder:

```go
type mockEmbedder struct {
	texts [][]string // records what EmbedText received
	dim   int
}

func (m *mockEmbedder) EmbedText(ctx context.Context, texts []string) ([][]float32, error) {
	m.texts = append(m.texts, texts)
	out := make([][]float32, len(texts))
	for i := range out {
		out[i] = make([]float32, m.dim)
		out[i][0] = 1.0 // fixed, non-zero vector
	}
	return out, nil
}

func (m *mockEmbedder) EmbedQuery(ctx context.Context, query string) ([]float32, error) {
	return []float32{1.0}, nil
}
func (m *mockEmbedder) Close() error { return nil }
```

Construct under test: `memory.New(mock, fake, chunker.NewChunker(100, 20, 0), 100000)` — small chunk size so multi-chunk paths are cheap.

| Test | Asserts |
|---|---|
| `TestStore_AutoKey` | `Store(ctx, "", "short note")` → path starts `memory/auto-`, count 1, `fake.GetChunk(path, 0)` returns the exact text |
| `TestStore_WithKey` | `Store(ctx, "My Key!", "hello")` → path exactly `memory/my-key`, chunk retrievable |
| `TestStore_ReplaceSemantics` | store a 250-rune text under key `k` (3 chunks), then a short text under `k` → `GetChunk(path,0)` == new text; `GetChunk(path,1)` == `storage.ErrChunkNotFound` (stale chunk gone) |
| `TestStore_Empty` | `""` and `"   "` → `memory.ErrEmptyText` |
| `TestStore_TooLong` | with max 100_000: a 100_001-rune string (e.g. `strings.Repeat("a", 100001)`) → `memory.ErrTextTooLong`; exactly 100_000 → succeeds. The length check happens before chunking/embedding, so this stays cheap. |
| `TestStore_MultiChunk` | 250-rune text, chunker(100,20,0) → 3 chunks; `GetChunk(path, 0..2)` return the exact `chunker.NewChunker(100,20,0).SplitText(text)` substrings; mock embedder received 3 texts in one call |
| `TestForget` | store key `k` → `Forget("k")` → `GetChunk` = `storage.ErrChunkNotFound`; second `Forget("k")` → nil (no-op) |
| `TestSanitizeKey` | table test: `"My Project: v2!"`→`my-project-v2`; `"../etc/passwd"`→`etc-passwd`; `"a_b.c-d"`→`a_b.c-d`; `"   "`→`""`; 120-char key → `len(result) <= 100`; `"a--b"`→`a-b`; `"-x."`→`x` |

**Verify:** `go build ./... && go test ./internal/memory/...` — all pass.


## Phase 3 — MCP server: register `store_knowledge` + `forget_knowledge` (30 min)

**File:** `internal/mcpserver/server.go` (modify)

1. Imports — add:
   ```go
   	"strings"

   	"local-rag-mcp/internal/chunker"
   	"local-rag-mcp/internal/memory"
   ```
2. `Server` struct — add field:
   ```go
   type Server struct {
   	config    *config.Config
   	embedder  embedder.Embedder
   	storage   storage.Engine
   	memorizer memory.Memorizer
   	mcpServer *server.MCPServer
   }
   ```
3. In `New(...)`, after the `serverObj := &Server{...}` literal and **before** `serverObj.registerTools()`:
   ```go
   serverObj.memorizer = memory.New(e, s,
   	chunker.NewChunker(cfg.ChunkSize, cfg.ChunkOverlap, cfg.MinTokensPerChunk),
   	cfg.MaxStoreChars)
   ```
4. In `registerTools()`, after the `read_document_chunk` tool, append:
   ```go
   	// Tool: store_knowledge
   	s.mcpServer.AddTool(mcp.NewTool("store_knowledge",
   		mcp.WithDescription("Store information into the local knowledge base for later retrieval. Provide a stable 'key' to update the same note on re-store; omit 'key' to append a new one. Retrieve later with search_knowledge, or read_document_chunk using the returned filepath."),
   		mcp.WithString("text", mcp.Description("The information to store"), mcp.Required()),
   		mcp.WithString("key", mcp.Description("Optional stable identifier. Re-storing with the same key replaces the previous version.")),
   		), s.handleStoreKnowledge)

   	// Tool: forget_knowledge
   	s.mcpServer.AddTool(mcp.NewTool("forget_knowledge",
   		mcp.WithDescription("Delete a previously stored note by key (no-op if the note does not exist)."),
   		mcp.WithString("key", mcp.Description("The key the note was stored with"), mcp.Required()),
   		), s.handleForgetKnowledge)
   ```
5. Handlers — append at the end of the file, following the existing handler style exactly:
   ```go
   func (s *Server) handleStoreKnowledge(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
   	text := request.GetString("text", "")
   	if strings.TrimSpace(text) == "" {
   		return mcp.NewToolResultError("missing or invalid 'text' argument"), nil
   	}

   	key := request.GetString("key", "")

   	path, chunks, err := s.memorizer.Store(ctx, key, text)
   	if err != nil {
   		return mcp.NewToolResultError(fmt.Sprintf("failed to store knowledge: %v", err)), nil
   	}

   	return mcp.NewToolResultText(fmt.Sprintf(
   		"Stored %d chunk(s) at %s. Retrieve later with search_knowledge, or read_document_chunk(filepath=%q, chunk_id=0..%d).",
   		chunks, path, path, chunks-1)), nil
   }

   func (s *Server) handleForgetKnowledge(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
   	key := request.GetString("key", "")
   	if key == "" {
   		return mcp.NewToolResultError("missing or invalid 'key' argument"), nil
   	}

   	if err := s.memorizer.Forget(ctx, key); err != nil {
   		return mcp.NewToolResultError(fmt.Sprintf("failed to forget knowledge: %v", err)), nil
   	}

   	return mcp.NewToolResultText(fmt.Sprintf("Deleted note %q (if it existed).", key)), nil
   }
   ```

**Do NOT change** the `New()` signature — existing tests call `mcpserver.New(cfg, &MockEmbedder{}, &MockStorageEngine{})` and must keep compiling.

**Verify:** `go build ./...` (the existing `server_test.go` compiles; `MockStorageEngine` already implements `Insert`/`DeleteFile`).


## Phase 4 — MCP server tests (1 h)

**File:** `internal/mcpserver/server_test.go` (modify)

1. `MockStorageEngine` — extend to capture inserts so tests can assert on stored records:
   ```go
   type MockStorageEngine struct {
   	searchFunc func(ctx context.Context, vector []float32, limit int) ([]storage.SearchResult, error)
   	insertFunc func(ctx context.Context, records []storage.ChunkRecord) error
   	inserted   []storage.ChunkRecord
   }
   ```
   and replace its `Insert` stub:
   ```go
   func (m *MockStorageEngine) Insert(ctx context.Context, records []storage.ChunkRecord) error {
   	if m.insertFunc != nil {
   		return m.insertFunc(ctx, records)
   	}
   	m.inserted = append(m.inserted, records...)
   	return nil
   }
   ```
   (Tests are single-threaded per server instance — no mutex needed, matching the existing style.)

2. `TestStreamableHTTPHandshake` — extend the final tool-name assertion to also require the two new tools:
   ```go
   if !names["search_knowledge"] || !names["read_document_chunk"] ||
   	!names["store_knowledge"] || !names["forget_knowledge"] {
   	t.Errorf("expected all four tools to be listed, got %v", names)
   }
   ```

3. New test `TestStoreKnowledgeRoundTrip` — reuse `freePort` + `postJSONRPC`:
   - Build `cfg` (with `cfg.ServerPort = freePort(t)`) and:
     ```go
     mockStorage := &MockStorageEngine{}
     srv := mcpserver.New(cfg, &MockEmbedder{}, mockStorage)
     go func() { _ = srv.Run("streamable-http") }()
     ```
     (same connect-wait loop as `TestStreamableHTTPHandshake`).
   - Step 1: `initialize` (id 1).
   - Step 2: `tools/call` → `{"name":"store_knowledge","arguments":{"text":"The Q3 deadline is September 30.","key":"q3"}}` (id 2).
     - Assert response `result.content[0].text` contains `memory/q3` and `1 chunk`.
     - Assert `mockStorage.inserted` has exactly 1 record with `Filepath == "memory/q3"`, `ChunkID == 0`, `Content == "The Q3 deadline is September 30."`, `len(Vector) > 0`.
   - Step 3: `tools/call` → `{"name":"forget_knowledge","arguments":{"key":"q3"}}` (id 3) — assert result text contains `Deleted note`.
   - Step 4 (negative): `tools/call` → `{"name":"store_knowledge","arguments":{"text":"   "}}` (id 4) — assert the response signals an error (result `isError` true, or `content[0].text` contains `missing or invalid 'text'`).

**Verify:** `go test ./internal/mcpserver/...` — all pass.


## Phase 5 — Docs & env example (15 min)

**Files:** `.env.example` (modify), `README.md` (modify)

1. `.env.example` — under `# Search/Indexing settings`, after `MAX_SEARCH_LIMIT=20`:
   ```
   # Memory (store_knowledge) settings
   MAX_STORE_CHARS=100000
   ```
2. `README.md`:
   - Key Features: add a bullet —
     `- **Agent Memory**: MCP tools let agents store long-term notes (\`store_knowledge\`) and delete them (\`forget_knowledge\`) without touching disk files.`
   - The MCP tool list: add the two tools:
     ```
     - `store_knowledge`: Store information (optional stable `key` = upsert).
     - `forget_knowledge`: Delete a stored note by key.
     ```
   - After "Quick Start" step 1 (indexing), add a short subsection:
     ```markdown
     ### Agent memory (long-term memory for MCP clients)

     Agents can also write to the knowledge base at runtime:
     - `store_knowledge(text, key?)` → returns the virtual path (`memory/<key>`).
     - Retrieve with the usual `search_knowledge` / `read_document_chunk`.
     - `forget_knowledge(key)` → deletes the note.
     ```

**Verify:** `go build ./...` (no code changed; just re-confirm).


## Phase 6 — Full verification & live E2E (30 min)

1. Unit/build gate:
   ```bash
   go build ./...
   go vet ./internal/memory/... ./internal/mcpserver/...
   go test ./internal/memory/... ./internal/mcpserver/...   # must pass
   make test                                                 # expected: only the two pre-existing broken packages fail
   ```
2. **Live E2E** (this machine has Qdrant + model + a running server per HANDOFF.md):
   ```bash
   make build
   pkill -f bin/local-rag-mcp; sleep 1
   nohup ./bin/local-rag-mcp serve -t streamable-http >/tmp/local-rag-mcp.log 2>&1 & sleep 3
   U=http://127.0.0.1:22113/mcp   # port from .env (SERVER_PORT)
   # 1) initialize (id 1) — expect serverInfo
   curl -s -X POST $U -H 'Content-Type: application/json' -H 'Accept: application/json, text/event-stream' \
     -d '{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-03-26","capabilities":{},"clientInfo":{"name":"e2e","version":"0.0.0"}}}'
   # 2) store (id 2) — expect "memory/e2e-test" in response
   curl -s -X POST $U -H 'Content-Type: application/json' -H 'Accept: application/json, text/event-stream' \
     -d '{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"store_knowledge","arguments":{"key":"e2e-test","text":"The deployment window is the first Tuesday of each month."}}}'
   # 3) search (id 3) — expect memory/e2e-test in results
   curl -s -X POST $U -H 'Content-Type: application/json' -H 'Accept: application/json, text/event-stream' \
     -d '{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"search_knowledge","arguments":{"query":"deployment window"}}}'
   # 4) read chunk (id 4) — expect the exact stored sentence
   curl -s -X POST $U -H 'Content-Type: application/json' -H 'Accept: application/json, text/event-stream' \
     -d '{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"read_document_chunk","arguments":{"filepath":"memory/e2e-test","chunk_id":0}}}'
   # 5) forget (id 5), then search again (id 6) — expect memory/e2e-test gone from results
   curl -s -X POST $U -H 'Content-Type: application/json' -H 'Accept: application/json, text/event-stream' \
     -d '{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"name":"forget_knowledge","arguments":{"key":"e2e-test"}}}'
   ```
   Responses may be SSE (`data: ...`) — parse the `data:` line. **Leave the server running afterwards** (existing convention from HANDOFF.md).


## 7. Pitfalls / do-NOT list

- **Do not modify** `internal/storage/*` — `Insert`/`DeleteFile` are already sufficient and idempotent.
- **Do not change** the Qdrant point-ID scheme (`fnv64a("filepath:chunkID")`).
- **`DeleteFile` before `Insert` is mandatory** — a shorter re-store would otherwise leave stale higher chunk IDs searchable.
- **Use `EmbedText`, never `EmbedQuery`**, for stored content (the query instruction prefix would skew similarity).
- **Errors are returned as `(mcp.NewToolResultError(msg), nil)`** — never a raw Go error (existing convention).
- Real file paths are absolute; the `memory/` collision-free guarantee depends on it — don't refactor path handling.
- Snippet truncation in the qdrant engine is **byte**-based (200 bytes); pre-existing, fine for this task.
- No new Go dependencies; keep `memory.go` under ~200 lines (project rule: < 1000 lines/file).
- The two pre-existing broken test packages (`storage/fake`, `tokenizer`) must not be touched as part of this task.
- Mocks in tests are per-test single-threaded — don't add mutexes where the existing code doesn't have them.

## 8. Future work (explicitly out of scope)

- `created_at`/`source` payload fields (requires qdrant payload change).
- Note listing, expiration, partial edits.
- Lexical/hybrid (BM25 + dense) retrieval.
- Fixing the pre-existing broken test packages (separate task — fixes listed in `HANDOFF.md`).

## 9. Definition of done

- [ ] `go build ./...` clean
- [ ] `go test ./internal/memory/... ./internal/mcpserver/...` green
- [ ] `tools/list` over HTTP shows all four tools
- [ ] Live E2E: store → search → read chunk → forget → search (note gone) all verified against real Qdrant
- [ ] Server left running on port 22113
- [ ] `README.md` + `.env.example` updated

