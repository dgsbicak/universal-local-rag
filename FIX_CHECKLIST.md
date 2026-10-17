# Fix Checklist — universal-local-rag

Work items in order. Each item: **what** to change, **where**, **why**, and **how to verify**. Bug numbers refer to `HANDOFF.md` §5. Read `HANDOFF.md` first — it has the environment table and the working build/run recipe.

Rules for every agent picking up this list:
- One branch per work item (or per P0/P1/P2 batch), `Phase N: <summary>` commit messages.
- Never hardcode machine-specific paths in source or tests.
- Keep the `storage.Engine` contract intact (or update PLAN.md §3 first with an explanation).
- Verify before checking a box. A checkbox without its verification run is not done.

---

## P0 — The system does not function until these are fixed

### [ ] 0.1 Delete the duplicate fake engine (bug #1)

- **Where:** `internal/storage/fake/`
- **Do:** Delete `fake/fake.go` entirely. Keep `fake/engine.go` (it has the `files` set, RWMutex, and a non-trivial `Search`; `fake.go`'s `Search` just returns `ErrChunkNotFound` and its `DeleteFile` prefix-matches on the string key, which is subtly wrong for paths containing `:`).
- **Why:** Both files declare `FakeEngine` + all methods in the same package → the whole module fails to compile, so `go build ./...`, `go vet ./...`, and `go test ./...` all fail.
- **Verify:** `go build ./...` and `go vet ./...` exit 0 with no output. `go test ./...` runs (the embedder integration test may still fail — that's bug #7's territory, fixed in P1).

### [ ] 0.2 Request payloads in `Search` (bug #2)

- **Where:** `internal/storage/qdrant/engine.go` → `Search`
- **Do:** Add `WithPayload: qdrant.NewWithPayload(true)` to the `QueryPoints` request.
- **Why:** Qdrant's `query_points` defaults to `with_payload=false`, so scored points come back with `Payload == nil` and the MCP `search_knowledge` result shows `File: (Chunk 0) Snippet: ` with only scores. Reproduced in E2E.
- **Verify:** E2E stdio search (HANDOFF.md §3 recipe) returns non-empty `Filepath` and `Snippet` for a query about a fixture.

### [ ] 0.3 Request payload in `GetChunk` (bug #3)

- **Where:** `internal/storage/qdrant/engine.go` → `GetChunk`
- **Do:** Add `WithPayload: qdrant.NewWithPayload(true)` to the `GetPoints` request.
- **Why:** The go-client returns the point but with an **empty payload map** when the selector is unset (verified: `Get` → `len(res)=1, keys: 0`), so the `content` lookup fails and the tool always answers "chunk not found" even for existing chunks.
- **Verify:** E2E: `read_document_chunk` with a real (filepath, chunk_id) pair returns the exact stored content; a bogus pair still returns the "chunk not found" error result (i.e. you didn't just mask the not-found path).

### [ ] 0.4 Fix the Qdrant port + compose exposure (bug #4)

- **Where:** `internal/config/config.go` (`QdrantPort` default), `docker-compose.yml`
- **Do:** Change the `QDRANT_PORT` default from `6333` to `6334`. In docker-compose, add `"6334:6334"` to `ports` (keep 6333 for REST debugging).
- **Why:** `qdrant/go-client` speaks gRPC, which Qdrant serves on 6334; 6333 is REST/HTTP, so the client fails with `frame header looked like an HTTP/1.1 header`. Verified: the same binary fails on 6333 and connects fine on 6334.
- **Verify:** `make up`, then `index testfixtures/mini-vault` with **no** `QDRANT_PORT` override succeeds.

### [ ] 0.5 Bump the Qdrant image (bug #6)

- **Where:** `docker-compose.yml`
- **Do:** Replace `qdrant/qdrant:v1.7.0` with a version compatible with `go-client v1.19.4`. Pin a specific recent tag (e.g. `qdrant/qdrant:v1.13.0` or newer — check which tag exists and matches the client's major version; do **not** use `:latest` in the committed compose file).
- **Why:** Against v1.7.0 the client gets `rpc error: code = Unimplemented` from `CollectionExists` and logs a client/server incompatibility warning. Verified.
- **Verify:** `make up && make wait-qdrant` (after 1.3) → `index` succeeds with no compatibility warning on stderr.

### [ ] 0.6 Fix `DeleteFile` filter key (bug #5)

- **Where:** `internal/storage/qdrant/engine.go` → `DeleteFile`
- **Do:** Change `qdrant.NewMatchKeyword("payload.filepath", filepath)` to `qdrant.NewMatchKeyword("filepath", filepath)`.
- **Why:** Qdrant filter keys are payload field names; `"payload.filepath"` is interpreted as a *nested* path and matches nothing, so the mandated delete-before-insert is a silent no-op. Reproduced: shrank a file from 3 chunks to 1 and re-indexed — point count stayed 3 (ghost chunks remain searchable). A REST delete with key `filepath` removed all points, confirming the key is the whole problem.
- **Verify:** The shrink/re-index scenario above: index a file that chunks into ≥2 pieces, truncate it to 1 chunk, re-index, and confirm via `POST /collections/embeddings/points/count` (REST, port 16333 in the recipe) that the count drops to the new chunk count.

---

## P1 — Environment & startup: the binary must work without manual workarounds

### [ ] 1.1 ONNX runtime library resolution (bug #7)

- **Where:** `internal/embedder/embedder.go` (before `NewEnvironment` in `New`), `Makefile`
- **Do:**
  1. Call `ort.SetSharedLibraryPath(lib)` before `ort.NewEnvironment(nil)` in `embedder.New`.
  2. Resolution order for `lib`:
     - explicit env var (name it, e.g. `ORT_LIBRARY_PATH` or `ONNXRUNTIME_LIB`) if set (must exist, else error);
     - else auto-discovery: search `/usr/lib/x86_64-linux-gnu`, `/usr/local/lib`, `/usr/lib`, and the directories of `LD_LIBRARY_PATH` for `libonnxruntime.so` first, then `libonnxruntime.so.*` (versioned), and pick the highest version found;
     - else a clear error: "ONNX runtime shared library not found — install it or set ORT_LIBRARY_PATH".
  3. Makefile `build`: add the CGO flags per PLAN §10.5, e.g. `CGO_CFLAGS=-I$(ORT_INC) CGO_LDFLAGS=-L$(ORT_LIB) -lonnxruntime` with `ORT_INC`/`ORT_LIB` variables overridable by env (defaults to the system dirs on this machine).
- **Why:** `onnxruntime_go` dlopens a literal `onnxruntime.so` when no path is set; this machine only has `libonnxruntime.so.1.23.2`, so the embedder fails at startup with "Platform-specific initialization failed" (reproduced). `SetSharedLibraryPath` was verified to fix it.
- **Verify:** With a freshly built binary and a clean env (no `LD_LIBRARY_PATH`, no symlinks), `index` succeeds on this machine using auto-discovery; setting `ORT_LIBRARY_PATH=/nonexistent` fails with the clear message.

### [ ] 1.2 Fix `MODEL_PATH` default + model download script (bug #8)

- **Where:** `internal/config/config.go` (`ModelPath` default), `scripts/download_model.sh`
- **Do:**
  1. Default `MODEL_PATH` to `$HOME/.cache/universal-local-rag/models/bge-small-en-v1.5` (resolve `$HOME` at config load; the model is a directory containing `model.onnx` + `vocab.txt` + `tokenizer.json`, not a bare `.onnx` file).
  2. Rewrite `download_model.sh` to actually produce that layout for bge-small-en-v1.5: download `model.onnx`, `vocab.txt`, `tokenizer.json` (e.g. from the HF mirror of the ONNX export used in PLAN §11.3) — or at minimum, make the script's output match what the code expects and say so in the header comment. Keep it stdlib-bash + curl.
- **Why:** The current default points at `./models/all-MiniLM-L6-v2.onnx` (a different model, wrong layout), and the script downloads all-MiniLM-L6-v2 via a Python/torch pipeline whose output doesn't match any code expectation. Both were verified missing/inconsistent.
- **Verify:** `index` succeeds with no `MODEL_PATH` override on this machine. `bash -n scripts/download_model.sh` passes; script header documents source URLs and expected output files.

### [ ] 1.3 Fix compose healthcheck + wait script (bugs #9, #10)

- **Where:** `docker-compose.yml` (`healthcheck.test`), `scripts/wait_qdrant.sh`
- **Do:**
  1. Healthcheck: `["CMD", "curl", "-f", "http://localhost:6333/healthz"]` (Qdrant's real endpoint; `/health` 404s — verified).
  2. wait_qdrant: use a real variable — `code=$(curl -s -o /dev/null -w '%{http_code}' ...)` and compare `[ "$code" = "200" ]` (or use the compose health status). The current `$${http_code}` expands to `$<value>` so the check always passes (verified by expansion).
- **Verify:** `make wait-qdrant` exits non-zero (fast) when no Qdrant is running; exits 0 within ~30s after `make up`.

### [ ] 1.4 Resolve the relative-path contract (bug #11) — **decision required**

- **Where:** `internal/indexer/indexer.go` (`filepath.Abs`), or `internal/mcpserver/server.go` (`ReadChunk` resolution)
- **Options (pick one, note it in the commit message):**
  - **A (matches frozen contract):** store the path *relative to the index root*; `read_document_chunk` resolves it against the same root (server needs the root — pass it from `cmd/localrag` via config or a new `IndexRoot` config field).
  - **B (pragmatic):** keep absolute paths in storage and update the tool description + PLAN.md §3 to say absolute.
- **Why:** The contract (PLAN §3, tool docs) says relative; the code stores absolute. Either side must change. Option A is contract-conformant but adds root plumbing; B is a one-line doc change but locks the index to the machine it was built on (relocation = re-index).
- **Verify:** Whichever is chosen: search results + read_document_chunk round-trip works across `index` and `serve` invocations from a different CWD; the tool description text matches the stored form.



---

## P2 — Contract, correctness & quality

### [ ] 2.1 BGE instruction spacing (bug #12)

- **Where:** `internal/embedder/embedder.go` (embedBatched)
- **Do:** Make the constant `"...relevant passages: "` (trailing space) and use `QueryInstruction + query`; or `strings.TrimSpace` both sides and join with a space.
- **Why:** Produces `"passages:What is RAG?"` — the reference prefix ends with a space; PLAN §10.2 calls this out explicitly.
- **Verify:** Unit test asserting `embedInstruction("q")` starts with the exact official prefix string.

### [ ] 2.2 Make the tokenizer rune-correct (bug #13)

- **Where:** `internal/tokenizer/tokenizer.go`
- **Do:** Convert `wordPiece` to operate on `[]rune` (slice runes, compare `len(word)` in runes); update the split regex to reference-BERT semantics (`[^\\w\\s]` word chars — i.e. `.` is *not* a word char — and `\\p{L}`-style ranges, or port the reference regex); add NFC normalization of input before tokenizing.
- **Why:** Byte-slicing multi-byte text yields invalid sub-slices → wrong token IDs (quality regression for non-ASCII content, which the project explicitly supports per PLAN §4.2).
- **Verify:** Unit test: tokenizing a known non-ASCII string (e.g. `"café ünïcödé"` + CJK) matches a reference output (generate reference with HuggingFace `tokenizers` for `bge-small-en-v1.5` and pin it in a golden file). Existing ASCII goldens must still pass unchanged.

### [ ] 2.3 Remove or wire the dead config (bug #14)

- **Where:** `internal/config/config.go`, `internal/chunker`, `internal/storage/qdrant`, `internal/embedder`
- **Do:** Either wire each field (`DatabaseName` → collection name in engine, `ModelDimensions` → embedder/session, `MinTokensPerChunk` → chunker option, `ServerPort`/`Timeout` → serve) or delete it. Remove the decorative `env:`/`envDefault:` struct tags if no envconfig is used (keep them only if you adopt one). Remove the unused `addInstruction` parameter of `embedBatched` and the unused `onnxInitialized` var.
- **Verify:** `go build ./...` clean; every field in `Config` is referenced somewhere or gone; `go vet` clean.

### [ ] 2.4 Bound `limit` in search_knowledge (PLAN §11.2)

- **Where:** `internal/mcpserver/server.go` → `searchKnowledge`
- **Do:** Cap the requested limit (default 5, max 20) before calling `Search`.
- **Why:** PLAN §11.2 requires it; currently unbounded client input flows straight into the query.
- **Verify:** Unit test with a fake engine: limit 999 → engine receives 20; limit 0/negative → default 5.

### [ ] 2.5 Test coverage (bug #15)

- **Do:**
  1. `embedder_test.go`: drop hardcoded `/home/dogus/...`; locate model via `MODEL_PATH`/`BGE_MODEL_PATH` env; `t.Skip` when absent or ONNX lib unavailable.
  2. `print_golden_test.go`: same env-based path handling.
  3. Add unit tests (no external deps): `chunker` (boundaries, overlap, `ChunkID` continuity, snippet truncation, empty/too-small inputs), `mcpserver` (with `storage/fake.FakeEngine`: search mapping, read chunk found/not-found, limit capping after 2.4), `config` (env overrides + defaults after 1.2/1.4).
  4. Add a Qdrant integration test file (skips when Qdrant port unreachable): collection create, upsert+search **with payload asserted**, get-chunk payload asserted, `DeleteFile` actually removes (count drops), re-index idempotency.
  5. `Makefile`: make `test-integration` run `go test -tags integration ./...` (or `go test ./internal/storage/qdrant/ -run Integration`) instead of echoing.
- **Verify:** `go test ./...` green on a machine without Qdrant (integration parts skip); `make test-integration` green with Qdrant up.

---

## P3 — Hygiene

### [ ] 3.1 docker-compose: remove obsolete `version:` key (bug #16)

- **Verify:** `docker compose config` shows no warning.

### [ ] 3.2 Makefile: add `serve` target (runs the built binary on stdio) and keep `build` flags from 1.1 consistent.

### [ ] 3.3 Git discipline (bug #16)

- From now on: one branch per phase/work item, `Phase N: <summary>` commits. (The existing multi-phase commit `6310c7c` can't be cleanly rewritten without history surgery — leave it, but don't repeat the pattern.)

---

## Done gate

All boxes checked AND the full verification recipe in `HANDOFF.md` §7 passes end-to-end. Update `PLAN.md` for any contract/config changes made along the way (esp. §3 for item 1.4 and §11.2 for 2.4). Then propose merging the phase branch back.
