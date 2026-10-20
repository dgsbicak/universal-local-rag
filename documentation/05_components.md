# Components

`universal-local-rag` is composed of several specialized modules. Each module is designed to handle a specific part of the RAG pipeline.

## 1. Chunker (`internal/chunker`)

The Chunker is responsible for breaking down large text files into smaller, semantically meaningful pieces called "chunks."

- **Why chunking?** LLMs have limited context windows. Sending an entire book as context is often impossible or inefficient. Chunking allows us to retrieve only the most relevant parts.
- **Strategy**: It uses a sliding window approach with a configurable `ChunkSize` and `ChunkOverlap`. The overlap ensures that context isn't lost at the boundaries of chunks.
- **Configuration**:
    - `ChunkSize`: The maximum number of characters/tokens in a chunk.
    - `ChunkOverlap`: The number of characters/tokens to repeat from the previous chunk.
    - `MinTokensPerChunk`: A threshold to prevent creating excessively small, useless chunks.

## 2. Embedder (`internal/embedder`)

The Embedder converts text into numerical vectors (embeddings) that represent the semantic meaning of the text.

- **Technology**: It uses the **ONNX Runtime** to run pre-trained transformer models locally. This ensures high performance and complete privacy.
- **Model adapters**: BGE and UltraBERT have separate adapters for tokenizer construction, query formatting, token type inputs, and default pooling. The shared ONNX runner performs inference and applies common vector normalization.
- **Mechanism**: It loads the selected model and processes text through it to produce a vector of the configured dimension.
- **Batching**: To optimize performance, the embedder supports batch processing, allowing multiple chunks to be embedded in a single pass.

## 3. Indexer (`internal/indexer`)

The Indexer is the orchestrator of the ingestion pipeline. It coordinates the interaction between the Chunker, Embedder, and Storage.

- **Responsibility**:
    1. Walk the filesystem to find files.
    2. Pass file content to the Chunker.
    3. Pass chunks to the Embedder.
    4. Pass the resulting text-vector pairs to the Storage engine.

## 4. Storage (`internal/storage`)

The Storage layer provides an abstraction for persisting and querying vectors.

- **Qdrant Engine**: The primary implementation uses **Qdrant**, a high-performance vector database. It handles the storage of both the raw text (as metadata) and the high-dimensional vectors.
- **Capabilities**:
    - **EnsureCollection**: Automatically creates the necessary collection in Qdrant if it doesn't exist.
    - **Vector Search**: Performs similarity searches (like Cosine Similarity) to find the closest vectors to a given query vector.
- **Fake Engine**: A lightweight in-memory implementation used primarily for testing purposes.

## 5. MCP Server (`internal/mcpserver`)

The MCP Server is the interface that exposes the RAG capabilities to external LLM clients.

- **Model Context Protocol (MCP)**: It implements the MCP standard, allowing it to act as a "tool provider" for AI agents.
- **Tools Provided**:
    - `search_knowledge_base`: Allows the LLM to search through the indexed local files using natural language.
- **Communication**: It manages the lifecycle of the server and handles incoming requests from the client, delegating the actual search to the Indexer/Storage components.

## 6. Tokenizer (`internal/tokenizer`)

The Tokenizer is a utility used to count tokens in text.

- **Purpose**: It helps ensure that chunks and queries stay within the token limits of the embedding model and the LLM, preventing errors or truncated data.
