package embedder

import (
	"fmt"
	"strings"

	"local-rag-mcp/internal/config"
	"local-rag-mcp/internal/tokenizer"
)

type textTokenizer interface {
	Encode(text string, addSpecial bool) ([]int64, []int64, []int64)
}

// modelAdapter contains the behavior that differs between embedding model families.
type modelAdapter interface {
	Name() string
	NewTokenizer(cfg *config.Config) (textTokenizer, error)
	FormatQuery(query, instruction string) string
	PostProcessor(override string) (PostProcessor, error)
	UsesTokenTypeIDs() bool
}

type modelAdapterFactory func() modelAdapter

var modelAdapters = map[string]modelAdapterFactory{
	"bge":       func() modelAdapter { return bgeAdapter{} },
	"ultrabert": func() modelAdapter { return ultraBERTAdapter{} },
}

func newModelAdapter(modelType string) (modelAdapter, error) {
	factory, ok := modelAdapters[strings.ToLower(strings.TrimSpace(modelType))]
	if !ok {
		return nil, fmt.Errorf("unsupported model type %q (supported: bge, ultrabert)", modelType)
	}
	return factory(), nil
}

type bgeAdapter struct{}

func (bgeAdapter) Name() string { return "bge" }

func (bgeAdapter) NewTokenizer(cfg *config.Config) (textTokenizer, error) {
	return tokenizer.NewFromVocabFile(cfg.TokenizerVocabPath, cfg.MaxSeqLen, cfg.PadToken, cfg.UnkToken, "bge")
}

func (bgeAdapter) FormatQuery(query, instruction string) string {
	if instruction == "" {
		instruction = "Represent this sentence for searching relevant passages: "
	}
	return instruction + query
}

func (bgeAdapter) PostProcessor(override string) (PostProcessor, error) {
	return selectPostProcessor(override, "cls")
}

func (bgeAdapter) UsesTokenTypeIDs() bool { return false }

type ultraBERTAdapter struct{}

func (ultraBERTAdapter) Name() string { return "ultrabert" }

func (ultraBERTAdapter) NewTokenizer(cfg *config.Config) (textTokenizer, error) {
	if cfg.ModelDimensions != 768 {
		return nil, fmt.Errorf("ultrabert requires 768 model dimensions, got %d", cfg.ModelDimensions)
	}
	return tokenizer.NewFromVocabFile(cfg.TokenizerVocabPath, cfg.MaxSeqLen, cfg.PadToken, cfg.UnkToken, "ultrabert")
}

func (ultraBERTAdapter) FormatQuery(query, instruction string) string {
	if instruction == "" {
		instruction = "Instruct: Given a question, retrieve passages that answer the question\nQuery: "
	}
	return instruction + query
}

func (ultraBERTAdapter) PostProcessor(override string) (PostProcessor, error) {
	return selectPostProcessor(override, "cls")
}

func (ultraBERTAdapter) UsesTokenTypeIDs() bool { return false }

func selectPostProcessor(override, defaultType string) (PostProcessor, error) {
	if override == "" {
		override = defaultType
	}
	switch strings.ToLower(strings.TrimSpace(override)) {
	case "mean":
		return &MeanPoolingPostProcessor{}, nil
	case "cls":
		return &ClsPoolingPostProcessor{}, nil
	default:
		return nil, fmt.Errorf("unsupported post-processing type %q (supported: mean, cls)", override)
	}
}
