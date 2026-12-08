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
	CORSAllowedOrigins []string
	DB                 DBConfig
	JWT                JWTConfig
	BudgetThresholds   BudgetThresholdConfig
	Extraction         ExtractionConfig
}

// BudgetThresholdConfig holds percentage thresholds for budget status classification.
type BudgetThresholdConfig struct {
	Waspada  int64 `json:"waspada"`
	Kritis   int64 `json:"kritis"`
	Melebihi int64 `json:"melebihi"`
}

// ExtractionConfig holds OpenAI and document extraction settings.
type ExtractionConfig struct {
	OpenAIAPIKey string
	OpenAIModel  string
	// ReasoningEffort is passed to the model ("none", "low", "medium", ...). Copying numbers
	// from a document needs little reasoning, so "low" keeps it fast and cheap.
	ReasoningEffort string
	MaxFileMB       int
	MaxConcurrent   int
	MaxInputChars   int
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

	waspada, err := getEnvInt("BUDGET_THRESHOLD_WASPADA", 70)
	if err != nil {
		return Config{}, fmt.Errorf("invalid BUDGET_THRESHOLD_WASPADA: %w", err)
	}
	kritis, err := getEnvInt("BUDGET_THRESHOLD_KRITIS", 90)
	if err != nil {
		return Config{}, fmt.Errorf("invalid BUDGET_THRESHOLD_KRITIS: %w", err)
	}
	melebihi, err := getEnvInt("BUDGET_THRESHOLD_MELEBIHI", 100)
	if err != nil {
		return Config{}, fmt.Errorf("invalid BUDGET_THRESHOLD_MELEBIHI: %w", err)
	}

	maxFileMB, err := getEnvInt("EXTRACTION_MAX_FILE_MB", 20)
	if err != nil {
		return Config{}, fmt.Errorf("invalid EXTRACTION_MAX_FILE_MB: %w", err)
	}
	maxConcurrent, err := getEnvInt("EXTRACTION_MAX_CONCURRENT", 2)
	if err != nil {
		return Config{}, fmt.Errorf("invalid EXTRACTION_MAX_CONCURRENT: %w", err)
	}
	maxInputChars, err := getEnvInt("EXTRACTION_MAX_INPUT_CHARS", 120000)
	if err != nil {
		return Config{}, fmt.Errorf("invalid EXTRACTION_MAX_INPUT_CHARS: %w", err)
	}
	draftTTL, err := getEnvDuration("EXTRACTION_DRAFT_TTL", 24*time.Hour)
	if err != nil {
		return Config{}, fmt.Errorf("invalid EXTRACTION_DRAFT_TTL: %w", err)
	}
	maxPDFPages, err := getEnvInt("EXTRACTION_MAX_PDF_PAGES", 80)
	if err != nil {
		return Config{}, fmt.Errorf("invalid EXTRACTION_MAX_PDF_PAGES: %w", err)
	}
	aiTimeout, err := getEnvDuration("EXTRACTION_AI_TIMEOUT", 180*time.Second)
	if err != nil {
		return Config{}, fmt.Errorf("invalid EXTRACTION_AI_TIMEOUT: %w", err)
	}

	cfg := Config{
		AppEnv:             getEnv("APP_ENV", "development"),
		Port:               port,
		CORSAllowedOrigins: parseCSV(getEnv("CORS_ALLOWED_ORIGINS", "http://localhost:5173")),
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
		BudgetThresholds: BudgetThresholdConfig{
			Waspada:  int64(waspada),
			Kritis:   int64(kritis),
			Melebihi: int64(melebihi),
		},
		Extraction: ExtractionConfig{
			OpenAIAPIKey:    os.Getenv("OPENAI_API_KEY"),
			OpenAIModel:     getEnv("OPENAI_MODEL", "gpt-6-luna"),
			ReasoningEffort: getEnv("OPENAI_REASONING_EFFORT", "low"),
			MaxFileMB:       maxFileMB,
			MaxConcurrent:   maxConcurrent,
			MaxInputChars:   maxInputChars,
			MaxPDFPages:     maxPDFPages,
			AITimeout:       aiTimeout,
			DraftTTL:        draftTTL,
		},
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
	if err := c.BudgetThresholds.Validate(); err != nil {
		return err
	}
	if c.Extraction.MaxFileMB <= 0 {
		return fmt.Errorf("EXTRACTION_MAX_FILE_MB must be positive, got %d", c.Extraction.MaxFileMB)
	}
	if c.Extraction.MaxConcurrent <= 0 {
		return fmt.Errorf("EXTRACTION_MAX_CONCURRENT must be positive, got %d", c.Extraction.MaxConcurrent)
	}
	if c.Extraction.MaxInputChars <= 0 {
		return fmt.Errorf("EXTRACTION_MAX_INPUT_CHARS must be positive, got %d", c.Extraction.MaxInputChars)
	}
	if c.Extraction.DraftTTL <= 0 {
		return fmt.Errorf("EXTRACTION_DRAFT_TTL must be positive, got %s", c.Extraction.DraftTTL)
	}
	if c.Extraction.MaxPDFPages <= 0 {
		return fmt.Errorf("EXTRACTION_MAX_PDF_PAGES must be positive, got %d", c.Extraction.MaxPDFPages)
	}
	if c.Extraction.AITimeout <= 0 {
		return fmt.Errorf("EXTRACTION_AI_TIMEOUT must be positive, got %s", c.Extraction.AITimeout)
	}
	return nil
}

// Validate checks that budget thresholds satisfy 0 < waspada < kritis <= melebihi.
func (t BudgetThresholdConfig) Validate() error {
	if t.Waspada <= 0 {
		return fmt.Errorf("BUDGET_THRESHOLD_WASPADA must be > 0, got %d", t.Waspada)
	}
	if t.Waspada >= t.Kritis {
		return fmt.Errorf("BUDGET_THRESHOLD_WASPADA (%d) must be < BUDGET_THRESHOLD_KRITIS (%d)", t.Waspada, t.Kritis)
	}
	if t.Kritis > t.Melebihi {
		return fmt.Errorf("BUDGET_THRESHOLD_KRITIS (%d) must be <= BUDGET_THRESHOLD_MELEBIHI (%d)", t.Kritis, t.Melebihi)
	}
	return nil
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
