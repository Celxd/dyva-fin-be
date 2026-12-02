package server

import (
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"dyva-fin-be/internal/config"
	"dyva-fin-be/internal/database"
)

type Server struct {
	cfg    config.Config
	db     database.Service
	logger *slog.Logger
}

// NewServer constructs an *http.Server wired with routes, timeouts, and structured logging.
func NewServer(cfg config.Config, db database.Service, logger *slog.Logger) *http.Server {
	if logger == nil {
		logger = slog.Default()
	}

	s := &Server{
		cfg:    cfg,
		db:     db,
		logger: logger,
	}

	return &http.Server{
		Addr:              fmt.Sprintf(":%d", cfg.Port),
		Handler:           s.RegisterRoutes(),
		IdleTimeout:       time.Minute,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       2 * time.Minute,
		WriteTimeout:      2 * time.Minute,
	}
}
