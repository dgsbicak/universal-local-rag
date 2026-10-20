package embedder

import (
	"context"
	"fmt"
	"log"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync"

	onnxruntime "github.com/yalue/onnxruntime_go"
	"local-rag-mcp/internal/config"
	"local-rag-mcp/internal/tokenizer"
)

var (
	initOnce sync.Once
	initErr  error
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
		copy(embedding, data[i*seqLen*dim:i*seqLen*dim+dim])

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
	initOnce.Do(func() {
		lib, err := findOnnxLib()
		if err != nil {
			initErr = fmt.Errorf("failed to find ONNX runtime library: %w", err)
			return
		}

		log.Printf("Resolved ONNX runtime library: %s", lib)
		onnxruntime.SetSharedLibraryPath(lib)

		err = onnxruntime.InitializeEnvironment()
		if err != nil {
			errMsg := err.Error()
			if !strings.Contains(errMsg, "already initialized") && !strings.Contains(errMsg, "initialized") {
				initErr = fmt.Errorf("failed to initialize ONNX runtime: %w", err)
				return
			}
		}
		log.Printf("ONNX runtime version: %s", onnxruntime.GetVersion())
	})

	if initErr != nil {
		return nil, initErr
	}

	tokenizer, err := tokenizer.NewFromVocabFile(cfg.TokenizerVocabPath, cfg.MaxSeqLen, cfg.PadToken, cfg.UnkToken, cfg.ModelType)
	if err != nil {
		return nil, fmt.Errorf("failed to create tokenizer: %w", err)
	}

	session, err := onnxruntime.NewDynamicAdvancedSession(cfg.ModelPath, cfg.ModelInputNames, cfg.ModelOutputNames, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create ONNX session: %w", err)
	}

	var postProcessor PostProcessor
	switch cfg.PostProcessingType {
	case "mean":
		postProcessor = &MeanPoolingPostProcessor{}
	case "cls":
		postProcessor = &ClsPoolingPostProcessor{}
	default:
		return nil, fmt.Errorf("unsupported post-processing type: %s", cfg.PostProcessingType)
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
	if len(texts) > e.batchSize {
		return nil, fmt.Errorf("input size %d exceeds batch size %d", len(texts), e.batchSize)
	}

	inputIDsList := make([][]int64, 0, len(texts))
	attentionMaskList := make([][]int64, 0, len(texts))
	tokenTypeIDsList := make([][]int64, 0, len(texts))

	for _, text := range texts {
		ids, mask, types := e.tokenizer.Encode(text, true)
		inputIDsList = append(inputIDsList, ids)
		attentionMaskList = append(attentionMaskList, mask)
		tokenTypeIDsList = append(tokenTypeIDsList, types)
	}

	numTexts := len(texts)
	inputIDTensor, err := onnxruntime.NewTensor([]int64{int64(numTexts), int64(e.maxSeqLen)}, flattenInt64(inputIDsList, numTexts, e.maxSeqLen))
	if err != nil {
		return nil, fmt.Errorf("failed to create input_ids tensor: %w", err)
	}
	defer inputIDTensor.Destroy()

	attentionMaskTensor, err := onnxruntime.NewTensor([]int64{int64(numTexts), int64(e.maxSeqLen)}, flattenInt64(attentionMaskList, numTexts, e.maxSeqLen))
	if err != nil {
		return nil, fmt.Errorf("failed to create attention_mask tensor: %w", err)
	}
	defer attentionMaskTensor.Destroy()

	var typeIDTensor *onnxruntime.Tensor[int64]
if e.modelType != "ultrabert" && e.modelType != "bge" {
		typeIDTensor, err = onnxruntime.NewTensor([]int64{int64(numTexts), int64(e.maxSeqLen)}, flattenInt64(tokenTypeIDsList, numTexts, e.maxSeqLen))
		if err != nil {
			return nil, fmt.Errorf("failed to create token_type_ids tensor: %w", err)
		}
		defer typeIDTensor.Destroy()
	}

	outputDataShape := []int64{int64(numTexts), int64(e.maxSeqLen), int64(e.modelDimensions)}
	outputData := make([]float32, numTexts*e.maxSeqLen*e.modelDimensions)
	outputTensor, err := onnxruntime.NewTensor[float32](outputDataShape, outputData)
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
if e.modelType != "ultrabert" && e.modelType != "bge" {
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

	attentionMaskFlat := flattenInt64(attentionMaskList, numTexts, e.maxSeqLen)
	return e.postProcessor.Process(outputTensor.GetData(), numTexts, e.maxSeqLen, e.modelDimensions, attentionMaskFlat), nil
}



func (e *onnxEmbedder) EmbedQuery(ctx context.Context, query string) ([]float32, error) {
	q := query
	if strings.ToLower(e.modelType) == "bge" && e.queryInstruction != "" {
		q = e.queryInstruction + query
	}
	embeddings, err := e.EmbedText(ctx, []string{q})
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

	execPath, err := os.Executable()
	if err == nil {
		binDir := filepath.Dir(execPath)
		potentialLibs := []string{
			filepath.Join(binDir, "..", "lib", "onnxruntime.so"),
			filepath.Join(binDir, "..", "lib", "libonnxruntime.so.1"),
			filepath.Join(binDir, "..", "lib", "libonnxruntime.so"),
			filepath.Join(".", "lib", "onnxruntime.so"),
			filepath.Join(".", "lib", "libonnxruntime.so.1"),
			filepath.Join(".", "lib", "libonnxruntime.so"),
		}

		for _, p := range potentialLibs {
			if info, err := os.Stat(p); err == nil && !info.IsDir() {
				return p, nil
			}
		}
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

