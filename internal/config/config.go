package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/joho/godotenv"
)

// Config holds the application configuration loaded from environment variables.
type Config struct {
	AppEnv             string
	Port               int
	UploadDir          string
	CORSAllowedOrigins []string
	DB                 DBConfig
	JWT                JWTConfig
	Extraction         ExtractionConfig
}

// ExtractionConfig holds OpenAI and AI document extraction settings.
type ExtractionConfig struct {
	// OpenAIAPIKey is optional: without it the API still runs, but extractions fail with "ai_unavailable".
	OpenAIAPIKey string
	OpenAIModel  string
	// ReasoningEffort is passed to the model ("none", "low", "medium", ...). Copying numbers
	// from a document needs little reasoning, so "low" keeps it fast and cheap.
	ReasoningEffort string
	MaxFileMB       int
	MaxConcurrent   int
	// MaxInputChars caps plain-text documents (CSV/TXT).
	MaxInputChars int
	// MaxPDFPages caps how many pages a PDF may have, to keep cost per document bounded.
	MaxPDFPages int
	// AITimeout is the timeout for a single OpenAI request. Long documents need more time.
	AITimeout time.Duration
	DraftTTL  time.Duration
}

// JWTConfig holds JWT signing and validation settings.
type JWTConfig struct {
	Secret         string
	Issuer         string
	AccessTokenTTL time.Duration
}

// DBConfig holds PostgreSQL connection and pool settings.
type DBConfig struct {
	Host            string
	Port            string
	Database        string
	Username        string
	Password        string
	Schema          string
	SSLMode         string
	MaxOpenConns    int
	MaxIdleConns    int
	ConnMaxLifetime time.Duration
}

// ConnString returns a PostgreSQL DSN built from the DBConfig.
func (c DBConfig) ConnString() string {
	schema := c.Schema
	if schema == "" {
		schema = "public"
	}
	sslMode := c.SSLMode
	if sslMode == "" {
		sslMode = "disable"
	}
	return fmt.Sprintf(
		"postgres://%s:%s@%s:%s/%s?sslmode=%s&search_path=%s",
		c.Username, c.Password, c.Host, c.Port, c.Database, sslMode, schema,
	)
}

// Load reads configuration from an optional .env file and environment variables.
func Load() (Config, error) {
	// Ignore missing .env so container/cloud environments using real env vars work cleanly.
	_ = godotenv.Load()

	port, err := getEnvInt("PORT", 8080)
	if err != nil {
		return Config{}, fmt.Errorf("invalid PORT: %w", err)
	}
	if port < 1 || port > 65535 {
		return Config{}, fmt.Errorf("PORT must be between 1 and 65535, got %d", port)
	}

	maxOpenConns, err := getEnvInt("DB_MAX_OPEN_CONNS", 25)
	if err != nil {
		return Config{}, fmt.Errorf("invalid DB_MAX_OPEN_CONNS: %w", err)
	}
	maxIdleConns, err := getEnvInt("DB_MAX_IDLE_CONNS", 25)
	if err != nil {
		return Config{}, fmt.Errorf("invalid DB_MAX_IDLE_CONNS: %w", err)
	}
	connMaxLifetime, err := getEnvDuration("DB_CONN_MAX_LIFETIME", 5*time.Minute)
	if err != nil {
		return Config{}, fmt.Errorf("invalid DB_CONN_MAX_LIFETIME: %w", err)
	}
	accessTokenTTL, err := getEnvDuration("JWT_ACCESS_TOKEN_TTL", 24*time.Hour)
	if err != nil {
		return Config{}, fmt.Errorf("invalid JWT_ACCESS_TOKEN_TTL: %w", err)
	}
	if accessTokenTTL <= 0 {
		return Config{}, fmt.Errorf("JWT_ACCESS_TOKEN_TTL must be positive, got %s", accessTokenTTL)
	}
	extraction, err := loadExtractionConfig()
	if err != nil {
		return Config{}, err
	}

	cfg := Config{
		AppEnv:             getEnv("APP_ENV", "development"),
		Port:               port,
		UploadDir:          getEnv("UPLOAD_DIR", "./uploads"),
		CORSAllowedOrigins: parseCSV(getEnv("CORS_ALLOWED_ORIGINS", "http://localhost:3000")),
		DB: DBConfig{
			Host:            os.Getenv("DB_HOST"),
			Port:            getEnv("DB_PORT", "5432"),
			Database:        os.Getenv("DB_DATABASE"),
			Username:        os.Getenv("DB_USERNAME"),
			Password:        os.Getenv("DB_PASSWORD"),
			Schema:          getEnv("DB_SCHEMA", "public"),
			SSLMode:         getEnv("DB_SSL_MODE", "disable"),
			MaxOpenConns:    maxOpenConns,
			MaxIdleConns:    maxIdleConns,
			ConnMaxLifetime: connMaxLifetime,
		},
		JWT: JWTConfig{
			Secret:         os.Getenv("JWT_SECRET"),
			Issuer:         getEnv("JWT_ISSUER", "dyva-fin-be"),
			AccessTokenTTL: accessTokenTTL,
		},
		Extraction: extraction,
	}

	if err := cfg.validate(); err != nil {
		return Config{}, err
	}

	return cfg, nil
}

func (c Config) validate() error {
	var missing []string
	if c.DB.Host == "" {
		missing = append(missing, "DB_HOST")
	}
	if c.DB.Database == "" {
		missing = append(missing, "DB_DATABASE")
	}
	if c.DB.Username == "" {
		missing = append(missing, "DB_USERNAME")
	}
	if c.DB.Password == "" {
		missing = append(missing, "DB_PASSWORD")
	}
	if c.JWT.Secret == "" {
		missing = append(missing, "JWT_SECRET")
	}
	if len(missing) > 0 {
		return errors.New("missing required environment variables: " + strings.Join(missing, ", "))
	}
	return nil
}

func loadExtractionConfig() (ExtractionConfig, error) {
	maxFileMB, err := getEnvInt("EXTRACTION_MAX_FILE_MB", 20)
	if err != nil {
		return ExtractionConfig{}, fmt.Errorf("invalid EXTRACTION_MAX_FILE_MB: %w", err)
	}
	maxConcurrent, err := getEnvInt("EXTRACTION_MAX_CONCURRENT", 2)
	if err != nil {
		return ExtractionConfig{}, fmt.Errorf("invalid EXTRACTION_MAX_CONCURRENT: %w", err)
	}
	maxInputChars, err := getEnvInt("EXTRACTION_MAX_INPUT_CHARS", 120000)
	if err != nil {
		return ExtractionConfig{}, fmt.Errorf("invalid EXTRACTION_MAX_INPUT_CHARS: %w", err)
	}
	maxPDFPages, err := getEnvInt("EXTRACTION_MAX_PDF_PAGES", 80)
	if err != nil {
		return ExtractionConfig{}, fmt.Errorf("invalid EXTRACTION_MAX_PDF_PAGES: %w", err)
	}
	aiTimeout, err := getEnvDuration("EXTRACTION_AI_TIMEOUT", 180*time.Second)
	if err != nil {
		return ExtractionConfig{}, fmt.Errorf("invalid EXTRACTION_AI_TIMEOUT: %w", err)
	}
	draftTTL, err := getEnvDuration("EXTRACTION_DRAFT_TTL", 24*time.Hour)
	if err != nil {
		return ExtractionConfig{}, fmt.Errorf("invalid EXTRACTION_DRAFT_TTL: %w", err)
	}

	cfg := ExtractionConfig{
		OpenAIAPIKey:    os.Getenv("OPENAI_API_KEY"),
		OpenAIModel:     getEnv("OPENAI_MODEL", "gpt-6-luna"),
		ReasoningEffort: getEnv("OPENAI_REASONING_EFFORT", "low"),
		MaxFileMB:       maxFileMB,
		MaxConcurrent:   maxConcurrent,
		MaxInputChars:   maxInputChars,
		MaxPDFPages:     maxPDFPages,
		AITimeout:       aiTimeout,
		DraftTTL:        draftTTL,
	}
	positive := []struct {
		name  string
		value int64
	}{
		{"EXTRACTION_MAX_FILE_MB", int64(cfg.MaxFileMB)},
		{"EXTRACTION_MAX_CONCURRENT", int64(cfg.MaxConcurrent)},
		{"EXTRACTION_MAX_INPUT_CHARS", int64(cfg.MaxInputChars)},
		{"EXTRACTION_MAX_PDF_PAGES", int64(cfg.MaxPDFPages)},
		{"EXTRACTION_AI_TIMEOUT", int64(cfg.AITimeout)},
		{"EXTRACTION_DRAFT_TTL", int64(cfg.DraftTTL)},
	}
	for _, p := range positive {
		if p.value <= 0 {
			return ExtractionConfig{}, fmt.Errorf("%s must be positive", p.name)
		}
	}
	return cfg, nil
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func getEnvInt(key string, fallback int) (int, error) {
	v := os.Getenv(key)
	if v == "" {
		return fallback, nil
	}
	return strconv.Atoi(v)
}

func getEnvDuration(key string, fallback time.Duration) (time.Duration, error) {
	v := os.Getenv(key)
	if v == "" {
		return fallback, nil
	}
	return time.ParseDuration(v)
}

func parseCSV(v string) []string {
	parts := strings.Split(v, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if trimmed := strings.TrimSpace(p); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}
