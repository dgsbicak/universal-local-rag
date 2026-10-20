# Configuration

`universal-local-rag` is configured primarily through environment variables. This allows for easy configuration in different environments (local, Docker, production).

## Configuration Options

The following table lists all available configuration options.

| Environment Variable | Type | Default Value | Description |
| :--- | :--- | :--- | :--- |
| `CHUNK_SIZE` | Integer | `1024` | The maximum size (in characters/tokens) of each text chunk. |
| `CHUNK_OVERLAP` | Integer | `128` | The number of characters/tokens to overlap between consecutive chunks. |
| `MIN_TOKENS_PER_CHUNK` | Integer | `64` | The minimum number of tokens required for a chunk to be indexed. |
| `MODEL_PATH` | String | `./models/all-MiniLM-L6-v2.onnx` | The filesystem path to the ONNX embedding model. |
| `MODEL_TYPE` | String | `bge` | Embedding adapter to use: `bge` or `ultrabert`. Each adapter supplies its tokenizer strategy, query formatting, and default pooling. |
| `TOKENIZER_VOCAB_PATH` | String | Empty | Path to the vocabulary file matching the selected ONNX model. |
| `PAD_TOKEN` | String | `[PAD]` | Padding token expected by the selected model's vocabulary. |
| `UNK_TOKEN` | String | `[UNK]` | Unknown token expected by the selected model's vocabulary. |
| `QUERY_INSTRUCTION` | String | Model-specific | Optional query prefix override. Leave empty to use the selected adapter's default. |
| `POST_PROCESSING_TYPE` | String | Model-specific | Optional pooling override: `mean` or `cls`. Leave empty to use the selected adapter's default. |
| `MAX_BATCH_SIZE` | Integer | `10` | The maximum number of chunks to process in a single embedding batch. |
| `MODEL_DIMENSIONS` | Integer | `384` | The dimensionality of the output vectors from the embedding model. |
| `QDRANT_HOST` | String | `localhost` | The hostname or IP address of the Qdrant server. |
| `QDRANT_PORT` | Integer | `6334` | The port number used by Qdrant (typically 6334 for gRPC). |
| `DATABASE_NAME` | String | `embeddings` | The name of the collection in Qdrant where data is stored. |
| `SERVER_PORT` | Integer | `8080` | The port on which the MCP server (if using HTTP) will listen. |
| `TIMEOUT_SECONDS` | Integer | `30` | The timeout duration for server requests. |

## Example Configuration

Changing model family or pooling changes the embedding space. Re-embed the stored documents before searching with the new configuration.

### Using a `.env` file (with a loader)

If you use a tool to load `.env` files, your configuration might look like this:

```env
CHUNK_SIZE=512
CHUNK_OVERLAP=50
MODEL_PATH=/home/user/models/my-model.onnx
QDRANT_HOST=192.168.1.50
QDRANT_PORT=6334
DATABASE_NAME=my_knowledge_base
```

### Setting variables in the terminal

You can also set them directly before running the application:

```bash
export CHUNK_SIZE=512
export MODEL_PATH="./models/custom.onnx"
./localrag index ./my_docs
```

### Docker Compose

If you are running the entire stack via Docker Compose, you can pass these variables in your `docker-compose.yml`:

```yaml
services:
  localrag:
    build: .
    environment:
      - CHUNK_SIZE=512
      - QDRANT_HOST=qdrant
      - QDRANT_PORT=6334
    depends_on:
      - qdrant

  qdrant:
    image: qdrant/qdrant
    ports:
      - "6334:6334"
```
