# Plan: Clean startup - eliminate ONNX schema errors + version warnings

## Diagnosis (verified against the live system)

### Problem 1 - the `Schema error: ... already registered` spam
- `findOnnxLib()` (internal/embedder/embedder.go) resolves to the **distro build**
  `/usr/lib/x86_64-linux-gnu/libonnxruntime.so.1.23.2` (apt package; `lib/onnxruntime.so`
  is only a symlink to it).
- That build is linked against the system **`libonnx.so.1`** (verified via
  `readelf -d` and the process's `/proc/<pid>/maps`).
- `libonnx.so.1` carries ONNX's static `SchemasRegisterer`, which registers ALL ONNX op
  schemas into the global registry at load time. ORT's `Env` initialization then registers
  its own embedded copy of the same schemas -> ~250 "already registered" errors at every
  start.
- Known upstream/packaging bug: microsoft/onnxruntime#26319, Debian #1092898,
  Arch onnxruntime packaging issue #3. Official release builds are self-contained
  (no external libonnx) and are not affected.
- Bonus skew: `yalue/onnxruntime_go v1.20.0` is compiled against C API v22
  (ORT ~1.18/1.19) but loads 1.23.2 at runtime.

### Problem 2 - `clientVersion=v1.19.4 serverVersion=1.13.0` warning (NOT ONNX)
- Emitted by the **qdrant go-client** (go-client@v1.19.4/qdrant/grpc_client.go):
  go.mod pins `qdrant/go-client v1.19.4`, docker-compose pins `qdrant/qdrant:v1.13.0`
  -> minor diff 6 > 1 -> warning on every start.

## Changes

### 1. Vendor the official, self-contained ONNX Runtime (pinned)
- Pin ORT **1.19.x** (C API v22 - exact match for the binding; verify release asset).
- New `scripts/download_onnxruntime.sh`: downloads the official
  `onnxruntime-linux-x64-<ver>.tgz` from GitHub releases, verifies sha256, installs
  `lib/libonnxruntime.so` (idempotent).
- Makefile: new `onnxruntime` target + wire into `deps`.
- Replace the current `lib/onnxruntime.so` symlink (-> system 1.23.2) with the
  official library file.

### 2. Deterministic library resolution (internal/embedder/embedder.go)
- `findOnnxLib()` resolution order becomes:
  1. `ORT_LIBRARY_PATH` / `ONNXRUNTIME_LIB` env override (explicit operator control)
  2. project-local `lib/libonnxruntime.so` (next to the executable, then CWD)
  3. system library directories (highest version wins) - legacy fallback
- Log resolved lib path + `onnxruntime.GetVersion()` once at startup so any future
  drift is visible in journalctl immediately.

### 3. Align Qdrant client/server versions
- Back up `qdrant_data/` via the running container (tar -> /tmp) before upgrading.
- Bump docker-compose image `qdrant/qdrant:v1.13.0` -> `v1.19.x`
  (verify tag exists first; keeps minor diff <= 1).
- `docker compose up -d qdrant`, wait for healthcheck.

### 4. Rebuild, restart, verify
- `make build` -> `systemctl --user restart local-rag-mcp`.
- Verification checklist:
  - [ ] journalctl: zero `Schema error` lines, no qdrant version warning
  - [ ] process maps: only `libonnxruntime.so.1.19.x` (no `libonnx.so.1`)
  - [ ] startup log shows resolved lib path + version
  - [ ] MCP smoke test on :22113/mcp (initialize -> tools/list -> search call)

## Rollback
- `lib/onnxruntime.so`: restore symlink to system 1.23.2 (script re-runnable).
- Qdrant: stop container, restore storage tarball, revert compose tag.
- Code: `git checkout -- internal/embedder/embedder.go Makefile`.

## Rejected alternatives
- Build ORT from source with `ONNX_DISABLE_STATIC_REGISTRATION=ON` (overkill).
- Suppress ORT logging (band-aid: hides real errors, leaves the version skew).
- Downgrade the qdrant go-client instead of upgrading the server (server should track
  latest; client is already current).
