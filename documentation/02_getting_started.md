# Getting Started

This guide will walk you through setting up and running `universal-local-rag` on your local machine.

## Prerequisites

Before you begin, ensure you have the following installed:

- **Go (1.21+)**: To build and run the application.
- **Qdrant**: A vector database. You can run it easily using Docker.
- **ONNX Model**: A local embedding model in ONNX format. The default is `all-MiniLM-L6-v2.onnx`.

### Setting up Qdrant

The easiest way to run Qdrant is via Docker:

```bash
docker run -p 6334:6334 -p 6333:6333 qdrant/qdrant
```

### Obtaining an ONNX Model

You will need an ONNX model for embeddings. You can download one or use the `scripts/download_model.sh` script if provided. The model should be placed in a directory accessible to the application (e.g., `./models/`).

## Installation

1.  **Clone the repository**:
    ```bash
    git clone <repository-url>
    cd universal-local-rag
    ```

2.  **Build the application**:
    ```bash
    go build -o localrag ./cmd/localrag/main.go
    ```

## Usage

### 1. Indexing your data

To index a directory (e.g., your project folder), use the `index` command:

```bash
./localrag index /path/to/your/documents
```

This will traverse the directory, chunk the files, embed them, and store them in Qdrant.

### 2. Running the MCP Server

To start the MCP server so that an LLM client can use it:

```bash
./localrag serve
```

By default, the server will listen on port `22113` (though MCP usually communicates via standard input/output or specific transport protocols depending on the implementation).

## Environment Variables

The application is configured via environment variables. Here are the most common ones:

| Variable | Description | Default |
| :--- | :--- | :--- |
| `CHUNK_SIZE` | Size of each text chunk | `1024` |
| `CHUNK_OVERLAP` | Overlap between consecutive chunks | `128` |
| `MODEL_PATH` | Path to the ONNX model file | `./models/all-MiniLM-L6-v2.onnx` |
| `QDRANT_HOST` | Host address for Qdrant | `localhost` |
| `QDRANT_PORT` | Port for Qdrant | `6334` |
| `DATABASE_NAME` | Name of the Qdrant collection | `embeddings` |
