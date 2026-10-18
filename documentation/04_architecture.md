# Architecture

`universal-local-rag` is designed with a modular architecture that separates the concerns of data processing, vector storage, and service exposure.

## High-Level Workflow

The system operates in two primary modes: **Indexing** and **Serving**.

### 1. Indexing Workflow (Data Ingestion)

When you run the `index` command, the following sequence occurs:

1.  **File Discovery**: The `indexer` walks the specified directory and identifies supported files (e.g., `.md`, `.go`, `.py`, `.txt`).
2.  **Chunking**: For each file, the `chunker` breaks the content into smaller, manageable pieces (chunks) based on configurable size and overlap settings.
3.  **Tokenization**: The `tokenizer` (if used) ensures that chunks respect token limits.
4.  **Embedding**: The `embedder` takes each chunk and converts it into a high-dimensional vector using a local ONNX model.
5.  **Storage**: The `indexer` sends the text chunk and its corresponding vector to the `storage` engine (Qdrant), where it is persisted.

### 2. Serving Workflow (Retrieval & MCP)

When you run the `serve` command, the system starts an MCP server:

1.  **Request**: An MCP client (like Claude) calls a tool (e.g., `search_knowledge_base`) provided by the server.
2.  **Query Embedding**: The server receives the natural language query and uses the `embedder` to convert the query into a vector.
3.  **Vector Search**: The server sends this vector to the `storage` engine (Qdrant) to perform a similarity search.
4.  **Context Retrieval**: Qdrant returns the most relevant text chunks.
5.  **Response**: The server provides these chunks back to the LLM as context, allowing it to answer the user's query accurately.

## Component Diagram

```text
+-----------------------+
|      MCP Client       |  (e.g., Claude Desktop)
+-----------+-----------+
            |
            | MCP Protocol
            v
+-----------+-----------+
|     MCP Server        |  (internal/mcpserver)
+-----------+-----------+
            |
    +-------+-------+
    |               |
    v               v
+-----------+   +-----------+
|  Indexer  |   | Embedder  |  (internal/embedder)
+-----+-----+   +-----+-----+
      |               |
      |               | (Uses ONNX)
      v               v
+-----------+   +-----------+
|  Chunker  |   |  Tokenizer| (internal/chunker/tokenizer)
+-----------+   +-----------+
      |
      v
+-----------+
|  Storage  |  (internal/storage -> Qdrant)
+-----------+
```

## Data Flow Summary

`File Content` $\rightarrow$ `Chunking` $\rightarrow$ `Embedding` $\rightarrow$ `Vector Storage` $\rightarrow$ `Similarity Search` $\leftarrow$ `Query Embedding` $\leftarrow$ `User Query`
