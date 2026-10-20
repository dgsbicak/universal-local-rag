package config

import (
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"

	"github.com/joho/godotenv"
)

// Config holds all application configuration options.
type Config struct {
	// Chunker settings
	ChunkSize         int
	ChunkOverlap      int
	MinTokensPerChunk int

	// Embedder settings
	ModelPath          string
	ModelType          string // "bge", "ultrabert"
	MaxBatchSize       int
	ModelDimensions    int
	MaxSeqLen          int
	QueryInstruction   string
	PadToken           string
	UnkToken           string
	TokenizerVocabPath string
	ModelInputNames    []string
	ModelOutputNames   []string
	PostProcessingType string

	// Storage settings
	QdrantHost   string
	QdrantPort   int
	DatabaseName string
	StorageType  string // "qdrant", "fake"

	// Server settings
	MCPBindAddress string
	MCPAuthToken   string
	ServerPort     int
	TimeoutSeconds int

	// Memory settings
	MaxStoreChars int

	// Search/Indexing settings
	SupportedExtensions []string
	MaxSearchLimit      int
}

// LoadFromEnv loads configuration from environment variables, optionally from a .env file.
func LoadFromEnv() (*Config, error) {
	// Attempt to load .env file; if it doesn't exist, we just proceed with existing env vars.
	// We use Overload instead of Load so that .env values take precedence over existing shell env vars.
	_ = godotenv.Overload()

	return &Config{
		ChunkSize:         getEnvInt("CHUNK_SIZE", 1024),
		ChunkOverlap:      getEnvInt("CHUNK_OVERLAP", 128),
		MinTokensPerChunk: getEnvInt("MIN_TOKENS_PER_CHUNK", 64),

		ModelPath:          getEnvString("MODEL_PATH", ""),
		ModelType:          getEnvString("MODEL_TYPE", "bge"),
		MaxBatchSize:       getEnvInt("MAX_BATCH_SIZE", 10),
		ModelDimensions:    getEnvInt("MODEL_DIMENSIONS", 384),
		MaxSeqLen:          getEnvInt("MAX_SEQ_LEN", 512),
		QueryInstruction:   getEnvString("QUERY_INSTRUCTION", ""),
		PadToken:           getEnvString("PAD_TOKEN", "[PAD]"),
		UnkToken:           getEnvString("UNK_TOKEN", "[UNK]"),
		TokenizerVocabPath: getEnvString("TOKENIZER_VOCAB_PATH", ""),
		ModelInputNames:    getEnvStringSlice("MODEL_INPUT_NAMES", []string{"input_ids", "attention_mask"}),
		ModelOutputNames:   getEnvStringSlice("MODEL_OUTPUT_NAMES", []string{"last_hidden_state"}),
		PostProcessingType: getEnvString("POST_PROCESSING_TYPE", ""),

		QdrantHost:   getEnvString("QDRANT_HOST", "localhost"),
		QdrantPort:   getEnvInt("QDRANT_PORT", 6334),
		DatabaseName: getEnvString("DATABASE_NAME", "embeddings"),
		StorageType:  getEnvString("STORAGE_TYPE", "fake"),

		ServerPort:     getEnvInt("SERVER_PORT", 22113),
		MCPBindAddress: getEnvString("MCP_BIND_ADDRESS", "127.0.0.1"),
		MCPAuthToken:   getEnvString("MCP_AUTH_TOKEN", ""),
		TimeoutSeconds: getEnvInt("TIMEOUT_SECONDS", 30),

		MaxStoreChars: getEnvInt("MAX_STORE_CHARS", 100000),

		SupportedExtensions: getEnvStringSlice("SUPPORTED_EXTENSIONS", []string{".md", ".txt", ".py", ".go", ".js", ".ts", ".json", ".rst", ".html"}),
		MaxSearchLimit:      getEnvInt("MAX_SEARCH_LIMIT", 20),
	}, nil
}

// ValidateHTTPAccess checks the security requirements for HTTP transports.
func (c *Config) ValidateHTTPAccess() error {
	address := strings.TrimSpace(c.MCPBindAddress)
	if address == "" {
		return fmt.Errorf("MCP_BIND_ADDRESS must not be empty")
	}

	if isLoopbackAddress(address) {
		return nil
	}
	if strings.TrimSpace(c.MCPAuthToken) == "" {
		return fmt.Errorf("MCP_AUTH_TOKEN is required when MCP_BIND_ADDRESS %q is not loopback", address)
	}
	return nil
}

func isLoopbackAddress(address string) bool {
	if strings.EqualFold(address, "localhost") {
		return true
	}
	ip := net.ParseIP(strings.Trim(address, "[]"))
	return ip != nil && ip.IsLoopback()
}

// LoadFromFlags loads configuration from CLI flags and overrides env vars.
func (c *Config) LoadFromFlags(flags ConfigFlags) (*Config, error) {
	if flags.ChunkSize != 0 {
		c.ChunkSize = flags.ChunkSize
	}
	if flags.ChunkOverlap != 0 {
		c.ChunkOverlap = flags.ChunkOverlap
	}
	// Additional flag handling...
	return c, nil
}

type ConfigFlags struct {
	ChunkSize    int
	ChunkOverlap int
	ModelPath    string
}

func getEnvInt(key string, defaultValue int) int {
	val := os.Getenv(key)
	if val == "" {
		return defaultValue
	}
	i, err := strconv.Atoi(val)
	if err != nil {
		return defaultValue
	}
	return i
}

func getEnvString(key string, defaultValue string) string {
	val := os.Getenv(key)
	if val == "" {
		return defaultValue
	}
	return val
}

func getEnvStringSlice(key string, defaultVals []string) []string {
	val := os.Getenv(key)
	if val == "" {
		return defaultVals
	}
	return strings.Split(val, ",")
}
