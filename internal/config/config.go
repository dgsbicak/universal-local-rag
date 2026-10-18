// Package config provides configuration loading and management for local-rag-mcp.
package config

import (
	"fmt"
	"os"
	"strconv"
)

// Config holds all application configuration options.
type Config struct {
	// Chunker settings
	ChunkSize         int
	ChunkOverlap      int
	MinTokensPerChunk int

	// Embedder settings
	ModelPath       string
	MaxBatchSize    int
	ModelDimensions int

	// Storage settings
	QdrantHost   string
	QdrantPort   int
	DatabaseName string

	// Server settings
	ServerPort     int
	TimeoutSeconds int
}

// LoadFromEnv loads configuration from environment variables.
func LoadFromEnv() (*Config, error) {
	return &Config{
		ChunkSize:         getEnvInt("CHUNK_SIZE", 1024),
		ChunkOverlap:      getEnvInt("CHUNK_OVERLAP", 128),
		MinTokensPerChunk: getEnvInt("MIN_TOKENS_PER_CHUNK", 64),

		ModelPath:       getEnvString("MODEL_PATH", fmt.Sprintf("%s/.cache/universal-local-rag/models/bge-small-en-v1.5", os.Getenv("HOME"))),
		MaxBatchSize:    getEnvInt("MAX_BATCH_SIZE", 10),
		ModelDimensions: getEnvInt("MODEL_DIMENSIONS", 384),

		QdrantHost:   getEnvString("QDRANT_HOST", "localhost"),
		QdrantPort:   getEnvInt("QDRANT_PORT", 6334),
		DatabaseName: getEnvString("DATABASE_NAME", "embeddings"),

		ServerPort:     getEnvInt("SERVER_PORT", 8080),
		TimeoutSeconds: getEnvInt("TIMEOUT_SECONDS", 30),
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
