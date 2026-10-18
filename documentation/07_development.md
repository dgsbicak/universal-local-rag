# Development

This guide is for contributors who want to work on the `universal-local-rag` codebase.

## Development Environment Setup

1.  **Install Go**: Ensure you have a recent version of Go installed.
2.  **Install Dependencies**: Most dependencies are handled via `go mod`.
    ```bash
    go mod download
    ```
3.  **Setup Qdrant**: As with regular usage, you need a running instance of Qdrant for testing the full pipeline.
4.  **ONNX Runtime**: Ensure that the `libonnxruntime.so` (or equivalent for your OS) is available in the library path if you are working on the embedder.

## Running Tests

The project uses Go's built-in testing framework. You can run tests for specific packages or the entire project.

### Run all tests:
```bash
go test ./...
```

### Run tests for a specific package:
```bash
go test ./internal/chunker/...
```

### Run tests with coverage:
```bash
go test -cover ./...
```

## Coding Standards

- **Package Structure**: Follow the existing structure in `internal/`. Keep logic modular.
- **Error Handling**: Always check for errors and wrap them with context where appropriate.
- **Testing**: New features should ideally come with accompanying unit tests in a `*_test.go` file within the same package.
- **Documentation**: Update the relevant documentation in the `documentation/` folder when making significant architectural changes.

## Contributing

1.  **Fork the repository**.
2.  **Create a feature branch**: `git checkout -b feature/your-feature-name`.
3.  **Implement your changes**.
4.  **Ensure tests pass**: `go test ./...`.
5.  **Submit a Pull Request**.

Please ensure your PR includes a description of the changes and any new documentation required.
