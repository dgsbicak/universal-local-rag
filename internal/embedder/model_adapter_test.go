package embedder

import (
	"strings"
	"testing"

	"local-rag-mcp/internal/config"
)

func TestNewModelAdapter(t *testing.T) {
	tests := []struct {
		modelType string
		wantName  string
		wantError bool
	}{
		{modelType: "bge", wantName: "bge"},
		{modelType: " UltraBERT ", wantName: "ultrabert"},
		{modelType: "unknown", wantError: true},
	}

	for _, tt := range tests {
		t.Run(tt.modelType, func(t *testing.T) {
			adapter, err := newModelAdapter(tt.modelType)
			if tt.wantError {
				if err == nil {
					t.Fatal("expected an unsupported model error")
				}
				return
			}
			if err != nil {
				t.Fatalf("newModelAdapter() error = %v", err)
			}
			if adapter.Name() != tt.wantName {
				t.Fatalf("adapter name = %q, want %q", adapter.Name(), tt.wantName)
			}
		})
	}
}

func TestModelAdaptersFormatQueries(t *testing.T) {
	query := "Where is the artifact?"
	tests := []struct {
		modelType string
		want      string
	}{
		{modelType: "bge", want: "Represent this sentence for searching relevant passages: " + query},
		{modelType: "ultrabert", want: "Instruct: Given a question, retrieve passages that answer the question\nQuery: " + query},
	}

	for _, tt := range tests {
		t.Run(tt.modelType, func(t *testing.T) {
			adapter, err := newModelAdapter(tt.modelType)
			if err != nil {
				t.Fatal(err)
			}
			if got := adapter.FormatQuery(query, ""); got != tt.want {
				t.Fatalf("FormatQuery() = %q, want %q", got, tt.want)
			}
			if got := adapter.FormatQuery(query, "custom: "); got != "custom: "+query {
				t.Fatalf("custom instruction was not applied: %q", got)
			}
		})
	}
}

func TestUltraBERTRequires768Dimensions(t *testing.T) {
	adapter := ultraBERTAdapter{}
	_, err := adapter.NewTokenizer(&config.Config{ModelDimensions: 384})
	if err == nil || !strings.Contains(err.Error(), "requires 768 model dimensions") {
		t.Fatalf("NewTokenizer() error = %v, want dimension validation error", err)
	}
}

func TestModelSpecificDefaultPooling(t *testing.T) {
	tests := []struct {
		adapter modelAdapter
		want    PostProcessor
	}{
		{adapter: bgeAdapter{}, want: &ClsPoolingPostProcessor{}},
		{adapter: ultraBERTAdapter{}, want: &ClsPoolingPostProcessor{}},
	}

	for _, tt := range tests {
		processor, err := tt.adapter.PostProcessor("")
		if err != nil {
			t.Fatalf("PostProcessor() error = %v", err)
		}
		switch tt.want.(type) {
		case *ClsPoolingPostProcessor:
			if _, ok := processor.(*ClsPoolingPostProcessor); !ok {
				t.Fatalf("%s default pooling = %T, want CLS", tt.adapter.Name(), processor)
			}
		}
	}
}

func TestNormalizeEmbeddings(t *testing.T) {
	embeddings := [][]float32{{3, 4}, {0, 0}}
	normalizeEmbeddings(embeddings)

	if embeddings[0][0] != 0.6 || embeddings[0][1] != 0.8 {
		t.Fatalf("normalized vector = %v, want [0.6 0.8]", embeddings[0])
	}
	if embeddings[1][0] != 0 || embeddings[1][1] != 0 {
		t.Fatalf("zero vector changed during normalization: %v", embeddings[1])
	}
}
