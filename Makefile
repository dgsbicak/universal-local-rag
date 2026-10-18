.PHONY: deps model build test up down logs wait-qdrant test-integration serve

deps:
	go mod download
	go mod tidy
	@echo "Dependencies installed."

model:
	./scripts/download_model.sh

build:
	go build -o bin/local-rag-mcp ./cmd/localrag/
	@echo "Build complete: bin/local-rag-mcp"

serve:
	./bin/local-rag-mcp serve

test:
	go test ./...

up:
	docker compose up -d qdrant

down:
	docker compose down

logs:
	docker compose logs -f qdrant

wait-qdrant:
	./scripts/wait_qdrant.sh

test-integration:
	@echo "Running integration tests..."
