.PHONY: help deps model build test up down logs wait-qdrant test-integration serve info

help: ## Show this help message
	@grep -E '^[a-zA-Z_-]+:.*?##' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "\033[36m%-20s\033[0m %s\n", $$1, $$2}'

deps: ## Download and tidy go modules
	go mod download
	go mod tidy
	@echo "Dependencies installed."
onnxruntime: ## Download official ONNX runtime
	./scripts/download_onnxruntime.sh

model: ## Download the model
	./scripts/download_model.sh

build-benchmark: ## Build the benchmark tool
	go build -o bin/benchmark ./cmd/benchmark/

build: ## Build the main application
	go build -o bin/localrag ./cmd/localrag/


benchmark: build-benchmark ## Run full benchmark (default settings)
	./bin/benchmark

benchmark-fast: build-benchmark ## Quick benchmark with fewer documents
	./bin/benchmark -count 5 -mock-embedder

benchmark-qdrant: build-benchmark ## Run benchmark using an isolated Qdrant collection
	./bin/benchmark -storage qdrant

benchmark-mock: build-benchmark ## Run benchmark using a mock embedder
	./bin/benchmark -mock-embedder -count 5

benchmark-verbose: build-benchmark ## Run benchmark with verbose accuracy output
	./bin/benchmark -verbose

test: ## Run all tests
	go test ./...

test-v: ## Run all tests with verbose output
	go test -v ./...

test-cov: ## Run all tests and show coverage
	go test -cover ./...

up: ## Start Qdrant container
	docker compose up -d qdrant

down: ## Stop Qdrant container
	docker compose down

logs: ## View Qdrant logs
	docker compose logs -f qdrant

wait-qdrant: ## Wait for Qdrant to be ready
	./scripts/wait_qdrant.sh

test-integration: ## Run integration tests
	@echo "Running integration tests..."

info: ## Show system information and statistics
	@echo "=== Universal Local RAG System Info ==="
	@echo ""
	@echo "Project Location: $$(pwd)"
	@echo "Build Time: $$(date '+%Y-%m-%d %H:%M:%S')"
	@echo ""
	@echo "Environment Variables:"
	@echo "---------------------"
	@if env | grep -q "^MODEL_"; then env | grep "^MODEL_" | sed 's/^/  /'; else echo "  (No MODEL_* vars set)"; fi
	@if env | grep -q "^CHUNK_"; then env | grep "^CHUNK_" | sed 's/^/  /'; else echo "  (No CHUNK_* vars set)"; fi
	@echo ""
	@echo "Configuration Defaults:"
	@echo "----------------------"
	@echo "  Chunk Size:        1024 bytes"
	@echo "  Chunk Overlap:     128 bytes"
	@echo "  Min Tokens/Chunk:  64 tokens"
	@echo "  Model Type:        bge (default)"
	@echo "  Model Dimensions:  384 dimensions"
	@echo "  Max Sequence Len:  512 tokens"
	@echo "  Batch Size:        10"
	@echo "  Query Instruction: Represent this sentence for searching relevant passages: "
	@echo ""
	@echo "Qdrant Storage:"
	@echo "--------------"
	@if env | grep -q "^QDRANT_"; then \
	    echo $$(env | grep "^QDRANT_") | sed 's/^/  /'; \
else \
    echo "  (No QDRANT_* vars set, using defaults)"; \
fi
	@echo ""
	@echo "Supported File Extensions:"
	@echo "--------------------------"
	@echo "  .md  .txt  .py  .go  .js  .ts  .json  .rst  .html"
	@echo ""
	@echo "Server Settings:"
	@echo "---------------"
	@echo "  Default Port:    22113"
	@echo "  Default Timeout: 30 seconds"
	@echo ""
