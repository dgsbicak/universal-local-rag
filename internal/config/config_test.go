package config

import (
	"os"
	"testing"
)

func TestLoadFromEnv_DefaultValues(t *testing.T) {
	// Save existing values
	oldChunkSize := os.Getenv("CHUNK_SIZE")
	oldChunkOverlap := os.Getenv("CHUNK_OVERLAP")
	oldMinTokensPerChunk := os.Getenv("MIN_TOKENS_PER_CHUNK")
	oldModelPath := os.Getenv("MODEL_PATH")
	oldModelType := os.Getenv("MODEL_TYPE")
	oldMaxBatchSize := os.Getenv("MAX_BATCH_SIZE")
	oldModelDimensions := os.Getenv("MODEL_DIMENSIONS")
	oldMaxSeqLen := os.Getenv("MAX_SEQ_LEN")
	oldQueryInstruction := os.Getenv("QUERY_INSTRUCTION")
	oldPadToken := os.Getenv("PAD_TOKEN")
	oldUnkToken := os.Getenv("UNK_TOKEN")
	oldQdrantHost := os.Getenv("QDRANT_HOST")
	oldQdrantPort := os.Getenv("QDRANT_PORT")
	oldDatabaseName := os.Getenv("DATABASE_NAME")
	oldServerPort := os.Getenv("SERVER_PORT")
	oldTimeoutSeconds := os.Getenv("TIMEOUT_SECONDS")
	oldSupportedExtensions := os.Getenv("SUPPORTED_EXTENSIONS")
	oldMaxSearchLimit := os.Getenv("MAX_SEARCH_LIMIT")

	// Clear all env vars
	clearEnvVars()

	cfg, err := LoadFromEnv()
	if err != nil {
		t.Fatalf("LoadFromEnv failed: %v", err)
	}

	tests := []struct {
		name     string
		envVar   string
		expected any
	}{
		{"CHUNK_SIZE", "CHUNK_SIZE", 1024},
		{"CHUNK_OVERLAP", "CHUNK_OVERLAP", 128},
		{"MIN_TOKENS_PER_CHUNK", "MIN_TOKENS_PER_CHUNK", 64},
		{"MODEL_TYPE", "MODEL_TYPE", "bge"},
		{"MAX_BATCH_SIZE", "MAX_BATCH_SIZE", 10},
		{"MODEL_DIMENSIONS", "MODEL_DIMENSIONS", 384},
		{"MAX_SEQ_LEN", "MAX_SEQ_LEN", 512},
		{"QUERY_INSTRUCTION", "QUERY_INSTRUCTION", ""},
		{"PAD_TOKEN", "PAD_TOKEN", "[PAD]"},
		{"UNK_TOKEN", "UNK_TOKEN", "[UNK]"},
		{"QDRANT_HOST", "QDRANT_HOST", "localhost"},
		{"QDRANT_PORT", "QDRANT_PORT", 6334},
		{"DATABASE_NAME", "DATABASE_NAME", "embeddings"},
		{"SERVER_PORT", "SERVER_PORT", 22113},
		{"TIMEOUT_SECONDS", "TIMEOUT_SECONDS", 30},
		{"SUPPORTED_EXTENSIONS", "SUPPORTED_EXTENSIONS", []string{".md", ".txt", ".py", ".go", ".js", ".ts", ".json", ".rst", ".html"}},
		{"MAX_SEARCH_LIMIT", "MAX_SEARCH_LIMIT", 20},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			switch v := tt.expected.(type) {
			case int:
				if cfg.ChunkSize != v && cfg.ChunkOverlap != v && cfg.MinTokensPerChunk != v &&
					cfg.MaxBatchSize != v && cfg.ModelDimensions != v && cfg.MaxSeqLen != v &&
					cfg.QdrantPort != v && cfg.ServerPort != v && cfg.TimeoutSeconds != v &&
					cfg.MaxSearchLimit != v {
					t.Errorf("Expected value %d, got different config values", v)
				}
			case string:
				switch tt.name {
				case "MODEL_TYPE":
					if cfg.ModelType != v {
						t.Errorf("ModelType mismatch: expected %q, got %q", v, cfg.ModelType)
					}
				case "QUERY_INSTRUCTION":
					if cfg.QueryInstruction != v {
						t.Errorf("QueryInstruction mismatch: expected %q, got %q", v, cfg.QueryInstruction)
					}
				case "PAD_TOKEN":
					if cfg.PadToken != v {
						t.Errorf("PadToken mismatch: expected %q, got %q", v, cfg.PadToken)
					}
				case "UNK_TOKEN":
					if cfg.UnkToken != v {
						t.Errorf("UnkToken mismatch: expected %q, got %q", v, cfg.UnkToken)
					}
				case "QDRANT_HOST":
					if cfg.QdrantHost != v {
						t.Errorf("QdrantHost mismatch: expected %q, got %q", v, cfg.QdrantHost)
					}
				case "DATABASE_NAME":
					if cfg.DatabaseName != v {
						t.Errorf("DatabaseName mismatch: expected %q, got %q", v, cfg.DatabaseName)
					}
				default:
					t.Errorf("String value for unexpected key: %s", tt.name)
				}
			case []string:
				if len(cfg.SupportedExtensions) != len(v) {
					t.Errorf("SupportedExtensions length mismatch: expected %d, got %d", len(v), len(cfg.SupportedExtensions))
				} else {
					for i, exp := range v {
						if cfg.SupportedExtensions[i] != exp {
							t.Errorf("SupportedExtensions[%d]: expected %q, got %q", i, exp, cfg.SupportedExtensions[i])
						}
					}
				}
			}
		})
	}

	// Restore old values
	for _, old := range []string{oldChunkSize, oldChunkOverlap, oldMinTokensPerChunk, oldModelPath, oldModelType, oldMaxBatchSize, oldModelDimensions, oldMaxSeqLen, oldQueryInstruction, oldPadToken, oldUnkToken, oldQdrantHost, oldQdrantPort, oldDatabaseName, oldServerPort, oldTimeoutSeconds, oldSupportedExtensions, oldMaxSearchLimit} {
		if old != "" {
			os.Setenv("CHUNK_SIZE", oldChunkSize)
			os.Setenv("CHUNK_OVERLAP", oldChunkOverlap)
			os.Setenv("MIN_TOKENS_PER_CHUNK", oldMinTokensPerChunk)
			os.Setenv("MODEL_PATH", oldModelPath)
			os.Setenv("MODEL_TYPE", oldModelType)
			os.Setenv("MAX_BATCH_SIZE", oldMaxBatchSize)
			os.Setenv("MODEL_DIMENSIONS", oldModelDimensions)
			os.Setenv("MAX_SEQ_LEN", oldMaxSeqLen)
			os.Setenv("QUERY_INSTRUCTION", oldQueryInstruction)
			os.Setenv("PAD_TOKEN", oldPadToken)
			os.Setenv("UNK_TOKEN", oldUnkToken)
			os.Setenv("QDRANT_HOST", oldQdrantHost)
			os.Setenv("QDRANT_PORT", oldQdrantPort)
			os.Setenv("DATABASE_NAME", oldDatabaseName)
			os.Setenv("SERVER_PORT", oldServerPort)
			os.Setenv("TIMEOUT_SECONDS", oldTimeoutSeconds)
			os.Setenv("SUPPORTED_EXTENSIONS", oldSupportedExtensions)
			os.Setenv("MAX_SEARCH_LIMIT", oldMaxSearchLimit)
		}
	}
}

func clearEnvVars() {
	os.Unsetenv("CHUNK_SIZE")
	os.Unsetenv("CHUNK_OVERLAP")
	os.Unsetenv("MIN_TOKENS_PER_CHUNK")
	os.Unsetenv("MODEL_PATH")
	os.Unsetenv("MODEL_TYPE")
	os.Unsetenv("MAX_BATCH_SIZE")
	os.Unsetenv("MODEL_DIMENSIONS")
	os.Unsetenv("MAX_SEQ_LEN")
	os.Unsetenv("QUERY_INSTRUCTION")
	os.Unsetenv("PAD_TOKEN")
	os.Unsetenv("UNK_TOKEN")
	os.Unsetenv("POST_PROCESSING_TYPE")
	os.Unsetenv("QDRANT_HOST")
	os.Unsetenv("QDRANT_PORT")
	os.Unsetenv("DATABASE_NAME")
	os.Unsetenv("SERVER_PORT")
	os.Unsetenv("TIMEOUT_SECONDS")
	os.Unsetenv("SUPPORTED_EXTENSIONS")
	os.Unsetenv("MAX_SEARCH_LIMIT")
}

func TestGetEnvInt_ParseErrors(t *testing.T) {
	tests := []struct {
		name        string
		envValue    string
		expected    int
		description string
	}{
		{"ValidZero", "0", 0, "Zero value should parse"},
		{"ValidPositive", "12345", 12345, "Positive integer should parse"},
		{"InvalidString", "abc", 0, "Non-numeric string should return default"},
		{"EmptyString", "", 0, "Empty string should return default"},
		{"MixedContent", "123xyz456", 0, "Mixed content should fail to parse"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			os.Setenv("TEST_INT_VAR", tt.envValue)
			defer os.Unsetenv("TEST_INT_VAR")

			result := getEnvInt("TEST_INT_VAR", 0)
			if result != tt.expected {
				t.Errorf("%s: expected %d, got %d - %s", tt.name, tt.expected, result, tt.description)
			}
		})
	}
}

func TestHTTPAccessDefaultsToLoopback(t *testing.T) {
	t.Setenv("MCP_BIND_ADDRESS", "")
	t.Setenv("MCP_AUTH_TOKEN", "")
	config, err := LoadFromEnv()
	if err != nil {
		t.Fatalf("LoadFromEnv failed: %v", err)
	}
	if config.MCPBindAddress != "127.0.0.1" {
		t.Fatalf("expected loopback default, got %q", config.MCPBindAddress)
	}
	if err := config.ValidateHTTPAccess(); err != nil {
		t.Fatalf("loopback should not require a token: %v", err)
	}
}

func TestValidateHTTPAccessRequiresTokenOffLoopback(t *testing.T) {
	config := &Config{MCPBindAddress: "0.0.0.0"}
	if err := config.ValidateHTTPAccess(); err == nil {
		t.Fatal("expected non-loopback bind without a token to fail")
	}
	config.MCPAuthToken = "secret"
	if err := config.ValidateHTTPAccess(); err != nil {
		t.Fatalf("non-loopback bind with token should pass: %v", err)
	}
}

func TestGetEnvString(t *testing.T) {
	tests := []struct {
		name        string
		envValue    string
		expected    string
		description string
	}{
		{"Empty", "", "default_value", "Empty returns default"},
		{"SetToDefault", "[PAD]", "[PAD]", "Same as default"},
		{"SetToCustom", "custom_token", "custom_token", "Custom value returned"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			os.Setenv("TEST_STRING_VAR", tt.envValue)
			defer os.Unsetenv("TEST_STRING_VAR")

			result := getEnvString("TEST_STRING_VAR", "default_value")
			if result != tt.expected {
				t.Errorf("%s: expected %q, got %q - %s", tt.name, tt.expected, result, tt.description)
			}
		})
	}
}

func TestGetEnvStringSlice(t *testing.T) {
	tests := []struct {
		name        string
		envValue    string
		expected    []string
		description string
	}{
		{"Empty", "", []string{".md", ".txt"}, "Empty returns default slice"},
		{"SingleCommaSeparated", ".md,.txt,.py", []string{".md", ".txt", ".py"}, "Multiple comma-separated values"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			os.Setenv("TEST_STRING_SLICE_VAR", tt.envValue)
			defer os.Unsetenv("TEST_STRING_SLICE_VAR")

			result := getEnvStringSlice("TEST_STRING_SLICE_VAR", []string{".md", ".txt"})

			if len(result) != len(tt.expected) {
				t.Errorf("%s: expected %d items, got %d - %s", tt.name, len(tt.expected), len(result), tt.description)
				return
			}

			for i, exp := range tt.expected {
				if result[i] != exp {
					t.Errorf("%s: item[%d]: expected %q, got %q - %s", tt.name, i, exp, result[i], tt.description)
				}
			}
		})
	}
}

func TestConfigFlags_OverrideBehavior(t *testing.T) {
	cfg, err := LoadFromEnv()
	if err != nil {
		t.Fatalf("LoadFromEnv failed: %v", err)
	}

	oldChunkSize := cfg.ChunkSize
	oldChunkOverlap := cfg.ChunkOverlap

	flags := ConfigFlags{
		ChunkSize:    512,
		ChunkOverlap: 64,
	}

	newCfg, err := cfg.LoadFromFlags(flags)
	if err != nil {
		t.Fatalf("LoadFromFlags failed: %v", err)
	}

	if newCfg.ChunkSize != 512 {
		t.Errorf("Expected ChunkSize=512 after flags, got %d", newCfg.ChunkSize)
	}
	if newCfg.ChunkOverlap != 64 {
		t.Errorf("Expected ChunkOverlap=64 after flags, got %d", newCfg.ChunkOverlap)
	}

	if newCfg.ModelType != cfg.ModelType {
		t.Errorf("ModelType should not change: expected %q, got %q", cfg.ModelType, newCfg.ModelType)
	}

	cfg.ChunkSize = oldChunkSize
	cfg.ChunkOverlap = oldChunkOverlap
}

func TestLoadFromEnv_WithEnvVars(t *testing.T) {
	oldValues := make(map[string]string)
	envVars := []string{
		"CHUNK_SIZE", "CHUNK_OVERLAP", "MIN_TOKENS_PER_CHUNK", "MODEL_TYPE",
		"MAX_BATCH_SIZE", "MODEL_DIMENSIONS", "MAX_SEQ_LEN", "QDRANT_PORT",
	}

	for _, varName := range envVars {
		if val, ok := os.LookupEnv(varName); ok {
			oldValues[varName] = val
		}
	}

	os.Setenv("CHUNK_SIZE", "2048")
	os.Setenv("MODEL_TYPE", "ultrabert")
	os.Setenv("MAX_BATCH_SIZE", "50")
	defer func() {
		for name, val := range oldValues {
			os.Setenv(name, val)
		}
		for _, name := range envVars {
			if _, exists := os.LookupEnv(name); !exists {
				os.Unsetenv(name)
			}
		}
	}()

	cfg, err := LoadFromEnv()
	if err != nil {
		t.Fatalf("LoadFromEnv failed: %v", err)
	}

	if cfg.ChunkSize != 2048 {
		t.Errorf("Expected ChunkSize=2048, got %d", cfg.ChunkSize)
	}
	if cfg.ModelType != "ultrabert" {
		t.Errorf("Expected ModelType='ultrabert', got %q", cfg.ModelType)
	}
	if cfg.MaxBatchSize != 50 {
		t.Errorf("Expected MaxBatchSize=50, got %d", cfg.MaxBatchSize)
	}
}

func TestConfigFlags_EmptyDoesNotOverride(t *testing.T) {
	cfg, err := LoadFromEnv()
	if err != nil {
		t.Fatalf("LoadFromEnv failed: %v", err)
	}

	oldChunkSize := cfg.ChunkSize
	oldModelType := cfg.ModelType

	flags := ConfigFlags{
		ChunkSize: 0, // Should not override
	}

	newCfg, err := cfg.LoadFromFlags(flags)
	if err != nil {
		t.Fatalf("LoadFromFlags failed: %v", err)
	}

	if newCfg.ChunkSize != oldChunkSize {
		t.Errorf("ChunkSize=0 should not override: expected %d, got %d", oldChunkSize, newCfg.ChunkSize)
	}
	if newCfg.ModelType != oldModelType {
		t.Errorf("ModelType should remain unchanged when flag omitted")
	}

	cfg.ChunkSize = oldChunkSize
}
