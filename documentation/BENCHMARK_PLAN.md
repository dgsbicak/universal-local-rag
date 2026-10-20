# 📊 Local RAG Benchmark Specification

This document outlines the detailed technical design and implementation plan for the Local RAG Performance & Efficiency Benchmark Suite.

## 1. Overview
The goal is to measure how efficiently the local RAG engine processes information, scales with data volume, and maintains accuracy across different embedding models. To ensure high fidelity to production, the benchmark will interface via the `Memorizer` API and utilize real system components (ONNX Runtime, Qdrant).

---

## 2. Benchmark Tiers

### Tier 1: Microbenchmarks (`go test -bench`)
*Focus: Low-latency, zero-dependency component testing.*
- **Tokenizer**: Throughput/Latency for encoding/decoding.
- **Chunker**: Speed of splitting text into chunks.
- **Embedder (Mock/CPU)**: Latency per batch size.
- **FakeEngine**: Storage overhead and retrieval speed in memory.

### Tier 2: Integration Suite (`cmd/benchmark`)
*Focus: High-fidelity, end-to-end system performance.*
- Requires: Qdrant (Docker) and ONNX Models.
- Includes: Warmup phases, Qdrant index settling, and real resource telemetry.

### Current integration benchmark behavior
- Qdrant runs use a timestamped, isolated collection. The benchmark removes it
  after a successful run unless `-keep-collection` is set.
- Accuracy runs reset that collection before each corpus, use answer-free
  questions and unique entity labels, and report the mean and standard
  deviation across independently seeded corpora (`-accuracy-runs`, default 3).
- Each target has an easy query and a reworded paraphrase query. Its hard
  negative shares the subject but uses a different relation, keeping the query
  answerable while creating a close retrieval competitor. Half of the
  distractors include target relation/object vocabulary; the rest are generic
  noise. Reports break retrieval metrics out by query type and include a
  target-versus-negative pairwise win rate.
- The default accuracy corpus has 100 target facts, 100 same-subject hard
  negatives, and 250 distractors per run (200 queries). Search scaling samples
  text from documents present at each measured corpus size.
- Output includes the checkpoint file hash, corpus sizes, seeds, result limit,
  and collection name. Runtime memory fields are Go runtime readings, not RSS.

---

## 3. Component Architecture

### A. Data Factory (Synthetic Generator)
Generates controlled datasets to remove human bias and allow for perfect reproducibility via a **Seedable PRNG**.
- **Semantic Mode**: Creates documents with verifiable "facts" to test retrieval accuracy.
- **Volume Mode**: Generates massive text blocks to test chunking and storage scaling.
- **Noise Mode**: Generates random data to test embedding engine stability under stress.

### B. Metric Collector (Telemetry)
Captures high-precision timing for every operation, broken down by **Stage** (Chunking $\to$ Embedding $\to$ Storage):
- `duration`: Time elapsed per stage/call (`time.Since(start)`).
- `throughput`: Calculated as `data_size / duration` (Tokens/sec, MB/s, Ops/sec).
- `accuracy`: 
    - **Hit Rate @ K**: Boolean match between query and ground truth fact.
    - **Advanced Metrics**: Recall@K, MRR (Mean Reciprocal Rank), nDCG.
    - **Negative Control**: False positive rate on non-matching queries.
- `resources`: Current Go runtime heap and system memory. These values are not
  peak process RSS or CPU utilization.

### C. Aggregator (Statistical Engine)
Computes meaningful distributions rather than simple averages:
- **Latencies**: Mean, Median, P50, P95, P99.
- **Throughput**: Tokens/sec, Bytes/sec, Ops/sec.
- **Accuracy**: Hit Rate @ K, MRR, nDCG.

---

## 4. Implementation Roadmap & Checklists

### Phase 1: Infrastructure & Interface Alignment 🛠️
*Focus: Fixing architectural gaps and preparing the foundation.*

- [ ] **Fix Broken Tests**: Resolve compilation errors in `internal/storage/fake` and `internal/tokenizer`.
- [ ] **Expand Interfaces**: Add `DeleteCollection(ctx)` to `storage.Engine` (to support clean starts).
- [ ] **Lifting Logic**: Implement `Memorizer.Search(ctx, query, limit)` to match production MCP path.
- [ ] **Data Generator**: Create `internal/benchmark/generator` package with seedable PRNG and Semantic/Volume/Noise modes.

### Phase 2: Core Engine & Lifecycle ⚙️
*Focus: High-precision timing, warmup, and integration.*

- [ ] **Create `cmd/benchmark/main.go`**.
- [ ] **Timer & Stage Wrapper**: Records `time.Duration` per lifecycle stage (Chunking $\to$ Embedding $\to$ Storage).
- [ ] **Warmup & Settle Logic**: 
    - Discard initial ONNX/Qdrant calls to prevent outlier skew.
    - Poll Qdrant until collection optimization settles before measuring search performance.
- [ ] **Metric Aggregator**: Struct for collecting results and calculating percentiles + memory stats.
- [x] **Isolated collection**: Create a per-run Qdrant collection and remove it after a successful run by default.

### Phase 3: Test Scenario Suites 🧪
*Focus: Implementing actual logic for key performance scenarios.*

- [ ] **Suite: Ingestion Speed**
    - Loop `Store` calls with increasing document sizes.
    - Log "Tokens per second" and "MB/s".
- [ ] **Suite: Search Performance (Scaling)**
    - Populate DB with 10, 100, 1000, 5000 chunks.
    - Measure `Search` latency at each scale.
- [ ] **Suite: Retrieval Accuracy (The "Fact" Test)**
    - Store $N$ facts + $M$ noise documents.
    - Query for each fact and calculate Recall@K/MRR/HitRate.
- [ ] **Suite: Lifecycle Efficiency**
    - Measure time to `Forget` a key vs the size of the deleted data.
- [ ] **Suite: Concurrency**
    - Run parallel `Store` and `Search` operations to test throughput/thread-safety.

### Phase 4: Reporting & Comparison 📈
*Focus: Making data useful for decision making.*

- [ ] **Multi-Format Export**: Save raw telemetry as JSON (for automation) and CSV (for analysis).
- [ ] **Console Summary Table**: A pretty-printed ASCII table showing results of the current run.
- [ ] **Model Comparison Mode**: Allow running the entire suite twice, once with `MODEL_TYPE=bge` and once with `MODEL_TYPE=ultrabert`, then printing a comparison report.

---

## 5. Test Variables Matrix

| Variable | Parameter | Impacted Component |
| :--- | :--- | :--- |
| **Data Volume** | Total Chunks / Total Bytes | Storage (Qdrant) & Indexing |
| **Model Type** | `bge` vs `ultrabert` | Embedder (ONNX Runtime) |
| **Chunk Size** | 256, 512, 1024 **bytes** | Chunker & Embedding Latency |
| **Search Limit** | Top-K (1, 5, 10, 20) | Search Retrieval Speed |
