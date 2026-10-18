# Introduction

`universal-local-rag` is a powerful, lightweight, and privacy-focused tool designed to provide Retrieval-Augmented Generation (RAG) capabilities locally. It functions as a server that can be integrated into LLM workflows via the Model Context Protocol (MCP).

## Purpose

The primary goal of this project is to allow Large Language Models (LLMs) to interact with your local files (code, notes, documentation) in a way that is contextually aware and privacy-preserving. Instead of uploading your sensitive data to a cloud service, `universal-local-rag` performs the heavy lifting—chunking, embedding, and indexing—on your own machine.

## Key Features

- **Local Embedding**: Uses ONNX runtime to generate high-quality text embeddings locally, ensuring your data never leaves your machine.
- **Efficient Indexing**: Supports various file formats and uses advanced chunking strategies to prepare data for retrieval.
- **Qdrant Integration**: Utilizes Qdrant as a high-performance vector database for efficient similarity searches.
- **MCP Server**: Implements the Model Context Protocol, making it instantly compatible with MCP-enabled AI clients (like Claude Desktop) to provide "tools" for searching your local knowledge base.
- **Fast & Lightweight**: Written in Go for high performance and low resource footprint.

## Core Use Cases

1. **Code Assistance**: Index your local codebase to let an LLM answer questions about your project structure, logic, and implementation details.
2. **Personal Knowledge Base**: Index your notes (Markdown, text) to provide an LLM with context from your personal thoughts and research.
3. **Private Document Search**: Search through sensitive documents without risking data leakage to third-party AI providers.
