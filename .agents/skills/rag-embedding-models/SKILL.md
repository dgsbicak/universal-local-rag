---
name: rag-embedding-models
description: Use when adding, changing, debugging, or benchmarking an embedding model in this RAG project, especially adapters, tokenizers, prompts, pooling, ONNX inputs, or retrieval-accuracy metrics.
---

# RAG Embedding Model Changes

Use this skill before changing model-specific embedding behavior or an accuracy benchmark. Keep model differences behind the adapter boundary; do not add model-name branches to the shared ONNX runner.

## Verify a model before implementing it

- Identify the exact checkpoint and revision from the local artifact and its source metadata. Inspect the ONNX input/output names and dimensions, tokenizer configuration, special-token post-processor, prompts, and pooling configuration. Do not infer these from the model family name.
- Match tokenizer behavior to that checkpoint: normalization, pre-tokenization, merge or vocabulary data, special tokens, padding, truncation, and token type IDs. Verify token IDs against the reference tokenizer for representative text, including whitespace, punctuation, numbers, Unicode, and special tokens. Keep small offline golden cases in the repository; do not depend on a model download during unit tests.
- Preserve the query/document distinction from model metadata. Confirm the exact query instruction and whether documents receive any prefix. Keep shared vector normalization common only when the model expects it.
- Validate required dimensions, ONNX inputs/outputs, pooling, and configuration at adapter initialization. Fail clearly on unsupported or incompatible settings.

## Keep model behavior decoupled

- Add or update a model adapter and register it through the model adapter factory. Adapters own tokenizer construction, query formatting, model-specific inputs, and pooling defaults; shared ONNX execution and common normalization stay in the embedder.
- Keep the memory-facing `Embedder` API stable unless the model requires an explicit interface change. Document configuration and re-embedding implications when a model change alters the vector space.
- Before changing a checkpoint or tokenizer, inspect the existing local assets. Follow `.clinerules/model-downloading.md`; ask before downloading a model.

## Keep accuracy benchmarks valid

- Generate facts with unique identifiers and queries that identify one target fact without repeating its full answer verbatim. Ensure distractors do not share the same target identifier.
- Request at least as many search results as the largest reported `@K`, and test that invariant. Keep seeded generation deterministic so runs can be compared.
- Keep each benchmark run isolated from application data and prior runs; reset between independently seeded accuracy corpora.
- Use answer-free queries that identify a unique entity without copying the target answer or a document ID. Make hard negatives challenging without making the query ambiguous.
- Report corpus sizes, fact and query counts, seed per run, model/checkpoint identity, and retrieval limits. For generated data, repeat across seeds and report mean and variation. Do not compare scores from materially different test sets as if only the embedding code changed.

## Regression checks

- Add adapter tests for selection, incompatible configuration, query/document formatting, pooling, output dimensions, and normalization.
- Add tokenizer golden tests derived from the checkpoint's reference tokenizer, including special-token framing and truncation. Update a golden only after verifying it against the intended checkpoint and tokenizer revision.
- Add benchmark tests for unique target queries and sufficient result limits. Keep ONNX integration tests optional when the local compatible checkpoint is absent; unit tests must not download model files.
- Run focused tests first, then the relevant package or repository suite, and report skipped model-dependent checks explicitly.
