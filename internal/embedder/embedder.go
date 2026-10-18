package embedder

import (
	"context"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	onnxruntime "github.com/yalue/onnxruntime_go"
	"local-rag-mcp/internal/config"
	"local-rag-mcp/internal/tokenizer"
)

// Embedder converts text to embeddings using an ONNX model.
type Embedder interface {
	EmbedText(ctx context.Context, texts []string) ([][]float32, error)
	EmbedQuery(ctx context.Context, query string) ([]float32, error)
	Close() error
}

// PostProcessor defines how to convert raw tensor outputs into embeddings.
type PostProcessor interface {
	Process(data []float32, batchSize, seqLen, dim int, attentionMask []int64) [][]float32
}

// MeanPoolingPostProcessor implements mean pooling and L2 normalization.
type MeanPoolingPostProcessor struct{}

func (p *MeanPoolingPostProcessor) Process(data []float32, batchSize, seqLen, dim int, attentionMask []int64) [][]float32 {
	embeddings := make([][]float32, batchSize)
	for i := 0; i < batchSize; i++ {
		embedding := make([]float32, dim)
		sumVector := make([]float32, dim)
		count := 0.0

		for j := 0; j < seqLen; j++ {
			if attentionMask[i*seqLen+j] == 1 {
				count++
				for k := 0; k < dim; k++ {
					sumVector[k] += data[i*seqLen*dim+j*dim+k]
				}
			}
		}

		if count > 0 {
			for k := 0; k < dim; k++ {
				embedding[k] = sumVector[k] / float32(count)
			}
		}

		var norm float64
		for k := 0; k < dim; k++ {
			norm += float64(embedding[k] * embedding[k])
		}
		norm = math.Sqrt(norm)

		if norm > 0 {
			for k := 0; k < dim; k++ {
				embedding[k] = float32(float64(embedding[k]) / norm)
			}
		}
		embeddings[i] = embedding
	}
	return embeddings
}

// ClsPoolingPostProcessor implements CLS token selection and L2 normalization.
type ClsPoolingPostProcessor struct{}

func (p *ClsPoolingPostProcessor) Process(data []float32, batchSize, seqLen, dim int, attentionMask []int64) [][]float32 {
	embeddings := make([][]float32, batchSize)
	for i := 0; i < batchSize; i++ {
		embedding := make([]float32, dim)
		copy(embedding, data[i*seqLen*dim : i*seqLen*dim+dim])

		var norm float64
		for k := 0; k < dim; k++ {
			norm += float64(embedding[k] * embedding[k])
		}
		norm = math.Sqrt(norm)

		if norm > 0 {
			for k := 0; k < dim; k++ {
				embedding[k] = float32(float64(embedding[k]) / norm)
			}
		}
		embeddings[i] = embedding
	}
	return embeddings
}

// onnxEmbedder implements the Embedder interface.
type onnxEmbedder struct {
	session          *onnxruntime.DynamicAdvancedSession
	tokenizer        *tokenizer.Tokenizer
	postProcessor    PostProcessor
	batchSize        int
	maxSeqLen        int
	modelDimensions  int
	queryInstruction string
	modelType        string
}

// New creates a new Embedder based on the provided configuration.
func New(cfg *config.Config) (Embedder, error) {
	return createOnnxEmbedder(cfg)
}

func createOnnxEmbedder(cfg *config.Config) (Embedder, error) {
	lib, err := findOnnxLib()
	if err != nil {
		return nil, err
	}

	onnxruntime.SetSharedLibraryPath(lib)
	err = onnxruntime.InitializeEnvironment()
	if err != nil {
		// In some versions, InitializeEnvironment might return an error if already initialized.
		if !strings.Contains(err.Error(), "already initialized") && !strings.Contains(err.Error(), "initialized") {
			return nil, fmt.Errorf("failed to initialize ONNX runtime environment: %w", err)
		}
	}

	modelPath := filepath.Join(cfg.ModelPath, "model.onnx")
	vocabPath := filepath.Join(cfg.ModelPath, "vocab.txt")

	tokenizer, err := tokenizer.NewFromVocabFile(vocabPath, cfg.MaxSeqLen, cfg.PadToken, cfg.UnkToken)
	if err != nil {
		return nil, fmt.Errorf("failed to initialize tokenizer: %w", err)
	}

	var postProcessor PostProcessor
	switch cfg.ModelType {
	case "ultrabert":
		postProcessor = &ClsPoolingPostProcessor{}
	default:
		postProcessor = &MeanPoolingPostProcessor{}
	}

	inputNames := []string{"input_ids", "attention_mask"}
	if cfg.ModelType != "ultrabert" {
		inputNames = append(inputNames, "token_type_ids")
	}
	session, err := onnxruntime.NewDynamicAdvancedSession(modelPath, inputNames, []string{"last_hidden_state"}, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create ONNX session: %w", err)
	}

	return &onnxEmbedder{
		session:          session,
		tokenizer:        tokenizer,
		postProcessor:    postProcessor,
		batchSize:        cfg.MaxBatchSize,
		maxSeqLen:        cfg.MaxSeqLen,
		modelDimensions:  cfg.ModelDimensions,
		queryInstruction: cfg.QueryInstruction,
		modelType:        cfg.ModelType,
	}, nil
}

func (e *onnxEmbedder) EmbedText(ctx context.Context, texts []string) ([][]float32, error) {
	batchSize := len(texts)
	if batchSize == 0 {
		return [][]float32{}, nil
	}

	// If batch size is larger than configured max batch size, we might need to chunk.
	// For simplicity, we'll assume texts length <= e.batchSize for this implementation
	// or we handle it if needed. Let's implement simple chunking for robustness.

	var allEmbeddings [][]float32
	for i := 0; i < batchSize; i += e.batchSize {
		end := i + e.batchSize
		if end > batchSize {
			end = batchSize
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

func (e *onnxEmbedder) embedBatch(ctx context.Context, texts []string) ([][]float32, error) {
	batchSize := len(texts)
	inputIDsList := make([][]int64, batchSize)
	attentionMaskList := make([][]int64, batchSize)
	typeIDsList := make([][]int64, batchSize)

	for i, text := range texts {
		// For UltraBERT or similar models, we might want to prepend the query instruction.
		if e.queryInstruction != "" {
			text = e.queryInstruction + text
		}
		inputIDs, attentionMask, typeIDs := e.tokenizer.Encode(text, true)
		inputIDsList[i] = padSequence(inputIDs, e.maxSeqLen)
		attentionMaskList[i] = padSequence(attentionMask, e.maxSeqLen)
		typeIDsList[i] = padSequence(typeIDs, e.maxSeqLen)
	}

	inputIDTensor, err := onnxruntime.NewTensor[int64](onnxruntime.NewShape(int64(batchSize), int64(e.maxSeqLen)), flattenInt64(inputIDsList, batchSize, e.maxSeqLen))
	if err != nil {
		return nil, fmt.Errorf("failed to create input_ids tensor: %w", err)
	}
	defer inputIDTensor.Destroy()

	attentionMaskTensor, err := onnxruntime.NewTensor[int64](onnxruntime.NewShape(int64(batchSize), int64(e.maxSeqLen)), flattenInt64(attentionMaskList, batchSize, e.maxSeqLen))
	if err != nil {
		return nil, fmt.Errorf("failed to create attention_mask tensor: %w", err)
	}
	defer attentionMaskTensor.Destroy()

	typeIDTensor, err := onnxruntime.NewTensor[int64](onnxruntime.NewShape(int64(batchSize), int64(e.maxSeqLen)), flattenInt64(typeIDsList, batchSize, e.maxSeqLen))
	if err != nil {
		return nil, fmt.Errorf("failed to create token_type_ids tensor: %w", err)
	}
	defer typeIDTensor.Destroy()

	outputData := make([]float32, batchSize*e.maxSeqLen*e.modelDimensions)
	outputTensor, err := onnxruntime.NewTensor[float32](onnxruntime.NewShape(int64(batchSize), int64(e.maxSeqLen), int64(e.modelDimensions)), outputData)
	if err != nil {
		return nil, fmt.Errorf("failed to create output tensor: %w", err)
	}
	defer outputTensor.Destroy()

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
	if e.modelType != "ultrabert" {
		if err := ioBinding.BindInput("token_type_ids", typeIDTensor); err != nil {
			return nil, fmt.Errorf("failed to bind token_type_ids: %w", err)
		}
	}
	if err := ioBinding.BindOutput("last_hidden_state", outputTensor); err != nil {
		return nil, fmt.Errorf("failed to bind last_hidden_state: %w", err)
	}

	if err := e.session.RunWithBinding(ioBinding); err != nil {
		return nil, fmt.Errorf("failed to run inference with IoBinding: %w", err)
	}

	attentionMaskFlat := flattenInt64(attentionMaskList, batchSize, e.maxSeqLen)
	return e.postProcessor.Process(outputTensor.GetData(), batchSize, e.maxSeqLen, e.modelDimensions, attentionMaskFlat), nil
}

func (e *onnxEmbedder) EmbedQuery(ctx context.Context, query string) ([]float32, error) {
	embeddings, err := e.EmbedText(ctx, []string{query})
	if err != nil {
		return nil, err
	}
	if len(embeddings) == 0 {
		return nil, fmt.Errorf("no embeddings returned")
	}
	return embeddings[0], nil
}

func (e *onnxEmbedder) Close() error {
	return e.session.Destroy()
}

func padSequence(seq []int64, max int) []int64 {
	if len(seq) >= max {
		return seq[:max]
	}
	padded := make([]int64, max)
	copy(padded, seq)
	return padded
}

func flattenInt64(sequences [][]int64, batchSize, seqLen int) []int64 {
	flat := make([]int64, batchSize*seqLen)
	for i := 0; i < batchSize; i++ {
		copy(flat[i*seqLen:(i+1)*seqLen], sequences[i])
	}
	return flat
}

func findOnnxLib() (string, error) {
	lib := os.Getenv("ORT_LIBRARY_PATH")
	if lib == "" {
		lib = os.Getenv("ONNXRUNTIME_LIB")
	}
	if lib != "" {
		if _, err := os.Stat(lib); err == nil {
			return lib, nil
		}
		return "", fmt.Errorf("ORT_LIBRARY_PATH set but file not found: %s", lib)
	}

	searchDirs := []string{"/usr/lib/x86_64-linux-gnu", "/usr/local/lib", "/usr/lib"}
	ldPath := os.Getenv("LD_LIBRARY_PATH")
	if ldPath != "" {
		searchDirs = append(searchDirs, strings.Split(ldPath, ":")...)
	}

	var bestLib string
	var maxVersion float64

	for _, dir := range searchDirs {
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, entry := range entries {
			name := entry.Name()
			if strings.HasPrefix(name, "libonnxruntime.so") {
				fullPath := filepath.Join(dir, name)
				info, err := os.Stat(fullPath)
				if err != nil || info.IsDir() {
					continue
				}

				versionStr := strings.TrimPrefix(name, "libonnxruntime.so")
				if versionStr == "" {
					if bestLib == "" {
						bestLib = fullPath
					}
					continue
				}

				var v float64
				_, err = fmt.Sscanf(versionStr, "%f", &v)
				if err == nil && v > maxVersion {
					maxVersion = v
					bestLib = fullPath
				} else if err != nil && bestLib == "" {
					bestLib = fullPath
				}
			}
		}
	}

	if bestLib != "" {
		return bestLib, nil
	}
	return "", fmt.Errorf("ONNX runtime shared library not found")
}
