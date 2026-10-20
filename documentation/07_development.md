# Development

This guide is for contributors who want to work on the `universal-local-rag` codebase.

## Development Environment Setup

1.  **Install Go**: Ensure you have a recent version of Go installed.
2.  **Install Dependencies**: Most dependencies are handled via `go mod`.
    ```bash
    make deps
    ```
3.  **ONNX Runtime**: Ensure that the `libonnxruntime.so` (or equivalent for your OS) is available in the library path if you are working on the embedder. You can download it using:
    ```bash
    make onnxruntime
    ```
4.  **Download Model**: To get the default embedding model:
    ```bash
    make model
    ```
5.  **Setup Qdrant**: As with regular usage, you need a running instance of Qdrant for testing the full pipeline.

## Makefile Commands Reference

The project uses a `Makefile` to automate common tasks. Use `make help` to see all available commands and their descriptions.

### 🛠 Environment & Setup
- `make deps`: Download and tidy Go modules.
- `make onnxruntime`: Downloads the official ONNX runtime.
- `make model`: Downloads the default embedding model.

### 🏗 Building
- `make build`: Builds the main application (`bin/localrag`).
- `make build-benchmark`: Builds the benchmark tool (`bin/benchmark`).

### 🧪 Testing
- `make test`: Runs all unit tests in the project.
- `make test-v`: Runs all tests with verbose output.
- `make test-cov`: Runs tests and displays code coverage.
- `make test-integration`: Executes integration tests (if implemented).

### 📊 Benchmarking
Use these commands to evaluate performance and accuracy:
- `make benchmark`: Run the full benchmark with default settings.
- `make benchmark-fast`: A quick run using fewer documents and a mock embedder.
- `make benchmark-qdrant`: Runs the benchmark specifically against a Qdrant instance.
- `make benchmark-mock`: Runs the benchmark using a mock embedder (useful for testing logic without heavy compute).
- `make benchmark-verbose`: Runs the benchmark with detailed accuracy output.

### 🐳 Infrastructure (Qdrant)
Manage the local Qdrant vector database:
- `make up`: Starts the Qdrant container in detached mode.
- `make down`: Stops the Qdrant container.
- `make logs`: Follows the logs for the Qdrant container.
- `make wait-qdrant`: A utility to wait until the Qdrant service is ready to accept connections.

### ℹ️ Utilities
- `make help`: Displays a formatted list of all available Makefile commands.
- `make info`: Prints system information, environment variables (prefixed with `MODEL_` and `CHUNK_`), and configuration defaults.

## Coding Standards

## Qdrant Backup and Restore

Create collection snapshots through Qdrant's REST API. With the Compose service running, the Qdrant REST port is published only on loopback:

```bash
curl -X POST http://127.0.0.1:6333/collections/embeddings/snapshots
```

The response contains the snapshot filename. Download that file from Qdrant's snapshot endpoint and store it outside the `qdrant_data/` volume, preferably on another device or backup target. For example:

```bash
curl -o embeddings.snapshot \
  http://127.0.0.1:6333/collections/embeddings/snapshots/embeddings-2026-10-20.snapshot
```

To restore a collection snapshot, upload it to Qdrant's recovery endpoint while the target collection is available:

```bash
curl -X POST \
  'http://127.0.0.1:6333/collections/embeddings/snapshots/upload?priority=snapshot' \
  -F 'snapshot=@embeddings.snapshot'
```

Replace the collection name and snapshot filename as needed. Test restores against a separate Qdrant instance before relying on a backup. See the [Qdrant snapshot documentation](https://qdrant.tech/documentation/operations/snapshots/) for version-specific details.

- **Package Structure**: Follow the existing structure in `internal/`. Keep logic modular.
- **Error Handling**: Always check for errors and wrap them with context where appropriate.
- **Testing**: New features should ideally come with accompanying unit tests in a `*_test.go` file within the same package.
- **Documentation**: Update the relevant documentation in the `documentation/` folder when making significant architectural changes.

## Contributing

1.  **Fork the repository**.
2.  **Create a feature branch**: `git checkout -b feature/your-feature-name`.
3.  **Implement your changes**.
4.  **Ensure tests pass**: `make test`.
5.  **Submit a Pull Request**.

Please ensure your PR includes a description of the changes and any new documentation required.
