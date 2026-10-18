# 📊 Local RAG Benchmark Specification

This document outlines the detailed technical design and implementation plan for the Local RAG Performance & Efficiency Benchmark Suite.

## 1. Overview
The goal is to measure how efficiently the local RAG engine processes information, scales with data volume, and maintains accuracy across different embedding models. To ensure accuracy, the benchmark will interface directly with internal Go packages rather than the MCP network layer.

---

## 2. Component Architecture

### A. Data Factory (Synthetic Generator)
Generates controlled datasets to remove human bias and allow for perfect reproducibility.
- **Semantic Mode**: Creates documents with verifiable "facts" to test retrieval accuracy.
- **Volume Mode**: Generates massive text blocks to test chunking and storage scaling.
- **Noise Mode**: Generates random data to test embedding engine stability under stress.

### B. Metric Collector (Telemetry)
Captures high-precision timing for every operation:
- `duration`: Time elapsed per call (`time.Since(start)`).
- `throughput`: Calculated as `data_size / duration`.
- `accuracy`: Boolean match between query and ground truth fact.

### C. Aggregator (Statistical Engine)
Computes meaningful distributions rather than simple averages:
- **Latencies**: Mean, Median, P50, P95, P99.
- **Throughput**: Tokens/sec, Bytes/sec, Ops/sec.
- **Accuracy**: Hit Rate @ K.

---

## 3. Implementation Roadmap & Checklists

### Phase 1: Data Generation Module 🛠️
*Focus: Building a predictable and scalable way to create test environments.*

- [ ] Create `internal/benchmark/generator` package.
- [ ] Implement `GenerateSemanticFacts(count int, complexity int)` $\rightarrow$ Returns slice of documents with verifiable facts.
- [ ] Implement `GenerateBulkNoise(totalBytes int64)` $\rightarrow$ Returns large buffer of random text.
- [ ] Implement CLI flags: `--doc-count`, `--avg-size`, `--mode`.
- [ ] **Verification**: Ensure generated files are saved to a temporary `/tmp/rag_bench_data` directory.

### Phase 2: Core Benchmarking Engine ⚙️
*Focus: High-precision timing and internal integration.*

- [ ] Create `cmd/benchmark/main.go`.
- [ ] Implement a `Timer` wrapper that records `time.Duration` and `error`.
- [ ] Integrate with `internal/memory.New(...)` to use real system components.
- [ ] Implement **Metric Aggregator**: A struct to collect results and calculate P95/P99 latencies.
- [ ] Support "Clean Start": Automatically wipe the Qdrant collection before each run.

### Phase 3: Test Scenario Suites 🧪
*Focus: Implementing the actual logic for our four key scenarios.*

- [ ] **Suite: Ingestion Speed**
    - [ ] Loop `Store` calls with increasing document sizes.
    - [ ] Log "Tokens per second" and "MB/s".
- [ ] **Suite: Search Performance (Scaling)**
    - [ ] Populate DB with 10, 100, 1000, 5000 chunks.
    - [ ] Measure `Search` latency at each scale.
- [ ] **Suite: Retrieval Accuracy (The "Fact" Test)**
    - [ ] Store $N$ facts.
    - [ ] Query for each fact.
    - [ ] Calculate % of hits in Top-5 results.
- [ ] **Suite: Lifecycle Efficiency**
    - [ ] Measure time to `Forget` a key vs the size of the deleted data.

### Phase 4: Reporting & Comparison 📈
*Focus: Making the data useful for decision making.*

- [ ] Implement **CSV Exporter**: Saves all raw telemetry for later analysis in Excel/Python.
- [ ] Implement **Console Summary Table**: A pretty-printed ASCII table showing results of the current run.
- [ ] Implement **Model Comparison Mode**: Allow running the entire suite twice, once with `MODEL_TYPE=bge` and once with `MODEL_TYPE=ultrabert`, then printing a comparison report.

---

## 4. Test Variables Matrix

| Variable | Parameter | Impacted Component |
| :--- | :--- | :--- |
| **Data Volume** | Total Chunks / Total Bytes | Storage (Qdrant) & Indexing |
| **Model Type** | `bge` vs `ultrabert` | Embedder (ONNX Runtime) |
| **Chunk Size** | 256, 512, 1024 tokens | Chunker & Embedding Latency |
| **Search Limit** | Top-K (1, 5, 10, 20) | Search Retrieval Speed |
