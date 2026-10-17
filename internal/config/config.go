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

	// Embedder settings
	ModelPath       string `env:"MODEL_PATH" envDefault:"./models/all-MiniLM-L6-v2.onnx"`
	MaxBatchSize    int    `env:"MAX_BATCH_SIZE" envDefault:"10"`

	// Storage settings
	QdrantHost   string `env:"QDRANT_HOST" envDefault:"localhost"`
	QdrantPort   int    `env:"QDRANT_PORT" envDefault:"6334"`
}

// LoadFromEnv loads configuration from environment variables.
func LoadFromEnv() (*Config, error) {
	return &Config{
		ChunkSize:         getEnvInt("CHUNK_SIZE", 1024),
		ChunkOverlap:      getEnvInt("CHUNK_OVERLAP", 128),

		ModelPath:       getEnvString("MODEL_PATH", "./models/all-MiniLM-L6-v2.onnx"),
		MaxBatchSize:    getEnvInt("MAX_BATCH_SIZE", 10),

		QdrantHost:   getEnvString("QDRANT_HOST", "localhost"),
		QdrantPort:   getEnvInt("QDRANT_PORT", 6334),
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
