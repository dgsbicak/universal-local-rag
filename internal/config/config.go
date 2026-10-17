// Package config provides configuration loading and management for local-rag-mcp.
package config

import (
	"os"
	"strconv"
)

// Config holds all application configuration options.
type Config struct {
	// Chunker settings
	ChunkSize         int `env:"CHUNK_SIZE" envDefault:"1024"`   // Size of text chunks in bytes
	ChunkOverlap      int `env:"CHUNK_OVERLAP" envDefault:"128"` // Overlap between consecutive chunks
	MinTokensPerChunk int `env:"MIN_TOKENS_PER_CHUNK" envDefault:"64"`

	// Embedder settings
	ModelPath       string `env:"MODEL_PATH" envDefault:"./models/all-MiniLM-L6-v2.onnx"`
	ModelDimensions int    `env:"MODEL_DIMENSIONS" envDefault:"384"`
	MaxBatchSize    int    `env:"MAX_BATCH_SIZE" envDefault:"10"`

	// Storage settings
	DatabaseName string `env:"DATABASE_NAME" envDefault:"local-rag"`
	QdrantHost   string `env:"QDRANT_HOST" envDefault:"localhost"`
	QdrantPort   int    `env:"QDRANT_PORT" envDefault:"6334"`
	DatabasePath string `env:"DATABASE_PATH" envDefault:"./data"`

	// MCP server settings
	ServerPort int `env:"SERVER_PORT" envDefault:"8080"`
	Timeout    int `env:"TIMEOUT" envDefault:"30"`
}

// LoadFromEnv loads configuration from environment variables.
func LoadFromEnv() (*Config, error) {
	return &Config{
		ChunkSize:         getEnvInt("CHUNK_SIZE", 1024),
		ChunkOverlap:      getEnvInt("CHUNK_OVERLAP", 128),
		MinTokensPerChunk: getEnvInt("MIN_TOKENS_PER_CHUNK", 64),

		ModelPath:       getEnvString("MODEL_PATH", "./models/all-MiniLM-L6-v2.onnx"),
		ModelDimensions: getEnvInt("MODEL_DIMENSIONS", 384),
		MaxBatchSize:    getEnvInt("MAX_BATCH_SIZE", 10),

		DatabaseName: getEnvString("DATABASE_NAME", "local-rag"),
		QdrantHost:   getEnvString("QDRANT_HOST", "localhost"),
		QdrantPort:   getEnvInt("QDRANT_PORT", 6334),
		DatabasePath: getEnvString("DATABASE_PATH", "./data"),

		ServerPort: getEnvInt("SERVER_PORT", 8080),
		Timeout:    getEnvInt("TIMEOUT", 30),
	}, nil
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

// ConfigFlags represents CLI flag values.
type ConfigFlags struct {
	ChunkSize    int
	ChunkOverlap int
	ModelPath    string
	ServerPort   int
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
