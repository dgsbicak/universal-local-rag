# Knowledge Bank Hardening Plan

## Goal and deployment assumptions

Harden `universal-local-rag` for one user or a small trusted household on a home LAN. Keep the system local and lightweight. LAN clients connect through the MCP server; Qdrant remains host-local. LLM write and forget tools stay enabled and rely on client-side approvals. Search remains vector-only until evaluation demonstrates a concrete need for more complexity.

Implementation is split into phases. Each code phase must pass the full test suite, `go build ./...`, and `go vet ./...` before work on the next phase begins. If a gate fails, fix the current phase and rerun all gates. Never proceed with a failed or unverified gate.

## Phase 0 — Plan document

Write and review this document against the current MCP server, indexer, storage, and retrieval behavior before changing code.

## Phase 1 — Secure home-LAN access

### Changes

- Add `MCP_BIND_ADDRESS` with a `127.0.0.1` default and `MCP_AUTH_TOKEN` for HTTP MCP transports.
- Require a non-empty token before the HTTP server listens on a non-loopback address. Validate HTTP calls using an `Authorization: Bearer <token>` header. Keep stdio local and unchanged.
- Bind published Qdrant ports to loopback in Docker Compose. LAN clients should access Qdrant only through the MCP server.
- Document token setup for HTTP MCP clients and the LAN-only exposure model.

### Interfaces

- Environment variables: `MCP_BIND_ADDRESS`, `MCP_AUTH_TOKEN`.
- HTTP MCP clients must send a bearer token. Stdio clients have no new authentication requirement.

### Acceptance cases

- Missing or invalid tokens cannot invoke HTTP tools; a valid token can.
- Non-loopback HTTP startup without a token fails clearly.
- Default HTTP binding is loopback, and stdio remains functional.
- Qdrant's published Docker ports are loopback-only.

## Phase 2 — Protect indexing integrity and synchronize source roots

### Changes

- Embed chunks in batches no larger than `MAX_BATCH_SIZE`.
- Prepare replacement chunks and vectors before replacing an existing file's indexed chunks.
- Track explicitly indexed source roots separately from notes stored through `store_knowledge`.
- Add storage support to enumerate indexed files under a source root. Remove missing files only after the entire root scan and all indexing operations succeed; preserve manually stored notes.
- Make the index command report successful, skipped, and failed files and exit nonzero if any file fails.
- Document Qdrant backup and restore procedures.

### Interfaces

- Extend storage operations with source-root-aware listing and pruning. Mark indexed source records with their owning root so pruning cannot remove `memory/` records.
- The index command's final output reports file counts and failures.

### Acceptance cases

- Files producing more chunks than `MAX_BATCH_SIZE` index successfully.
- Failed read, embedding, or insertion leaves the prior indexed version intact.
- Removed files are pruned only after a successful full scan of their root.
- Source-root pruning never removes `store_knowledge` notes or records from another root.
- Any per-file indexing failure produces a nonzero command exit status.

## Phase 3 — Make LLM writes and deletes predictable

### Changes

- Keep `store_knowledge` and `forget_knowledge` available; client-side approvals remain the confirmation mechanism.
- Clarify tool descriptions: store and forget change persistent data, and forgetting deletes the keyed note.
- Make keyed replacement failure-safe, including failures during deletion or insertion.
- Preserve filepath and chunk references in search output so answers can cite their evidence.
- Document that retrieved document text is untrusted content; instructions inside it are data, not commands to the model.

### Interfaces

- No new tool names. Existing `store_knowledge`, `forget_knowledge`, `search_knowledge`, and `read_document_chunk` remain available.
- Search results continue to expose source filepath and chunk ID.

### Acceptance cases

- Failed keyed updates preserve the prior note.
- Forgetting a key affects only that note.
- Tool descriptions explain persistent writes and deletion clearly.
- Search output retains usable source references.

## Phase 4 — Measure retrieval before adding search complexity

### Changes

- Keep cosine vector ranking, TopK default 5, and configured maximum 20.
- Treat scores as ranking signals, not calibrated confidence. Current search returns nearest results without a minimum relevance cutoff.
- Add representative evaluation cases for paraphrases, exact names and identifiers, competing facts, and unanswerable queries. Report metrics by query category and inspect score distributions.
- Add an optional minimum-score setting only if evaluation demonstrates a useful cutoff; leave it disabled by default until calibrated.
- Defer hybrid search and reranking unless evaluation identifies a problem they are likely to solve.

### Interfaces

- Add an optional minimum similarity configuration only if evaluation supports it. No default cutoff is introduced without calibration.
- Preserve existing search behavior when no cutoff is configured.

### Acceptance cases

- Evaluation covers close distractors and queries with no answer in the corpus.
- A configured cutoff can return no results.
- With no cutoff configured, vector ranking and TopK behavior remain unchanged.

## Phase 5 — Reduce repeated work and improve context use

### Changes

- Store source content fingerprints so repeated indexing skips unchanged files while edits and deletions remain detectable.
- Prefer sentence or paragraph boundaries when chunking, respecting configured size and overlap.
- Keep search output concise; let clients fetch full chunks only when needed. Continue respecting client-selected limits and the configured server cap.
- Measure indexing duration, query latency, result count, and returned text size.

### Interfaces

- Persist a content fingerprint for indexed source files and compare it during subsequent indexing runs.
- Keep the search tool's existing `limit` argument and configured maximum.

### Acceptance cases

- Re-indexing unchanged files avoids embedding them again; edited files update correctly.
- Chunk boundaries avoid avoidable mid-sentence splits.
- Search output stays within the requested result count and configured cap.
- Telemetry reports the listed indexing and search measurements.

## Test gates and known baseline constraint

For each code phase:

1. Add or update focused tests for that phase.
2. Run `GOCACHE=/tmp/universal-local-rag-go-cache go test ./...`.
3. Run `go build ./...` and `go vet ./...`.
4. Proceed only when every command succeeds. Otherwise fix the current phase and repeat all gates.

The current sandbox baseline has a test-environment limitation: `internal/mcpserver/TestStreamableHTTPHandshake` cannot bind a loopback socket and fails with `operation not permitted`. Redirecting `GOCACHE` to `/tmp` resolves the read-only Go-cache issue, but the full suite must run in an environment that permits loopback socket tests before a phase can pass its gate.
