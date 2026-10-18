# Handoff — local-rag MCP server

Updated: 2026-10-18

## Status
✅ Main issue resolved and live-verified: Cline (`streamableHttp`) can connect to
`http://127.0.0.1:22113/mcp` — `initialize` and `tools/list` respond instantly with proper JSON-RPC.
A server instance was left running via nohup (log: /tmp/local-rag-mcp.log).

## Root cause (why Cline timed out)
- Cline's `streamableHttp` transport speaks the MCP **Streamable HTTP** spec (2025-03-26): it
  POSTs JSON-RPC to the configured URL and expects the response in the *same* HTTP response.
- The server had a **hand-rolled, broken legacy SSE transport** (2024-11-05 spec) on `/sse` + `/messages`:
  - `handleSSE` opened a `text/event-stream` that never answered anything (one malformed event, then a sleep loop) → Cline's `initialize` POST hung → 10s timeout. This was the reported "receives but doesn't answer" symptom.
  - Even as legacy SSE it was non-functional: no `event: endpoint` event, responses written into the POST body instead of the SSE stream, `initialize` returned a text blob instead of `serverInfo`/`capabilities`, `tools/list` was unhandled, and JSON-RPC `id` was parsed as string only (numeric ids would break).
- Conclusion: it was a server-side bug, not a Cline config issue (aside from the URL path, see below).

## Changes made (uncommitted working tree)
| File | Change |
|---|---|
| `internal/mcpserver/server.go` | Removed hand-rolled `handleSSE`/`handleMessages` (~110 lines). `Run("streamable-http"\|"http"\|"streamable")` → mcp-go built-in `server.NewStreamableHTTPServer(..., server.WithStateLess(true))` mounted at `/mcp`. `Run("sse")` → mcp-go built-in legacy `server.NewSSEServer` (`/sse` + `/message`). `Run(default)` → stdio, unchanged. |
| `cmd/localrag/main.go` | Usage text updated (transport options). |
| `internal/mcpserver/server_test.go` | Replaced broken `TestSSEProtocolNoRequestIDs` (called `Run()` with no args) with `TestStreamableHTTPHandshake`: real end-to-end `initialize` + `tools/list` over HTTP on a free port. **Passes.** |
| `internal/storage/fake/engine_delete_test.go` | Package renamed `fake_test` → `fake` (it calls `NewFakeEngine` unqualified). Still has a compile error — see below. |
| `internal/tokenizer/tokenize_variations_test.go` | Package renamed `tokenizer_test` → `tokenizer` (defines methods on `*Tokenizer`, requires internal package). |
| `README.md` | Documented the three transports + Cline config. |

## How to run / configure Cline
```bash
./bin/local-rag-mcp serve -t streamable-http   # port from .env (SERVER_PORT=22113)
```
Stop a running instance: `pkill -f bin/local-rag-mcp`

Cline `cline_mcp_settings.json` — replace the old `/sse` entry (drop `disabled`/`oauth` leftovers):
```json
"local-rag": {
  "transport": {
    "type": "streamableHttp",
    "url": "http://127.0.0.1:22113/mcp"
  }
}
```
Notes:
- The old `/sse` path no longer exists. For a client that only speaks the legacy SSE transport: run `-t sse` and use `http://127.0.0.1:22113/sse` with transport type `sse`.
- No `timeout` bump needed: `initialize` now answers in milliseconds. (`timeout: 30` is a harmless safety net for slow first ONNX loads.)
- Stateless mode: every request is a new session — fine for Cline, no session affinity required.
- ONNX "Schema error" lines in the log are benign library log spam; the Qdrant client version warning (client v1.19.4 vs server 1.13.0) is benign too.

## Test situation (pre-existing breakage — do not block on this)
`go build ./...` is clean. `go test ./...` fails **only** in two packages, both pre-existing
(broken before this change; the mcpserver one was fixed by this change and passes):

```
ok   local-rag-mcp/internal/mcpserver        (rewritten, passes)
FAIL local-rag-mcp/internal/storage/fake     [build failed]
FAIL local-rag-mcp/internal/tokenizer        [build failed]
```

Mechanical fixes needed (package declaration mismatches + 1 constant bug):

1. `internal/storage/fake/engine_test.go` — declared `package fake_test` but calls `NewFakeEngine`
   unqualified → change to `package fake` (legal: internal + external test files may coexist in one dir).
2. `internal/storage/fake/engine_delete_test.go` — `float32(i * 0.1)` with `i` an int
   (untyped 0.1 truncates to int), lines ~86 and ~120 → `float32(i) * 0.1`.
3. `internal/tokenizer/tokenize_algorithm_test.go`, `tokenize_edge_test.go`,
   `tokenizer_error_test.go`, `tokenize_unit_test.go` — declared `package tokenizer_test` but
   reference `NewFromVocabFile` unqualified → qualify with `tokenizer.` or move to `package tokenizer`.
   `tokenize_edge_test.go` additionally has unused vars and an undefined `mask` (lines ~15–62) —
   that file needs an actual look, not just a package rename (appears partially auto-generated).

## Open items (optional / follow-up)
- Commit the transport fix (nothing committed yet).
- Fix the two broken test packages (above).
- If a remote (non-loopback) HTTP client is ever needed: add CORS via mcp-go options — not needed for local Cline.
- `.env` has `SERVER_PORT=22113`, which matches the Cline URL; if the port changes, update both.
