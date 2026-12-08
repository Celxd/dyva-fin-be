package config

import (
	"testing"
	"time"
)

func TestLoad_SuccessAndDefaults(t *testing.T) {
	t.Setenv("PORT", "8081")
	t.Setenv("APP_ENV", "production")
	t.Setenv("CORS_ALLOWED_ORIGINS", "https://app.example.com, https://admin.example.com")
	t.Setenv("DB_HOST", "localhost")
	t.Setenv("DB_PORT", "5432")
	t.Setenv("DB_DATABASE", "dyva_fin")
	t.Setenv("DB_USERNAME", "postgres")
	t.Setenv("DB_PASSWORD", "secret")
	t.Setenv("DB_SCHEMA", "")
	t.Setenv("DB_SSL_MODE", "")
	t.Setenv("JWT_SECRET", "test-secret")
	t.Setenv("JWT_ISSUER", "")
	t.Setenv("JWT_ACCESS_TOKEN_TTL", "")
	t.Setenv("UPLOAD_DIR", "/tmp/dyva-uploads")
	for _, key := range []string{"OPENAI_MODEL", "OPENAI_REASONING_EFFORT", "EXTRACTION_MAX_FILE_MB", "EXTRACTION_MAX_PDF_PAGES", "EXTRACTION_AI_TIMEOUT"} {
		t.Setenv(key, "")
	}

	cfg, err := Load()
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if cfg.Port != 8081 || cfg.AppEnv != "production" {
		t.Errorf("unexpected app config: %+v", cfg)
	}
	if len(cfg.CORSAllowedOrigins) != 2 || cfg.CORSAllowedOrigins[1] != "https://admin.example.com" {
		t.Errorf("unexpected CORS origins: %+v", cfg.CORSAllowedOrigins)
	}
	if cfg.DB.Schema != "public" || cfg.DB.SSLMode != "disable" || cfg.DB.ConnMaxLifetime != 5*time.Minute {
		t.Errorf("unexpected DB defaults: %+v", cfg.DB)
	}
	if cfg.JWT.Secret != "test-secret" || cfg.JWT.Issuer != "dyva-fin-be" || cfg.JWT.AccessTokenTTL != 24*time.Hour {
		t.Errorf("unexpected JWT defaults: %+v", cfg.JWT)
	}
	if cfg.UploadDir != "/tmp/dyva-uploads" {
		t.Errorf("unexpected upload directory: %q", cfg.UploadDir)
	}
	ex := cfg.Extraction
	if ex.OpenAIModel != "gpt-6-luna" || ex.ReasoningEffort != "low" || ex.MaxFileMB != 20 ||
		ex.MaxPDFPages != 80 || ex.AITimeout != 180*time.Second {
		t.Errorf("unexpected extraction defaults: %+v", ex)
	}
}

func TestLoad_InvalidExtractionSetting(t *testing.T) {
	t.Setenv("DB_HOST", "localhost")
	t.Setenv("DB_DATABASE", "dyva_fin")
	t.Setenv("DB_USERNAME", "postgres")
	t.Setenv("DB_PASSWORD", "secret")
	t.Setenv("JWT_SECRET", "test-secret")

	t.Setenv("EXTRACTION_MAX_PDF_PAGES", "0")
	if _, err := Load(); err == nil {
		t.Fatal("expected error for EXTRACTION_MAX_PDF_PAGES=0")
	}

	t.Setenv("EXTRACTION_MAX_PDF_PAGES", "")
	t.Setenv("EXTRACTION_AI_TIMEOUT", "soon")
	if _, err := Load(); err == nil {
		t.Fatal("expected error for invalid EXTRACTION_AI_TIMEOUT")
	}
}

func TestLoad_MissingRequiredDBVars(t *testing.T) {
	t.Setenv("DB_HOST", "")
	t.Setenv("DB_DATABASE", "")
	t.Setenv("DB_USERNAME", "")
	t.Setenv("DB_PASSWORD", "")

	if _, err := Load(); err == nil {
		t.Fatal("expected error for missing required DB env vars")
	}
}

func TestLoad_InvalidPort(t *testing.T) {
	t.Setenv("PORT", "not-a-number")
	t.Setenv("DB_HOST", "localhost")
	t.Setenv("DB_DATABASE", "dyva_fin")
	t.Setenv("DB_USERNAME", "postgres")
	t.Setenv("DB_PASSWORD", "secret")
	t.Setenv("JWT_SECRET", "test-secret")

	if _, err := Load(); err == nil {
		t.Fatal("expected error for invalid PORT")
	}
}

func TestLoad_MissingJWTSecret(t *testing.T) {
	t.Setenv("DB_HOST", "localhost")
	t.Setenv("DB_DATABASE", "dyva_fin")
	t.Setenv("DB_USERNAME", "postgres")
	t.Setenv("DB_PASSWORD", "secret")
	t.Setenv("JWT_SECRET", "")

	if _, err := Load(); err == nil {
		t.Fatal("expected error for missing JWT_SECRET")
	}
}
