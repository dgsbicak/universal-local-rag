# universal-local-rag

A local Retrieval-Augmented Generation (RAG) and code search server written in Go.

`universal-local-rag` provides a way to index your local files (markdown notes, code, etc.) and perform semantic search using local embeddings. It serves as a Model Context Protocol (MCP) server, allowing LLM clients like Claude Desktop or Cline to interact with your local knowledge base via standard tools.

## Key Features

- **Local Embedding**: Uses `bge-small-en-v1.5` via ONNX Runtime for high-quality, CPU-efficient embeddings.
- **Vector Storage**: Uses [Qdrant](https://qdrant.tech/) running in a local Docker container for efficient vector search.
- **MCP Integration**: Implements the Model Context Protocol (MCP) over `stdio`, providing tools for:
    - `search_knowledge`: Find relevant information snippets.
    - `read_document_chunk`: Fetch full text of a specific chunk.
- **Privacy-First**: Everything runs locally on your machine. No data leaves your environment.

## Prerequisites

- [Go](https://go.dev/) (version 1.23 or higher)
- [Docker](https://www.docker.com/) and [Docker Compose](https://docs.docker.com/compose/)

## Installation & Setup

1. **Clone the repository**

2. **Install Go dependencies**:
   ```bash
   make deps
   ```

3. **Download the embedding model**:
   ```bash
   make model
   ```

4. **Start the vector database (Qdrant)**:
   ```bash
   make up
   ```

5. **Build the project**:
   ```bash
   make build
   ```
   This will create the binary at `bin/local-rag-mcp`.

## Quick Start

### 1. Index your files

To index a directory (e.g., your notes or a code project), run the index command:

```bash
bin/local-rag-mcp index /path/to/your/content
```

### 2. Start the MCP server

Run it in `serve` mode. The transport is selected with `-t`:

```bash
bin/local-rag-mcp serve                   # stdio (default)
bin/local-rag-mcp serve -t streamable-http   # HTTP, endpoint: http://127.0.0.1:<SERVER_PORT>/mcp
bin/local-rag-mcp serve -t sse            # legacy SSE, endpoint: http://127.0.0.1:<SERVER_PORT>/sse
```

HTTP transports bind to `127.0.0.1` by default. Set `MCP_AUTH_TOKEN` and `MCP_BIND_ADDRESS` to a trusted LAN interface address to let other devices connect. HTTP clients must send `Authorization: Bearer <MCP_AUTH_TOKEN>`; startup refuses a non-loopback bind without a token. Stdio clients are unchanged. Qdrant ports in Docker Compose are loopback-only, so access Qdrant through the MCP server rather than directly from LAN devices. See [configuration](documentation/06_configuration.md) for details.

The server exposes the `search_knowledge` and `read_document_chunk` tools.

#### Cline configuration (`cline_mcp_settings.json`)

```json
"local-rag": {
  "transport": {
    "type": "streamableHttp",
    "url": "http://127.0.0.1:22113/mcp"
  }
}
```

## Development

- **Run tests**: `make test`
- **Stop Qdrant**: `make down`
- **View logs**: `make logs`

## License

[LICENSE](LICENSE)
