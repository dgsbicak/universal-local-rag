package embedder

import (
	"context"
	"fmt"
	"math"
	"sync"

	ort "github.com/yalue/onnxruntime_go"
	"local-rag-mcp/internal/tokenizer"
)

var (
	once           sync.Once
	initErr        error
)

// QueryInstruction is prepended to search queries only — never to indexed
// document chunks — per BGE s2p retrieval guidance.
const QueryInstruction = "Represent this sentence for searching relevant passages: "

// Embedder converts text to embeddings using an ONNX model.
type Embedder interface {
	// EmbedText embeds document chunks (no instruction prefix), batched internally.
	EmbedText(ctx context.Context, texts []string) ([][]float32, error)
	// EmbedQuery embeds one search query (instruction prepended internally).
	EmbedQuery(ctx context.Context, query string) ([]float32, error)
	// Close releases ONNX runtime resources.
	Close() error
}

// onnxEmbedder implements the Embedder interface.
type onnxEmbedder struct {
	session         *ort.DynamicAdvancedSession
	tokenizer       *tokenizer.Tokenizer
	batchSize       int
	modelDir        string
	modelDimensions int
}

// New loads the ONNX model from `modelDir` (expects model.onnx + vocab.txt inside).
func New(modelDir string, batchSize int, modelDimensions int) (Embedder, error) {
	once.Do(func() {
		initErr = ort.InitializeEnvironment()
	})

	if initErr != nil {
		return nil, fmt.Errorf("failed to initialize ONNX runtime: %w", initErr)
	}

	// Load tokenizer
	vocabPath := fmt.Sprintf("%s/vocab.txt", modelDir)
	t, err := tokenizer.NewFromVocabFile(vocabPath)
	if err != nil {
		return nil, fmt.Errorf("failed to load tokenizer: %w", err)
	}

	// Load ONNX model
	modelPath := fmt.Sprintf("%s/model.onnx", modelDir)

	// Using DynamicAdvancedSession to handle varying batch sizes and sequence lengths.
	session, err := ort.NewDynamicAdvancedSession(modelPath,
		[]string{"input_ids", "attention_mask", "token_type_ids"},
		[]string{"last_hidden_state"},
		nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create ONNX session: %w", err)
	}

	return &onnxEmbedder{
		session:         session,
		tokenizer:       t,
		batchSize:       batchSize,
		modelDir:        modelDir,
		modelDimensions: modelDimensions,
	}, nil
}

// EmbedText embeds document chunks (no instruction prefix), batched internally.
func (e *onnxEmbedder) EmbedText(ctx context.Context, texts []string) ([][]float32, error) {
	return e.embedBatched(ctx, texts)
}

// EmbedQuery embeds one search query (instruction prepended internally).
func (e *onnxEmbedder) EmbedQuery(ctx context.Context, query string) ([]float32, error) {
	fullQuery := QueryInstruction + query
	embeddings, err := e.embedBatched(ctx, []string{fullQuery})
	if err != nil {
		return nil, err
	}
	if len(embeddings) != 1 {
		return nil, fmt.Errorf("expected 1 embedding, got %d", len(embeddings))
	}
	return embeddings[0], nil
}

// Close releases ONNX runtime resources.
func (e *onnxEmbedder) Close() error {
	if e.session != nil {
		return e.session.Destroy()
	}
	return nil
}

func (e *onnxEmbedder) embedBatched(ctx context.Context, texts []string) ([][]float32, error) {
	var allEmbeddings [][]float32

	for i := 0; i < len(texts); i += e.batchSize {
		end := i + e.batchSize
		if end > len(texts) {
			end = len(texts)
		}
		batch := texts[i:end]

		embeddings, err := e.embedBatch(ctx, batch)
		if err != nil {
			return nil, err
		}
		allEmbeddings = append(allEmbeddings, embeddings...)
	}

	return allEmbeddings, nil
}

func (e *onnxEmbedder) embedBatch(ctx context.Context, batch []string) ([][]float32, error) {
	batchSize := len(batch)
	maxSeqLen := 512

	allInputIDs := make([][]int64, batchSize)
	allAttentionMask := make([][]int64, batchSize)
	allTypeIDs := make([][]int64, batchSize)

	for i, text := range batch {
		inputIDs, attentionMask, typeIDs := e.tokenizer.Encode(text, false)
		// Ensure they are at maxSeqLen
		for len(inputIDs) < maxSeqLen {
			inputIDs = append(inputIDs, 0)
			attentionMask = append(attentionMask, 0)
			typeIDs = append(typeIDs, 0)
		}
		if len(inputIDs) > maxSeqLen {
			inputIDs = inputIDs[:maxSeqLen]
			attentionMask = attentionMask[:maxSeqLen]
			typeIDs = typeIDs[:maxSeqLen]
		}
		allInputIDs[i] = inputIDs
		allAttentionMask[i] = attentionMask
		allTypeIDs[i] = typeIDs
	}

	inputIDFlat := make([]int64, batchSize*maxSeqLen)
	attentionMaskFlat := make([]int64, batchSize*maxSeqLen)
	typeIDFlat := make([]int64, batchSize*maxSeqLen)

	for i := 0; i < batchSize; i++ {
		for j := 0; j < maxSeqLen; j++ {
			idx := i*maxSeqLen + j
			inputIDFlat[idx] = allInputIDs[i][j]
			attentionMaskFlat[idx] = allAttentionMask[i][j]
			typeIDFlat[idx] = allTypeIDs[i][j]
		}
	}

	// 3. Create ONNX tensors
	inputIDTensor, err := ort.NewTensor[int64](ort.NewShape(int64(batchSize), int64(maxSeqLen)), inputIDFlat)
	if err != nil {
		return nil, fmt.Errorf("failed to create input_ids tensor: %w", err)
	}
	defer inputIDTensor.Destroy()

	attentionMaskTensor, err := ort.NewTensor[int64](ort.NewShape(int64(batchSize), int64(maxSeqLen)), attentionMaskFlat)
	if err != nil {
		return nil, fmt.Errorf("failed to create attention_mask tensor: %w", err)
	}
	defer attentionMaskTensor.Destroy()

	typeIDTensor, err := ort.NewTensor[int64](ort.NewShape(int64(batchSize), int64(maxSeqLen)), typeIDFlat)
	if err != nil {
		return nil, fmt.Errorf("failed to create token_type_ids tensor: %w", err)
	}
	defer typeIDTensor.Destroy()

	// Create output tensor. Use e.modelDimensions instead of 384.
	outputData := make([]float32, batchSize*maxSeqLen*e.modelDimensions)
	outputTensor, err := ort.NewTensor[float32](ort.NewShape(int64(batchSize), int64(maxSeqLen), int64(e.modelDimensions)), outputData)
	if err != nil {
		return nil, fmt.Errorf("failed to create output tensor: %w", err)
	}
	defer outputTensor.Destroy()

	// 4. Use IoBinding to run the session
	ioBinding, err := e.session.CreateIoBinding()
	if err != nil {
		return nil, fmt.Errorf("failed to create IoBinding: %w", err)
	}
	defer ioBinding.Destroy()

	if err := ioBinding.BindInput("input_ids", inputIDTensor); err != nil {
		return nil, fmt.Errorf("failed to bind input_ids: %w", err)
	}
	if err := ioBinding.BindInput("attention_mask", attentionMaskTensor); err != nil {
		return nil, fmt.Errorf("failed to bind attention_mask: %w", err)
	}
	if err := ioBinding.BindInput("token_type_ids", typeIDTensor); err != nil {
		return nil, fmt.Errorf("failed to bind token_type_ids: %w", err)
	}
	if err := ioBinding.BindOutput("last_hidden_state", outputTensor); err != nil {
		return nil, fmt.Errorf("failed to bind last_hidden_state: %w", err)
	}

	if err := e.session.RunWithBinding(ioBinding); err != nil {
		return nil, fmt.Errorf("failed to run inference with IoBinding: %w", err)
	}

	// 5. Post-process: Mean pooling and L2 normalization
	data := outputTensor.GetData()
	s := maxSeqLen
	h := e.modelDimensions
	b := batchSize

	embeddings := make([][]float32, b)
	for i := 0; i < b; i++ {
		embedding := make([]float32, h)
		sumVector := make([]float32, h)
		count := 0.0

		for j := 0; j < s; j++ {
			// Check attention mask for this token
			if attentionMaskFlat[i*maxSeqLen+j] == 1 {
				count++
				for k := 0; k < h; k++ {
					sumVector[k] += data[i*s*h+j*h+k]
				}
			}
		}

		if count > 0 {
			for k := 0; k < h; k++ {
				embedding[k] = sumVector[k] / float32(count)
			}
		}

		// L2 Normalization
		var norm float64
		for k := 0; k < h; k++ {
			norm += float64(embedding[k] * embedding[k])
		}
		norm = math.Sqrt(norm)

		if norm > 0 {
			for k := 0; k < h; k++ {
				embedding[k] = float32(float64(embedding[k]) / norm)
			}
		}

		embeddings[i] = embedding
	}

	return embeddings, nil
}
