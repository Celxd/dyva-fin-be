package server

import (
	"log/slog"
	"net/http"
	"time"

	"dyva-fin-be/internal/apierror"
	"dyva-fin-be/internal/auth"
	"dyva-fin-be/internal/handler"
	"dyva-fin-be/internal/middleware"
	"dyva-fin-be/internal/repository"
	"dyva-fin-be/internal/service"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
)

func (s *Server) RegisterRoutes() http.Handler {
	if s.cfg.AppEnv == "production" {
		gin.SetMode(gin.ReleaseMode)
	}

	r := gin.New()
	r.HandleMethodNotAllowed = true

	logger := s.logger
	if logger == nil {
		logger = slog.Default()
	}

	r.Use(requestLogger(logger))
	r.Use(gin.CustomRecovery(func(c *gin.Context, recovered any) {
		logger.ErrorContext(c.Request.Context(), "panic recovered",
			slog.Any("panic", recovered),
			slog.String("path", c.Request.URL.Path),
		)
		apierror.Internal(c, "")
	}))

	allowOrigins := s.cfg.CORSAllowedOrigins
	if len(allowOrigins) == 0 {
		allowOrigins = []string{"http://localhost:5173"}
	}
	r.Use(cors.New(cors.Config{
		AllowOrigins:     allowOrigins,
		AllowMethods:     []string{"GET", "POST", "PUT", "DELETE", "OPTIONS", "PATCH"},
		AllowHeaders:     []string{"Accept", "Authorization", "Content-Type"},
		AllowCredentials: true,
	}))

	// Project-wide standard AIP-193 error responses for unmatched routes/methods.
	r.NoRoute(func(c *gin.Context) {
		apierror.NotFound(c, "Route not found.")
	})
	r.NoMethod(func(c *gin.Context) {
		apierror.Write(c, http.StatusMethodNotAllowed, apierror.StatusMethodNotAllowed, "Method not allowed.")
	})

	apiV1 := r.Group("/api/v1")

	// Global / system routes
	apiV1.GET("/health", s.healthHandler)

	// Domain / feature routes
	if s.db != nil && s.db.DB() != nil {
		jwtManager := auth.NewJWTManager(s.cfg.JWT)
		authMiddleware := middleware.JWTAuth(jwtManager)

		userRepo := repository.NewUserRepository(s.db.DB())
		userService := service.NewUserService(userRepo)
		userHandler := handler.NewUserHandler(userService, logger)
		userHandler.RegisterRoutes(apiV1)

		authService := service.NewAuthService(userRepo, jwtManager)
		authHandler := handler.NewAuthHandler(authService, logger)
		authHandler.RegisterRoutes(apiV1, authMiddleware)

		masterDataRepo := repository.NewMasterDataRepository(s.db.DB())
		masterDataService := service.NewMasterDataService(masterDataRepo)
		masterDataHandler := handler.NewMasterDataHandler(masterDataService, logger)
		masterDataHandler.RegisterRoutes(apiV1, authMiddleware)

		usageRepo := repository.NewUsageRepository(s.db.DB())
		usageService := service.NewUsageService(usageRepo, s.cfg.BudgetThresholds)

		projectRepo := repository.NewProjectRepository(s.db.DB())
		projectService := service.NewProjectService(projectRepo, masterDataRepo)
		projectHandler := handler.NewProjectHandler(projectService, logger)
		projectHandler.RegisterRoutes(apiV1, authMiddleware)

		terminRepo := repository.NewTerminRepository(s.db.DB())
		terminService := service.NewTerminService(terminRepo, projectRepo)
		terminHandler := handler.NewTerminHandler(terminService, logger)
		terminHandler.RegisterRoutes(apiV1, authMiddleware)

		budgetRepo := repository.NewBudgetRepository(s.db.DB())
		budgetService := service.NewBudgetService(budgetRepo, projectRepo, masterDataRepo, usageService)
		budgetHandler := handler.NewBudgetHandler(budgetService, logger)
		budgetHandler.RegisterRoutes(apiV1, authMiddleware)

		draftStore := repository.NewInMemoryDraftStore(s.cfg.Extraction.DraftTTL)
		openAIClient := service.NewOpenAIExtractionClient(s.cfg.Extraction.OpenAIAPIKey, s.cfg.Extraction.OpenAIModel, logger)
		extractionService := service.NewExtractionService(projectRepo, masterDataRepo, budgetService, draftStore, openAIClient, s.cfg.Extraction, logger)
		extractionHandler := handler.NewExtractionHandler(extractionService, s.cfg.Extraction.MaxFileMB, logger)
		extractionHandler.RegisterRoutes(apiV1, authMiddleware)

		dashboardService := service.NewDashboardService(usageService, projectRepo)
		dashboardHandler := handler.NewDashboardHandler(dashboardService, logger)
		dashboardHandler.RegisterRoutes(apiV1, authMiddleware)

		warningService := service.NewWarningService(usageService)
		warningHandler := handler.NewWarningHandler(warningService, logger)
		warningHandler.RegisterRoutes(apiV1, authMiddleware)

		reportRepo := repository.NewReportRepository(s.db.DB())
		reportService := service.NewReportService(projectRepo, usageService, reportRepo)
		reportHandler := handler.NewReportHandler(reportService, logger)
		reportHandler.RegisterRoutes(apiV1, authMiddleware)
	}

	return r
}

func (s *Server) healthHandler(c *gin.Context) {
	if s.db == nil {
		apierror.Write(c, http.StatusServiceUnavailable, apierror.StatusUnavailable, "Database service unavailable.")
		return
	}
	stats := s.db.Health()
	if stats["status"] == "down" {
		c.JSON(http.StatusServiceUnavailable, stats)
		return
	}
	c.JSON(http.StatusOK, stats)
}

func requestLogger(logger *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		path := c.Request.URL.Path
		query := c.Request.URL.RawQuery

		c.Next()

		logger.InfoContext(c.Request.Context(), "http request",
			slog.String("method", c.Request.Method),
			slog.String("path", path),
			slog.String("query", query),
			slog.Int("status", c.Writer.Status()),
			slog.Duration("latency", time.Since(start)),
			slog.String("client_ip", c.ClientIP()),
		)
	}
}
