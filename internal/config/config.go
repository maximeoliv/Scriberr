package config

import (
	"crypto/rand"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"

	"scriberr/pkg/logger"

	"github.com/joho/godotenv"
)

// Config holds all configuration values
type Config struct {
	// Server configuration
	Port string
	Host string

	// Database configuration
	DatabasePath string

	// JWT configuration
	JWTSecret string

	// File storage
	UploadDir      string
	TranscriptsDir string
	TempDir        string

	// Python/WhisperX configuration
	WhisperXEnv string

	// Environment configuration
	Environment    string
	AllowedOrigins []string
	SecureCookies  bool // Explicit control over Secure flag (for HTTPS deployments)
	// OpenAI configuration
	OpenAIAPIKey  string
	OpenAIBaseURL string // OpenAI-compatible API base URL (default: https://api.openai.com/v1). Override to point at a self-hosted Whisper (faster-whisper-server, openedai-whisper, or any OpenAI-compatible /audio/transcriptions endpoint).

	// Hugging Face configuration
	HFToken string

	// Adapter filtering. If a list is non-empty, only adapters whose ID is in the list
	// are registered at startup; the others are skipped entirely (no model download,
	// no Python venv setup, no CPU spike). Empty list means "register everything"
	// (backward compatible).
	EnabledTranscriptionAdapters []string // comma-separated names in ENABLED_TRANSCRIPTION_ADAPTERS env var
	EnabledDiarizationAdapters   []string // comma-separated names in ENABLED_DIARIZATION_ADAPTERS env var
}

// adapterEnabled returns true if `name` is allowed by the (possibly empty) allow list.
// An empty list means "everything is enabled" (preserves prior behaviour).
func adapterEnabled(allow []string, name string) bool {
	if len(allow) == 0 {
		return true
	}
	for _, n := range allow {
		if strings.EqualFold(strings.TrimSpace(n), name) {
			return true
		}
	}
	return false
}

// IsTranscriptionAdapterEnabled tells the registry whether to register a given transcription adapter.
func (c *Config) IsTranscriptionAdapterEnabled(name string) bool {
	return adapterEnabled(c.EnabledTranscriptionAdapters, name)
}

// IsDiarizationAdapterEnabled tells the registry whether to register a given diarization adapter.
func (c *Config) IsDiarizationAdapterEnabled(name string) bool {
	return adapterEnabled(c.EnabledDiarizationAdapters, name)
}

// parseAdapterList parses a comma-separated env var into a trimmed, non-empty slice.
func parseAdapterList(raw string) []string {
	if raw == "" {
		return nil
	}
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if v := strings.TrimSpace(p); v != "" {
			out = append(out, v)
		}
	}
	return out
}

// Load loads configuration from environment variables and .env file
func Load() *Config {
	// Load .env file if it exists
	if err := godotenv.Load(); err != nil {
		logger.Debug("No .env file found, using system environment variables")
	}

	// Default SecureCookies to true in production, false otherwise
	defaultSecure := "false"
	if strings.ToLower(getEnv("APP_ENV", "development")) == "production" {
		defaultSecure = "true"
	}

	return &Config{
		Port:           getEnv("PORT", "8080"),
		Host:           getEnv("HOST", "0.0.0.0"),
		Environment:    getEnv("APP_ENV", "development"),
		AllowedOrigins: strings.Split(getEnv("ALLOWED_ORIGINS", "http://localhost:5173,http://localhost:8080"), ","),
		DatabasePath:   getEnv("DATABASE_PATH", "data/scriberr.db"),
		JWTSecret:      getJWTSecret(),
		UploadDir:      getEnv("UPLOAD_DIR", "data/uploads"),
		TranscriptsDir: getEnv("TRANSCRIPTS_DIR", "data/transcripts"),
		TempDir:        getEnv("TEMP_DIR", "data/temp"),
		WhisperXEnv:    getEnv("WHISPERX_ENV", "data/whisperx-env"),
		SecureCookies:  getEnv("SECURE_COOKIES", defaultSecure) == "true",
		OpenAIAPIKey:   getEnv("OPENAI_API_KEY", ""),
		OpenAIBaseURL:  strings.TrimRight(getEnv("OPENAI_BASE_URL", "https://api.openai.com/v1"), "/"),
		HFToken:        getEnv("HF_TOKEN", ""),

		EnabledTranscriptionAdapters: parseAdapterList(getEnv("ENABLED_TRANSCRIPTION_ADAPTERS", "")),
		EnabledDiarizationAdapters:   parseAdapterList(getEnv("ENABLED_DIARIZATION_ADAPTERS", "")),
	}
}

// IsProduction returns true if the environment is production
func (c *Config) IsProduction() bool {
	return strings.ToLower(c.Environment) == "production"
}

// getEnv gets an environment variable with a default value
func getEnv(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}

// getJWTSecret gets JWT secret from env or generates a secure random one
func getJWTSecret() string {
	if secret := os.Getenv("JWT_SECRET"); secret != "" {
		return secret
	}
	// Persist a dev secret across restarts to avoid invalidating tokens
	secretFile := getEnv("JWT_SECRET_FILE", "data/jwt_secret")
	if data, err := os.ReadFile(secretFile); err == nil && len(data) > 0 {
		return strings.TrimSpace(string(data))
	}
	// Generate a secure random JWT secret and persist it
	bytes := make([]byte, 32)
	if _, err := rand.Read(bytes); err != nil {
		logger.Warn("Could not generate secure JWT secret, using fallback", "error", err)
		return "fallback-jwt-secret-please-set-JWT_SECRET-env-var"
	}
	secret := hex.EncodeToString(bytes)
	// Ensure dir exists and write file (best-effort)
	_ = os.MkdirAll(filepath.Dir(secretFile), 0755)
	_ = os.WriteFile(secretFile, []byte(secret), 0600)
	logger.Debug("Generated persistent JWT secret", "path", secretFile)
	return secret
}
