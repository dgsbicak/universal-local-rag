# Implementation Plan — Universal Local RAG MCP Server (Go + Qdrant)

**Status:** Ready for agent handoff
**Repository:** `universal-local-rag` (this repo)
**Design source:** "Agentic RAG System with Golang" note, **updated architecture only** (Go + Qdrant). The original embedded-engine variant from that note is superseded — do **not** implement the Bluge/embedded version.

---

## 0. How to use this plan

- Work through **Phase 0 → Phase 8 in order**. Each phase is self-contained: goal, deliverables, requirements, acceptance criteria, and verification commands. A subagent can be assigned one phase at a time; hand it this file plus the previous phases' commit reports as context.
- The contracts in **§3 are frozen**. Any phase that needs to change them must update §3 first (with an explanation) before coding around the new shape.
- Third-party Go APIs move fast. Before writing code against `mcp-go`, `qdrant/go-client`, or `onnxruntime_go`, verify the current API in their docs/README and pin the versions you actually use in `go.mod`. The sketches below are behavioral references, not copy-paste truth.
- Git discipline: one branch per phase (`bionic/phase-N-<slug>`), merged to `main` only when all acceptance criteria pass. Commit message format: `Phase N: <short summary>`.

---

## 1. Purpose & scope

Build a single Go binary, **`localrag`**, that:

1. **Indexes** any local directory (markdown notes, code in any language) — chunks the text, embeds it on CPU with `bge-small-en-v1.5` via ONNX Runtime, and stores vectors + payloads in a local Qdrant container.
2. **Serves MCP over stdio** to LLM clients (Bionic, Cline, or any MCP-capable agent), exposing exactly two tools:
   - `search_knowledge(query)` — find where information lives (compact top-k snippets).
   - `read_document_chunk(filepath, chunk_id)` — fetch the exact full chunk on demand.

The two-tool design deliberately prevents an LLM from pulling whole 10k-line files into context and blowing the KV cache: search returns ~200-char snippets; full content is only loaded when explicitly requested, one chunk at a time.

**Non-goals for v1:** no reranking model, no filesystem watcher / incremental sync (re-run `index` manually), no HTTP/SSE transport (stdio only), no auth, no GPU inference, no multi-collection support, no language-aware code chunking (code is treated as text).

---

## 2. Architecture overview

```
+-------------------------------------------------------------------------+
|                              LLM Client                                 |
|                       (Bionic / Cline / Agent)                          |
+-------------------------------------------------------------------------+
                                    |
                            stdio (JSON-RPC 2.0)
                                    v
+-------------------------------------------------------------------------+
|                    MCP Server (`localrag serve`)                        |
|   tools: search_knowledge(query, limit?)                                |
|          read_document_chunk(filepath, chunk_id)                        |
+-------------------------------------------------------------------------+
        |                                                 |
        v                                                 v
+-----------------------+                       +-------------------------+
| Embedder (internal/    |                       | Storage Engine           |
| embedder, internal/    |                       | (storage.Engine iface,   |
| tokenizer)             |                       |  storage.QdrantEngine)   |
| - BERT WordPiece       |                       +-------------------------+
| - onnxruntime_go (CPU) |                                 |
| - bge-small-en-v1.5    |                                 v
+-----------------------+                       +-------------------------+
        |                                       | Qdrant Go client (gRPC)  |
        +------------ [ []float32 ] ------------>+-------------------------+
                                                 | gRPC :6334 / REST :6333 |
                                                 v
                                         +-------------------------+
                                         | Qdrant Docker container |
                                         | - HNSW, Cosine, 384-d   |
                                         | - payload: filepath,    |
                                         |   chunk_id, content     |
                                         +-------------------------+

Index path (offline): `localrag index <dir>` → walk files → chunker → embedder
(batched) → DeleteFile + Insert per file into Qdrant. All progress logs go to
stderr; stdout is reserved for the MCP protocol (and, in CLI modes, result JSON).
```

**Query path:** LLM calls `search_knowledge` → embed query (with BGE retrieval instruction prefix) → dense top-k on Qdrant → compact JSON snippets returned. If a snippet is insufficient, LLM calls `read_document_chunk` with the returned coordinates → exact chunk text returned.

---

## 3. Frozen contracts

These types/signatures are the seam between phases. Implementations may be richer; this surface must hold.

**Fidelity notes vs the original architecture plan (Go + Qdrant):** PLAN.md is a strict superset of that plan — no contract was dropped or contradicted. Five deliberate refinements, each preserving the original's behavior and intent:
1. `Engine.Insert` is batched (`[]ChunkRecord`) instead of per-chunk `(filepath, chunkID, content, vector)`, with added `EnsureCollection`/`DeleteFile` — required to realize the plan's own "UUIDs derived from filepath + chunk_id" idempotency and stale-chunk-free re-indexing. `Search`, `GetChunk`, and `Close` signatures are unchanged.
2. `GetChunk` retrieves via the computed deterministic point ID instead of a payload-match filter — identical output contract (exact content or not-found), O(1).
3. `search_knowledge` gained an optional `limit` input (default 3); calling it with only `query` behaves exactly as specified in the original.
4. Recursive file-tree traversal lives in `internal/indexer`, not the chunker package; extension inclusion rules remain configurable (`--ext`). The chunker stays a pure splitter, matching the original's output schema exactly.
5. Phase re-slicing: the original phase 1 "empty MCP server on stdio" ships in P7 here, and the tokenizer is its own phase (P3); every deliverable of original phases 1–5 maps onto P0–P8.

### 3.1 Storage (`internal/storage/engine.go`)

```go
package storage

import "context"

type SearchResult struct {
    Filepath string  `json:"filepath"` // relative to index root, "/" separators
    ChunkID  int     `json:"chunk_id"` // per-file chunk index, 0-based
    Snippet  string  `json:"snippet"`  // first 200 characters of Content
    Score    float32 `json:"score"`    // cosine similarity from Qdrant
}

type ChunkRecord struct {
    Filepath string   // relative to index root, "/" separators
    ChunkID  int      // per-file chunk index, 0-based
    Content  string   // raw chunk text (un-truncated)
    Vector   []float32// exactly 384 dims
}

type Engine interface {
    // EnsureCollection creates the collection if it does not exist.
    EnsureCollection(ctx context.Context) error
    // Search runs a dense-vector top-k search and returns ranked results.
    Search(ctx context.Context, vector []float32, limit int) ([]SearchResult, error)
    // GetChunk returns the exact stored content for (filepath, chunkID).
    // It must return ErrChunkNotFound when no such chunk is indexed.
    GetChunk(ctx context.Context, filepath string, chunkID int) (string, error)
    // Insert upserts a batch of chunks. Point IDs are deterministic
    // functions of (Filepath, ChunkID), so re-inserting the same pair is idempotent.
    Insert(ctx context.Context, records []ChunkRecord) error
    // DeleteFile removes every chunk stored under `filepath` (no-op if none).
    DeleteFile(ctx context.Context, filepath string) error
    Close() error
}

var ErrChunkNotFound = errors.New("chunk not found")
```

Per-file replace semantics (re-indexing a changed file must not leave stale chunks) are composed by the indexer as `DeleteFile(rel)` followed by `Insert(recordsForRel)`.

### 3.2 Chunker (`internal/chunker`)

```go
package chunker

type Config struct {
    Size int     // max characters per chunk (default 1500)
    Overlap float64 // fraction of previous chunk carried into next (default 0.20)
}

func DefaultConfig() Config

// SplitFile chunks raw file content. Filepath is stored on each Chunk for
// traceability but does not affect splitting. IDs are sequential from 0.
func SplitFile(filepath, content string, cfg Config) []Chunk

type Chunk struct {
    Filepath string
    ID       int
    Content  string
}
```

### 3.3 Tokenizer (`internal/tokenizer`)

```go
package tokenizer

const MaxSeqLen = 512

// NewFromVocabFile loads a BERT vocab.txt and builds the WordPiece table.
func NewFromVocabFile(path string) (*Tokenizer, error)

// Encode tokenizes `text` with standard BERT rules (lowercase, split on
// non-word chars, WordPiece greedy matching, max word length 20). With
// addSpecial=true it wraps the result in [CLS] ... [SEP]. Output is truncated
// to MaxSeqLen tokens (right-truncation), padded nowhere — callers pad.
func (t *Tokenizer) Encode(text string, addSpecial bool) (inputIDs []int64, attentionMask []int64, typeIDs []int64)
```

### 3.4 Embedder (`internal/embedder`)

```go
package embedder

// QueryInstruction is prepended to search queries only — never to indexed
// document chunks — per BGE s2p retrieval guidance.
const QueryInstruction = "Represent this sentence for searching relevant passages:"

type Embedder interface {
    // EmbedText embeds document chunks (no instruction prefix), batched internally.
    EmbedText(ctx context.Context, texts []string) ([][]float32, error)
    // EmbedQuery embeds one search query (instruction prepended internally).
    EmbedQuery(ctx context.Context, query string) ([]float32, error)
    Close() error
}

// New loads the ONNX model from `modelDir` (expects model.onnx + vocab.txt inside).
func New(modelDir string, batchSize int) (Embedder, error)
```

Every vector must be **exactly 384 dims** and L2-normalized.

### 3.5 MCP tools (`internal/mcpserver`)

| Tool | Input schema | Output |
|---|---|---|
| `search_knowledge` | `{ "query": string (required), "limit": int (optional, 1–20, default 3) }` | One text content block containing a compact JSON array of `storage.SearchResult`: `[{"filepath":"…","chunk_id":4,"snippet":"…","score":0.83}]`. Empty result → `[]`. |
| `read_document_chunk` | `{ "filepath": string (required), "chunk_id": int (required) }` | One text content block containing the raw, un-truncated chunk text. Missing chunk → tool error `"no such chunk: <filepath>#<id>"`. |

Transport: **stdio only**. Server name `universal-local-rag`, version `0.1.0`.

---

## 4. Tech stack & external dependencies

| Concern | Choice | Notes |
|---|---|---|
| Language / toolchain | Go ≥ 1.23 (install latest stable) | **Go is not installed on this machine yet — Phase 0.** Install from https://go.dev/dl to `~/sdk` or `/usr/local/go`; add bin dir to PATH persistently. |
| MCP SDK | `github.com/mark3labs/mcp-go` | Named in the design doc. Verify current API before coding (server construction, tool registration, stdio serve). Do not swap SDKs without updating §0/this table. |
| Vector store client | `github.com/qdrant/go-client` | gRPC on 6334. Verify which search call is currently recommended (`Search` vs successor query API) and use that; behavior contract = dense top-k with payload fetch. |
| ONNX runtime (Go) | `github.com/yalue/onnxruntime_go` + the **ONNX Runtime C library** for this OS/arch | CGO wrapper over the stable ONNX C API. Check repo health before committing; if it is broken on Go 1.2x, evaluate its maintained forks first — a different *wrapper* is acceptable as long as the §3.4 contract holds. The C lib (headers + shared library) must be vendored locally and linked via CGO flags owned by the Makefile (`make deps`), never ad-hoc env vars in commits. |
| Embedding model | `BAAI/bge-small-en-v1.5` (HF) | **ONNX export ships in the repo:** `onnx/model.onnx` (~133 MB, fp32). Also needs `vocab.txt` from the repo root for the tokenizer (download `tokenizer.json` too as a cross-check reference). 384-dim output, max 512 tokens. |
| Vector store | Qdrant Docker image (`qdrant/qdrant`) | Pin the concrete version tag confirmed in Phase 0 into `docker-compose.yml`. Ports 6333 (REST/UI) / 6334 (gRPC), volume-mounted storage at `./qdrant_data` → `/qdrant/storage`. |
| CLI framework | stdlib `flag` only | Keep the dependency surface minimal; subcommands are hand-dispatched in `main.go`. |

**Environment facts (verified 2026-10-13):** Docker 29.8.2 + Compose v5.6.0 present; Go absent; repo is a clean single initial commit (`README.md`, `LICENSE`, `.gitignore`).

---

## 5. Repository layout

```
universal-local-rag/
├── PLAN.md                      # this file — the implementation contract
├── README.md                    # updated in Phase 8 with usage + MCP client config
├── Makefile                     # deps, model, build, test, compose shortcuts (Phase 1)
├── docker-compose.yml           # Qdrant container (Phase 1)
├── go.mod / go.sum              # module name: local-rag-mcp (Phase 1)
├── .gitignore                   # extended in Phase 1 (see §7.9)
├── cmd/
│   └── localrag/
│       └── main.go              # CLI dispatcher: index | search | serve
├── internal/
│   ├── config/config.go         # env + flag resolution, defaults (§6)
│   ├── chunker/chunker.go       # pure-stdlib splitter + tests
│   ├── tokenizer/tokenizer.go   # BERT WordPiece from vocab.txt + golden tests
│   ├── embedder/embedder.go     # ONNX session, pooling, batching + tests (build tag)
│   ├── storage/
│   │   ├── engine.go            # §3.1 interface + SearchResult + ChunkRecord
│   │   ├── qdrant/engine.go     # QdrantEngine implementation
│   │   └── fake/fake.go         # in-memory Engine for unit tests (no Docker)
│   ├── indexer/indexer.go       # traversal + per-file chunk→embed→store pipeline
│   └── mcpserver/server.go      # MCP server, tool registration, handlers
├── scripts/
│   └── download_model.sh        # fetches model.onnx + vocab.txt (+tokenizer.json) from HF
├── vendor/onnx/                 # ONNX Runtime C lib (headers + .so), gitignored (Phase 4)
├── testfixtures/mini-vault/     # small multi-file fixture for integration E2E
│   ├── notes/alpha.md           # contains the phrase "the quick brown fox"
│   ├── code/sample.go           # Go file with a distinctive comment string
│   └── scripts/tool.py          # Python file with another unique marker phrase
└── qdrant_data/                 # container volume (gitignored)
```

Binary name: `localrag` (built into `bin/localrag`). Module path: `local-rag-mcp`.

---

## 6. Configuration

All runtime configuration is env-var driven with sane defaults; CLI flags override for the indexing/search commands. The MCP server (`serve`) reads only env vars, since it has no interactive user.

| Variable | Default | Meaning |
|---|---|---|
| `RAG_QDRANT_HOST` | `localhost` | Qdrant gRPC host |
| `RAG_QDRANT_PORT` | `6334` | Qdrant gRPC port |
| `RAG_COLLECTION` | `local_rag_chunks` | Collection name (vector size 384, Cosine) |
| `RAG_MODEL_DIR` | `~/.cache/universal-local-rag/models/bge-small-en-v1.5` | Directory containing `model.onnx` + `vocab.txt` |

CLI flags (`localrag index <path>`): `--ext` (comma list, repeatable; overrides default allowlist), `--max-file-size` (default `10MiB`, accepts `NKiB/NMiB/NNB`), `--workers` (embedding pool size, default 4), `--batch-size` (embedder batch, default 16), `--dry-run` (chunk + count only; no embedding or writes).

Default extension allowlist (case-insensitive): `.md .markdown .txt .go .py .js .ts .jsx .tsx .c .h .cpp .cc .hpp .java .rs .rb .sh .sql .yml .yaml`.

`localrag search "query" [--limit N]`: prints the same JSON array `search_knowledge` returns, to stdout. This is the no-Docker-MCP-client smoke path and must always work when Qdrant + model are up.

---

## 7. Component specifications

### 7.1 Tokenizer (`internal/tokenizer`)

Standard BERT WordPiece, implemented from scratch against `vocab.txt` (no third-party NLP deps):

1. Load vocab: each non-empty line → token; build map token→id. `[PAD]=0`, `[UNK]=100` must exist (fail loudly if the file is malformed).
2. Preprocess: NFC-normalize, lowercase. Split on regex `[^a-z0-9_!?.]+` boundaries using the classic BERT rule — a character is *special* only if it is ASCII punctuation in `[!\"#\$%&'\(\)*\+,\-\.\/:;<=>\?@\[\\\]\^_\`{|}~]`; each special char becomes its own token; other non-matching characters (unicode, digits are word chars) attach to surrounding words.
3. WordPiece greedy match per word chunk with the `##` prefix convention; unknown → `[UNK]`. Words longer than 20 characters skip directly to `[UNK]`.
4. With specials: output = `[CLS]`, tokens…, `[SEP]`; right-truncate so total ≤ 512 (i.e., drop tail content tokens, keep both sentinels). `attentionMask` is all-ones for produced tokens; `typeIDs` all zeros (RoBERTa-based model; harmless and keeps the tensor contract uniform).

**Verification hook:** after implementation, cross-check a handful of encodings against HF's `tokenizer.json` semantics (it can be loaded with any JSON tool / small Python script during development — do not commit the reference script to the repo unless it is useful as documentation). Golden unit tests must use the real `vocab.txt` (downloaded in Phase 0) via a build tag so plain `go test ./...` never requires model assets.

### 7.2 Chunker (`internal/chunker`) — exact algorithm

Deterministic; pure stdlib. `overlapLen := Size * 2 / 10` (integer math; for defaults: 300).

```
func SplitFile(content):
  content = replace "\r\n" and lone "\r" with "\n"; trim leading/trailing whitespace
  if strings.TrimSpace(content) == "": return []
  blocks := split on "\n\n" (drop empty/whitespace-only pieces)
  segments := for each block:
      if len(block) <= Size: [block]
      else: hard-cut into consecutive pieces of exactly Size chars, last piece = remainder
  chunks := []; prev := ""
  for seg in segments (in order):
      cur := ""
      if has previous chunk AND at least one upcoming segment fits after the tail:
          tail := last overlapLen chars of prev   // min(overlapLen, len(prev))
          cur  := tail
      while next segment exists AND (cur == "" ? len(seg) : len(cur)+2+len(seg)) <= Size:
          append seg to cur (joined by "\n\n")
      if cur == "": cur = first still-unconsumed segment (guaranteed to fit, since segments ≤ Size)
      chunks.append{ID: n, Content: cur}; prev := cur
  return chunks
```

Properties the tests must pin down: every chunk ≤ `Size` chars; consecutive chunks share a suffix/prefix of exactly `overlapLen` characters wherever overlap applied (no overlap when previous chunk is shorter than `overlapLen`); input order preserved; empty/whitespace-only input → zero chunks; single short paragraph → one chunk with no padding.

### 7.3 Embedder (`internal/embedder`) — ONNX pipeline

1. **Session init:** load `<RAG_MODEL_DIR>/model.onnx` via `onnxruntime_go`. Read the session's declared inputs at startup and wire tensors to whatever inputs actually exist (expected: `input_ids`, `attention_mask`, `token_type_ids`; if an input is absent from this export, omit it). Expected output: `last_hidden_state` shape `[batch, seq, 384]` — assert dim-2 == 384 at startup and fail with a clear message otherwise.
2. **Batching:** `EmbedText` processes its texts in batches of `batchSize` (default 16). Within a batch: tokenize each text (`addSpecial=true`), right-pad to the longest sequence in the batch, build int64 tensors `[b, s]`.
3. **Pooling (critical for quality):** sentence vector = **mean** of `last_hidden_state[b, t]` over positions where `attentionMask[b,t]==1`, then L2-normalize. Do **not** use CLS-token pooling — BGE expects mean pooling; using CLS silently degrades retrieval.
4. **Query path:** `EmbedQuery` = `EmbedText([QueryInstruction + query])[0]`. The instruction prefix is applied here and nowhere else (never to indexed chunks).
5. CPU-only inference; set intra-op thread count sensibly for the host core count. Keep the session open for the process lifetime (`Close()` on shutdown).

### 7.4 Storage — Qdrant engine (`internal/storage/qdrant`)

- **EnsureCollection:** check existence; if missing, create with `VectorParams{Size: 384, Distance: Cosine}` and no payload index config (payloads are small; default indexing is fine for v1).
- **Deterministic point IDs:** UUIDv5 (SHA-1) over the string `<filepath>#<chunkID>` using a fixed namespace constant defined in this package. Same input → same ID, always: this makes `Insert` idempotent and `GetChunk` a direct retrieval by computed ID.
- **Insert:** upsert in sub-batches of ≤ 64 points with wait=true; point payload = `{filepath, chunk_id, content}` (the frozen Qdrant schema).
- **DeleteFile:** delete-by-filter `filepath == <rel>` (wait=true); absence of matches is not an error.
- **Search:** dense top-k on the collection's single vector config with `limit`; map hits → `SearchResult` (`Snippet` = first 200 chars of payload content; `Score` as returned).
- **GetChunk:** compute the deterministic ID and retrieve that point; if missing, return `storage.ErrChunkNotFound`. (Direct retrieval beats a filtered scan since IDs are derived.)
- Connection: gRPC to host/port from config. On any transport error, surface a message naming the collection and port — this binary is local-first and operators should see actionable errors.

### 7.5 Indexer (`internal/indexer`)

Per-file pipeline (each file handled atomically inside one worker):
`read → validate UTF-8 → SplitFile → EmbedText(batched) → engine.DeleteFile(rel) → engine.Insert(records)`.

Traversal rules:
- `filepath.WalkDir` from the root; **always skip** dot-directories at any depth (`.git`, `.obsidian`, …), symlinked files/dirs, and anything not matching the extension allowlist.
- Skip + warn to stderr: files larger than `--max-file-size`; files whose content is not valid UTF-8 (`utf8.Valid`).
- Stored filepath = path relative to root with `/` separators (use `filepath.ToSlash`).

Concurrency & reporting: walk sequentially; embed+store in a worker pool of `--workers`. Per-file stderr line on success: `indexed <rel> (<n> chunks)`. Collect per-file errors, keep going, print a summary (`N indexed, M skipped, K failed`) and exit 1 if any file hard-failed (skips are not failures). Qdrant unreachable at start → fail fast with the actionable message from §7.4.

`--dry-run`: run traversal + chunking only; report per-file chunk counts and totals without touching the embedder or Qdrant. This must work **without** model assets present (it is the Phase 2/6 acceptance path before ONNX exists).

### 7.6 MCP server (`internal/mcpserver`)

- Build with `mark3labs/mcp-go`; name/version per §3.5; serve on stdio.
- **Stdout purity rule (critical):** *nothing* may be written to stdout except the JSON-RPC protocol stream. All logs, progress, and diagnostics → stderr. A stray `fmt.Println` here corrupts the protocol and is a release blocker.
- Startup sequence: load config → connect Qdrant + `EnsureCollection` → build embedder (model dir from env; **if model files are missing, exit non-zero with a message pointing at `make model`** — do not start half-functional). Any startup failure exits before the protocol begins.
- Handlers: `search_knowledge` validates/defaults `limit`, calls `EmbedQuery` → `Engine.Search` → marshals `[]SearchResult`. `read_document_chunk` calls `Engine.GetChunk`; maps `ErrChunkNotFound` to a tool error (not an empty success). Handler errors are returned as MCP tool errors with human-readable messages; the server must never crash the process on a bad request.
- Unit-testable: construct the server/handlers against `storage.Engine`, so handler logic can be tested with `internal/storage/fake` and zero Docker/ONNX dependencies.

### 7.7 CLI (`cmd/localrag`)

```
localrag index <path> [flags]   # §6 flags; logs to stderr, summary last
localrag search "<query>" [--limit N]   # JSON array on stdout (default limit 3)
localrag serve                  # MCP stdio server (env-configured)
```

Hand-rolled subcommand dispatch over stdlib `flag` (one `FlagSet` per subcommand). Unknown command → usage to stderr, exit 2.

### 7.8 Infrastructure files

**`docker-compose.yml`** (Phase 1; pin the Qdrant image tag confirmed in Phase 0):

```yaml
services:
  qdrant:
    image: qdrant/qdrant:<TAG-CONFIRMED-IN-PHASE-0>
    container_name: local-rag-qdrant
    ports:
      - "6333:6333"   # REST + UI
      - "6334:6334"   # gRPC
    volumes:
      - ./qdrant_data:/qdrant/storage
    restart: unless-stopped
    healthcheck:
      test: ["CMD", "wget", "-qO-", "http://127.0.0.1:6333/healthz"]
      interval: 5s
      timeout: 3s
      retries: 12
```

**`scripts/download_model.sh`:** `mkdir -p "$RAG_MODEL_DIR"`; curl `-fL --retry 3` from Hugging Face resolve URLs into it, skipping files that already exist and are non-empty:
- `https://huggingface.co/BAAI/bge-small-en-v1.5/resolve/main/onnx/model.onnx` → `$RAG_MODEL_DIR/model.onnx`
- `…/resolve/main/vocab.txt` → `$RAG_MODEL_DIR/vocab.txt`
- `…/resolve/main/tokenizer.json` → `$RAG_MODEL_DIR/tokenizer.json` (reference/cross-check only)

**`Makefile` targets:** `deps` (download ONNX Runtime C lib + headers into `vendor/onnx/`, version pinned in the Makefile), `model` (= download_model.sh with default dir), `build` (`CGO_ENABLED=1 go build -o bin/localrag ./cmd/localrag` with CGO flags pointing at `vendor/onnx/`), `test` (unit, no Docker: `go test ./...` — must pass with Qdrant down and model absent), `test-integration` (`go test -tags integration ./...`, requires compose up + model; run after `wait-qdrant`), `up` / `down` / `logs` (compose passthrough), `wait-qdrant` (poll REST healthz until healthy or 60s timeout, then exit accordingly).

### 7.9 `.gitignore` additions (Phase 1)

```
bin/
vendor/onnx/
qdrant_data/
```

(Model assets live in `~/.cache`, never in the repo.)

---

## 8. Implementation phases

Dependency graph: `P0 → P1 → {P2 ∥ P3}` → `P4` (needs P3) and `P5` (needs only P1) may proceed once their prerequisites are merged; `P6 → P7 → P8`. Phases marked with the same prerequisites can run as parallel subagents.

### Phase 0 — Environment bootstrap
**Goal:** a machine on which everything below can be built and tested.
- Install latest stable Go (≥1.23) per §4; persist PATH change in `~/.bashrc`.
- Confirm Docker Compose works: `docker compose up -d` with the Phase 1 compose file is *not* yet possible — instead just verify daemon + compose CLI health (`docker info`, `docker compose version`).
- Run `scripts/download_model.sh` (create it now; it has no build dependencies) into the default model dir. Verify files exist, are non-empty, and `model.onnx` ≈ 130 MB.
- Check current upstream state of `mark3labs/mcp-go`, `qdrant/go-client`, `yalue/onnxruntime_go` (latest tags, recent commits, known issues) and record the chosen versions in a short note at the top of this file's Phase 1 commit message body — not by editing this plan silently.
**Acceptance:** `go version` ≥ 1.23; model files on disk with sane sizes; dependency versions recorded.

### Phase 1 — Scaffold, contracts, infrastructure
**Goal:** compilable skeleton + pinned deps + running Qdrant.
- Create repo layout from §5 (packages may be empty stubs that compile). `go mod init local-rag-mcp`; add the three dependencies at confirmed versions; extend `.gitignore` (§7.9); write `Makefile`, `docker-compose.yml`, `scripts/download_model.sh`.
- Write `internal/storage/engine.go` exactly per §3.1 and `internal/config/config.go` per §6 (env parsing, defaults, flag helpers).
- Add `testfixtures/mini-vault/` with the three fixture files from §5 (each must contain its unique marker phrase; make `notes/alpha.md` long enough — ≥ 20 paragraphs / > 3 KB — to produce multiple chunks at default settings).
**Acceptance:** `go build ./...` and `go vet ./...` clean; `make up && make wait-qdrant` succeeds (Qdrant healthy, UI reachable on :6333); `gofmt -l .` empty.

### Phase 2 — Chunker (parallel-eligible with P3)
**Goal:** §7.2 implemented and proven by tests. Pure stdlib; zero new deps.
**Acceptance:** table-driven unit tests covering every property listed in §7.2 all pass via plain `go test ./internal/chunker`; include an exact-overlap-length test (assert the shared prefix/suffix is exactly 300 chars at defaults) and a hard-cut test for a 5 KB single-paragraph block.

### Phase 3 — Tokenizer (parallel-eligible with P2)
**Goal:** §7.1 implemented against the real `vocab.txt`.
**Acceptance:** unit tests pass without model assets; tagged golden-vector tests (real vocab, downloaded in P0) assert exact `input_ids` for ≥ 5 representative strings (plain word; unicode + mixed case; long text truncating past 512 tokens with both sentinels intact; unknown subword → `[UNK]`; punctuation-splitting cases). Document any deviation from HF `tokenizer.json` behavior found during cross-checking in the commit message.

### Phase 4 — ONNX embedder
**Goal:** §7.3 implemented, CPU-only, behind `//go:build onnx` for tests so default `go test ./...` stays Docker/ONNX-free.
- Makefile owns CGO wiring (`make deps`, flags in `build`); no environment hacks in code or docs beyond the Makefile.
**Acceptance:** `make build` produces `bin/localrag`; a tagged smoke test asserts: output dim == 384; same input → identical vector (determinism, tolerance 1e-6); cosine(similar pair) > cosine(dissimilar pair) for a fixed sentence triple; `EmbedQuery` result differs from the no-instruction embedding. Plain `go test ./...` still green without Docker or ONNX lib present.

### Phase 5 — Qdrant storage engine (parallel-eligible with P4, needs only P1)
**Goal:** §7.4 implemented + `internal/storage/fake` in-memory engine.
**Acceptance:** integration tests (build tag, compose up): EnsureCollection idempotency; Insert→Search round-trip ranks the right doc first for an embedded-probe vector (use fixed vectors — no ONNX needed here); DeleteFile removes exactly that file's points; GetChunk returns byte-identical content and `ErrChunkNotFound` for unknown pairs; deterministic-ID property asserted directly. Plain `go test ./...` green via fake-engine tests only.

### Phase 6 — Indexer + CLI index/search
**Goal:** §7.5 + the `index` and `search` subcommands of §7.7 wired end-to-end (CLI search uses embedder directly against Qdrant).
**Acceptance:** on a live stack: `bin/localrag index testfixtures/mini-vault --dry-run` prints per-file chunk counts with zero model/Qdrant writes; then full run indexes all three fixture files (stderr lines + summary); re-running is idempotent (point count stable — verify via Qdrant REST API or CLI search results stability); `bin/localrag search "the quick brown fox" --limit 3` returns the alpha.md chunk ranked first with a plausible score; extension filtering and oversize-skip behavior demonstrated against a temp fixture.

### Phase 7 — MCP server + protocol E2E
**Goal:** §7.6 + `serve` subcommand; both tools live over stdio.
- Add an integration test that spawns `bin/localrag serve`, performs the JSON-RPC handshake (`initialize` → notification), asserts `tools/list` exposes exactly the two tools with correct input schemas, calls `search_knowledge` for a fixture marker phrase and asserts the right filepath/chunk_id come back, then calls `read_document_chunk` with those coordinates and asserts byte-identical content to the fixture file's chunk; also assert one malformed call returns a tool error without killing the server (subsequent call succeeds).
**Acceptance:** all of the above passes under `-tags integration`; stdout purity verified implicitly by the harness parsing every line as JSON-RPC.

### Phase 8 — Docs, polish, final gate
- README: what it is, prerequisites, setup (`make deps model up`), usage for all three subcommands, an MCP client config snippet (e.g., Cline/Bionic style: `{"mcpServers": {"local-rag": {"command": "<abs path>/bin/localrag", "args": ["serve"]}}}`), troubleshooting (model missing, Qdrant down, CGO link errors).
- Final gate checklist (§9) run from a **clean state**: stop compose, delete `qdrant_data/`, fresh `make deps model up build`, index fixture, full E2E. Commit and tag `v0.1.0`.

---

## 9. Definition of done (whole project)

All must hold simultaneously:

1. Clean checkout + Phase 0 prerequisites → `make deps && make model && make up && make wait-qdrant && make build` succeeds with zero manual steps.
2. `go test ./...` green **without** Docker, model files, or CGO libs; `make test-integration` green with the stack up.
3. `bin/localrag index <dir>` on a real mixed directory (notes + code) then `search_knowledge` over MCP returns relevant snippets; `read_document_chunk` round-trips exact text for every returned coordinate.
4. Re-indexing is idempotent and per-file replace leaves no stale chunks (delete a paragraph from a fixture file, re-index, confirm the old chunk's coordinates 404).
5. Stdout of `serve` contains only JSON-RPC frames for the entire session.
6. No model bytes or Qdrant data committed to git.

---

## 10. Pitfalls & guardrails (read before coding any phase)

1. **Stdout is sacred** in serve mode — one stray log line kills the MCP client (§7.6). Route every logger through a stderr-only writer from Phase 1 onward; add it to code review focus for P7.
2. **BGE asymmetry:** query instruction prefix on *queries only*; mean-pooling + L2 normalization always. Getting either wrong compiles fine and just produces bad retrieval — the similarity-ordering smoke test (§8-P4) is the guardrail.
3. **Deterministic point IDs** are what make upserts idempotent and `GetChunk` O(1). Never use random UUIDs; never change the ID derivation formula without a migration story.
4. **Stale chunks:** re-indexing without per-file delete leaves ghosts that search will happily return. The indexer's DeleteFile→Insert order is mandatory, not an optimization.
5. **CGO friction** (ONNX C lib) is expected: pin the ONNX Runtime version in the Makefile, keep `vendor/onnx/` gitignored, and never let CGO flags leak into docs as "set these env vars" — they belong to `make build`.
6. **Verify-before-pin:** check current releases of all three Go dependencies at Phase 0; APIs (especially mcp-go's server/tool API and qdrant client's search method) have shifted across versions. The contracts in §3 are what must hold, not any specific upstream call shape.
7. **Don't gold-plate v1:** no watcher, no reranker, no HTTP transport, no payload indexes — all deliberately out of scope (§1). If a phase discovers a real blocker (e.g., the ONNX export's input names differ), document it in the commit message and adapt implementation, not contracts.
8. **Chunker is stdlib-only** by design — keep it that way so P2/P3 subagents never touch `go.mod` together with other phases' deps.

## 11. Phase 0 Dependency Research (Oct 14, 2026)

### 11.1 Go Installation
- ✅ **Installed**: Go 1.24.0 to `~/sdk` (PATH: `$HOME/sdk/bin`)
- Meets requirement: >= 1.23

### 11.2 Docker & Compose Verified
- ✅ Docker Engine v29.8.2 running
- ✅ Docker Compose v5.6.0
- ✅ Daemon operational with GPU support detected

### 11.3 BGE Model Downloaded
- ✅ Location: `~/.cache/universal-local-rag/models/bge-small-en-v1.5/`
- ✅ Files: model.onnx (127MB), vocab.txt (695K), tokenizer.json (227K)

### 11.4 Go Dependencies Status

| Package | Latest Version | Stars/Forks | Known Issues / Notes |
|---------|---------------|-------------|---------------------|
| `github.com/mark3labs/mcp-go` | v0.65.x+ (main branch: 658 commits) | 9.2k stars / 904 forks | - Active development<br>- MIT license<br>- No major breaking changes noted in README |
| `github.com/qdrant/go-client` | v1.x+ (master branch: 170 commits) | 348 stars / 24 forks | - Uses gRPC internally<br>- Apache-2.0 license<br>- Well-maintained for vector search integration |
| `github.com/yalue/onnxruntime_go` | v1.12.x+ (master branch: 131 commits) | 724 stars / 91 forks | ⚠️ **Training API deprecated** as of onnxruntime 1.20<br>- Prefer `AdvancedSession` over typed `Session[T]`<br>- CUDA support requires separate shared library path |

### Phase 0 Completion Checklist
- [x] Go >= 1.23 installed and in PATH
- [x] Docker & Compose verified working
- [x] scripts/download_model.sh created (location: `/home/dogus/data/programming/pet-projects/universal-local-rag/scripts/download_model.sh`)
- [x] BGE model files downloaded (~127MB)
- [x] Dependency versions documented for Phase 1 commit messages

