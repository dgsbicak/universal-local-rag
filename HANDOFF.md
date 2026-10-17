# Handoff — universal-local-rag

**Audience:** AI coding agents (or humans) taking over work on this repo.
**Companion file:** `FIX_CHECKLIST.md` — the prioritized, acceptance-tested work list. Do the checklist items in order.
**Last full review:** 2026-10-17 (branch `bionic/phase-3-tokenizer`). Every bug in §5 was **reproduced by execution**, not just code reading.

---

## 1. What this project is

A single Go binary `local-rag-mcp` that:

1. `index <dir>` — walks a directory, chunks text, embeds with `bge-small-en-v1.5` (ONNX, CPU), stores vectors + payloads in a local Qdrant container.
2. `serve` — runs an MCP server over stdio with exactly two tools:
   - `search_knowledge(query, limit?)` → compact top-k snippets (~200 chars)
   - `read_document_chunk(filepath, chunk_id)` → exact full chunk content

Full design + frozen contracts: `PLAN.md` (§3 contracts, §10 pitfalls are normative). The two-tool design deliberately prevents LLMs from pulling whole files into context.

**Working tree state:** clean, on branch `bionic/phase-3-tokenizer`. The pipeline is "implemented" per the last commit, but **the repo does not compile** and **the end-to-end search/read path does not work** (details in §5).

## 2. Repo layout

```
cmd/localrag/main.go            # CLI entry: serve | index
internal/config/                # env-based config (LoadFromEnv)
internal/chunker/               # rune-based chunking, stdlib only
internal/tokenizer/             # BERT WordPiece tokenizer (vocab.txt)
internal/embedder/              # ONNX embedder (mean-pool + L2 norm), CGO
internal/indexer/               # read → delete-old → chunk → embed → upsert
internal/storage/engine.go      # frozen Engine interface + record types
internal/storage/qdrant/        # real storage (gRPC go-client)
internal/storage/fake/          # test double — DOUBLY DEFINED, breaks build
internal/mcpserver/             # mcp-go stdio server, 2 tools
scripts/                        # download_model.sh, wait_qdrant.sh
testfixtures/mini-vault/        # 3 small files used for E2E checks
```

Architecture is small, clean, and well-factored. **No rewrite is needed** — the problems are integration bugs, environment wiring, dead config, and missing test coverage.

## 3. Environment (verified 2026-10-17)

| Item | Value |
|---|---|
| Go | `go1.25.5` (auto-downloaded toolchain; `go.mod` says `go 1.25.5`) |
| Qdrant server (Docker) | `qdrant/qdrant:latest` works with the Go client. **`v1.7.0` (pinned in docker-compose.yml) does NOT.** |
| ONNX Runtime lib | `/usr/lib/x86_64-linux-gnu/libonnxruntime.so.1.23.2` (no unversioned `libonnxruntime.so` symlink on this machine) |
| Model | `~/.cache/universal-local-rag/models/bge-small-en-v1.5/` (contains `model.onnx`, `vocab.txt`, `tokenizer.json`) |
| Docker | available, compose v5.x |

### Build/run recipe that actually works (workarounds for §5 bugs included)

```bash
# 1. Provide an ONNX library the loader can find (workaround for bug #7)
mkdir -p /tmp/ortlib
ln -sf /usr/lib/x86_64-linux-gnu/libonnxruntime.so.1.23.2 /tmp/ortlib/libonnxruntime.so   # for -lonnxruntime
ln -sf /usr/lib/x86_64-linux-gnu/libonnxruntime.so.1.23.2 /tmp/ortlib/onnxruntime.so      # for runtime dlopen

# 2. Build (Makefile is missing the CGO flags — bug #7)
CGO_LDFLAGS="-L/tmp/ortlib -lonnxruntime" go build -o bin/local-rag-mcp ./cmd/localrag/

# 3. Start a compatible Qdrant (6334 = gRPC, 6333 = REST)
docker run -d --name qdrant -p 6334:6334 -p 16333:6333 qdrant/qdrant:latest
sleep 8

# 4. Index (MODEL_PATH default is wrong — bug #8; QDRANT_PORT default is wrong — bug #4)
MODEL_PATH="$HOME/.cache/universal-local-rag/models/bge-small-en-v1.5" \
QDRANT_PORT=6334 LD_LIBRARY_PATH=/tmp/ortlib \
./bin/local-rag-mcp index testfixtures/mini-vault

# 5. Exercise the MCP server over stdio (replace <ABS_PATH...> with the path search returns)
( printf '%s\n' \
  '{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2024-11-05","capabilities":{},"clientInfo":{"name":"t","version":"0"}}}' \
  '{"jsonrpc":"2.0","method":"notifications/initialized"}' \
  '{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"search_knowledge","arguments":{"query":"what does the tool script do","limit":3}}}' \
  '{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"read_document_chunk","arguments":{"filepath":"<ABS_PATH...>","chunk_id":0}}}'; sleep 8 ) \
| MODEL_PATH="$HOME/.cache/universal-local-rag/models/bge-small-en-v1.5" QDRANT_PORT=6334 LD_LIBRARY_PATH=/tmp/ortlib \
  ./bin/local-rag-mcp serve 2>/dev/null
```

## 4. What WORKS (verified)

- Tokenizer unit tests pass; WordPiece logic is correct for ASCII.
- ONNX session creation, embedding, mean-pooling + L2 normalization are correct (384-dim, unit-norm verified).
- BGE query-instruction asymmetry is implemented (prefix on queries only).
- Indexing writes correct vectors + payloads (verified via Qdrant REST `scroll`): `filepath`, `chunk_id`, `snippet`, `content` all stored; deterministic FNV-64a point IDs verified against a Python reimplementation.
- Vector search **ranks correctly** (cosine scores returned; relevant fixture matched a relevant query).
- Re-indexing the same file is idempotent (no duplicate points — deterministic IDs).
- MCP server speaks valid JSON-RPC over stdio and registers both tools; stdout contains only JSON-RPC frames (sacred-stdout rule holds in `serve` mode).
## 5. CONFIRMED BUGS (reproduced; fixes in FIX_CHECKLIST.md)

| # | Sev | Bug | Evidence |
|---|---|---|---|
| 1 | P0 | **Repo doesn't compile.** `internal/storage/fake/fake.go` and `fake/engine.go` both declare `FakeEngine`, `NewFakeEngine`, and all 7 methods. `go build ./...` and `go test ./...` fail. | `FakeEngine redeclared in this block` |
| 2 | P0 | **Search results have empty `Filepath`/`Snippet`/`ChunkID`.** `QueryPoints` never sets `WithPayload`; Qdrant's `query_points` defaults to no-payload. | E2E: search returned `File:  (Chunk 0) Snippet: ` with only scores |
| 3 | P0 | **`read_document_chunk` always fails.** `GetPoints` never sets `WithPayload`; go-client returns the point with an **empty payload map** → code returns `ErrChunkNotFound`. | Direct client test: `Get` → `len(res)=1, keys: 0` for a point whose payload is confirmed present via REST |
| 4 | P0 | **Wrong default Qdrant port.** `qdrant/go-client` is gRPC (port **6334**); `QDRANT_PORT` defaults to **6333** (REST-only); docker-compose exposes only 6333. | `connection error ... looked like an HTTP/1.1 header`; works immediately on 6334 |
| 5 | P0 | **Stale chunks are never deleted.** `DeleteFile` filters on key `"payload.filepath"`; Qdrant treats that as a *nested* field path and matches nothing, so delete silently no-ops. Shrink a file 3 chunks → 1, re-index: count stays **3** (ghosts remain searchable). | REST delete with key `filepath` removed all 3 points; the app's key removed 0 |
| 6 | P1 | **Pinned Qdrant image too old.** `qdrant/qdrant:v1.7.0` vs `go-client v1.19.4` → `Unimplemented` + client/server compatibility warning. | `CollectionExists() failed: rpc error: code = Unimplemented` |
| 7 | P1 | **ONNX lib not found at runtime.** Code never calls `ort.SetSharedLibraryPath`; the loader `dlopen`s literal `"onnxruntime.so"`, which doesn't exist on this machine (only `libonnxruntime.so.1.23.2`). Makefile has no CGO flags (PLAN §10.5 says they belong in `make build`). | `Error loading ONNX shared library "onnxruntime.so"`; works when `SetSharedLibraryPath` is called or the file is symlinked |
| 8 | P1 | **Wrong `MODEL_PATH` default.** Config defaults to `./models/all-MiniLM-L6-v2.onnx`; the real model is the bge-small-en-v1.5 ONNX export in `~/.cache/universal-local-rag/models/bge-small-en-v1.5/`. `download_model.sh` downloads a *different* model (all-MiniLM-L6-v2) via a Python/torch pipeline that produces neither the expected files nor the right architecture. | Both default paths miss the expected layout; PLAN §11.3 documents the real location |
| 9 | P2 | **docker-compose healthcheck hits `/health`** (404) instead of Qdrant's `/healthz` — container is never "healthy". | `curl /health` → 404; `/healthz` → "healthz check passed" |
| 10 | P2 | **`wait_qdrant.sh` always succeeds.** `$${http_code}` expands to `$<value>`, so `[ "$0" != "0" ]` is true even when curl fails. | Expansion of `$${http_code}` in bash |
| 11 | P2 | **Contract violation: absolute paths stored.** Frozen contract + tool docs say `filepath` is *relative to index root*; `indexer.IndexFile` stores `filepath.Abs(path)`. | Stored payload contains `/home/dogus/...` |
| 12 | P2 | **BGE instruction missing trailing space.** `QueryInstruction + query` → `"...passages:What is RAG?"`; official prefix ends with a space. PLAN §10.2 specifically warns about this. | `embedder.go` (`QueryInstruction + query`) |
| 13 | P2 | **Tokenizer is byte-based.** `wordPiece` slices bytes (`curr[:i]`, `len(word) > 20`) — multi-byte runes can yield invalid sub-slices → wrong IDs for non-ASCII text. Regex also differs from reference BERT (`.` treated as a word char; BERT splits on it). No NFC normalization. | `tokenizer.go` (`wordPiece`, split regex) |
| 14 | P2 | **Dead config.** Unused: `DatabaseName` (collection hardcoded `"embeddings"`), `ModelDimensions` (384 hardcoded in 2 places), `MinTokensPerChunk` (chunker hardcodes `minTokens: 64`, never used), `ServerPort`, `Timeout`, `DatabasePath`. Struct `env:`/`envDefault:` tags are decorative (no envconfig lib). Also dead: `embedBatched(..., addInstruction)` param, `onnxInitialized` var. | Code inspection |
| 15 | P2 | **Tests are broken/weak.** `go test ./...` fails (bug 1). `embedder_test.go` + `print_golden_test.go` hardcode `/home/dogus/...` paths (violates project rules) and can't run without the CGO/env workarounds. No tests for chunker, indexer, mcpserver, config, or either storage engine. `make test-integration` is a stub that just echoes. | `go test ./...` output |
| 16 | P3 | **Hygiene.** `docker-compose.yml` has obsolete `version:` key; `make test-integration` is a stub; no `serve` target; commit `6310c7c` spans multiple phases with a non-conforming message (PLAN §0 requires `Phase N: ...` per phase). | `docker compose` warning; `git log` |


## 6. Conventions to follow (from PLAN.md and project rules)

- **Frozen contracts:** `storage.Engine` interface and payload shapes (PLAN.md §3). If a fix changes a contract, update PLAN.md §3 first with an explanation.
- **Stdout is sacred in `serve` mode** — JSON-RPC only. All logging must go to stderr (`log` package default is fine; avoid `fmt.Printf` in serve paths).
- **Deterministic point IDs** — `FNV-64a("filepath:chunkID")`. Never switch to random UUIDs; any formula change needs a migration note.
- **Delete-then-insert order** in the indexer is mandatory (not an optimization) — but note bug #5 means the delete currently does nothing.
- **Never hardcode machine-specific paths** in source or tests. Tests needing the model should locate it via env var (e.g. `MODEL_PATH`) and `t.Skip` when absent.
- **Chunker stays stdlib-only.**
- **File size rule:** keep files under ~1000 lines; current files are all small — preserve that.
- Git: one branch per phase, `Phase N: <summary>` commit messages (bug #16 documents the deviation already in history).

## 7. Suggested order of attack

See `FIX_CHECKLIST.md`. In one line: **P0 first** (fake.go duplicate → `WithPayload` × 2 → port/compose → DeleteFile key), because only after those does the system actually function; then P1 environment wiring; then P2 contract/quality; then tests (tests written before P0/P1 fixes would encode the broken behavior).

### Final verification recipe (must all pass before declaring done)

1. `go build ./...` and `go vet ./...` are clean.
2. `go test ./...` passes (integration tests may skip when model/Qdrant absent).
3. Fresh Qdrant container → `index testfixtures/mini-vault` → point count via REST matches expected chunk count; re-index → same count (idempotent).
4. Shrink a fixture file, re-index → point count drops (proves `DeleteFile` works).
5. `serve` over stdio: `search_knowledge` returns non-empty `Filepath` + `Snippet` with sane ordering; `read_document_chunk` with the returned filepath + chunk_id returns the exact stored content; a bogus chunk_id returns a clean "not found" error result.
6. `serve` stdout for a full session contains only JSON-RPC frames.

