package handler

import (
	"errors"
	"log/slog"
	"net/http"
	"strings"

	"dyva-fin-be/internal/apierror"
	"dyva-fin-be/internal/domain"
	"dyva-fin-be/internal/middleware"

	"github.com/gin-gonic/gin"
	"github.com/go-playground/validator/v10"
)

type registerRequest struct {
	Name     string `json:"name" binding:"required,min=2,max=100"`
	Email    string `json:"email" binding:"required,email"`
	Password string `json:"password" binding:"required,min=8,max=72"`
}

type loginRequest struct {
	Email    string `json:"email" binding:"required,email"`
	Password string `json:"password" binding:"required"`
}

type authResponse struct {
	AccessToken string       `json:"accessToken"`
	TokenType   string       `json:"tokenType"`
	ExpiresIn   int64        `json:"expiresIn"`
	User        UserResponse `json:"user"`
}

func toAuthResponse(res domain.AuthResult) authResponse {
	return authResponse{
		AccessToken: res.AccessToken,
		TokenType:   res.TokenType,
		ExpiresIn:   res.ExpiresIn,
		User:        toUserResponse(res.User),
	}
}

// AuthHandler handles /register, /login, and /logout HTTP endpoints.
type AuthHandler struct {
	authService domain.AuthService
	logger      *slog.Logger
}

// NewAuthHandler creates a new AuthHandler.
func NewAuthHandler(authService domain.AuthService, logger *slog.Logger) *AuthHandler {
	if logger == nil {
		logger = slog.Default()
	}
	return &AuthHandler{
		authService: authService,
		logger:      logger,
	}
}

// RegisterRoutes registers authentication endpoints on the given router group.
func (h *AuthHandler) RegisterRoutes(rg *gin.RouterGroup, authMiddleware gin.HandlerFunc) {
	rg.POST("/register", h.Register)
	rg.POST("/login", h.Login)
	rg.POST("/logout", authMiddleware, h.Logout)
}

func (h *AuthHandler) Register(c *gin.Context) {
	var req registerRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		writeValidationError(c, err)
		return
	}

	res, err := h.authService.Register(c.Request.Context(), domain.RegisterInput{
		Name:     req.Name,
		Email:    req.Email,
		Password: req.Password,
	})
	if err != nil {
		if errors.Is(err, domain.ErrConflict) {
			apierror.Conflict(c, "An account with this email already exists.")
			return
		}
		h.logger.ErrorContext(c.Request.Context(), "failed to register user", slog.Any("error", err))
		apierror.Internal(c, "Failed to register user.")
		return
	}

	c.JSON(http.StatusCreated, toAuthResponse(res))
}

func (h *AuthHandler) Login(c *gin.Context) {
	var req loginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		writeValidationError(c, err)
		return
	}

	res, err := h.authService.Login(c.Request.Context(), domain.LoginInput{
		Email:    req.Email,
		Password: req.Password,
	})
	if err != nil {
		if errors.Is(err, domain.ErrInvalidCredentials) {
			apierror.Unauthorized(c, "Invalid email or password.")
			return
		}
		h.logger.ErrorContext(c.Request.Context(), "failed to login user", slog.Any("error", err))
		apierror.Internal(c, "Failed to authenticate user.")
		return
	}

	c.JSON(http.StatusOK, toAuthResponse(res))
}

func (h *AuthHandler) Logout(c *gin.Context) {
	userID, ok := middleware.UserIDFromContext(c)
	if !ok {
		apierror.Unauthorized(c, "Invalid access token.")
		return
	}

	if err := h.authService.Logout(c.Request.Context(), userID); err != nil {
		h.logger.ErrorContext(c.Request.Context(), "failed to logout user",
			slog.String("user_id", userID.String()),
			slog.Any("error", err),
		)
		apierror.Internal(c, "Failed to logout.")
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "Logged out successfully."})
}

func writeValidationError(c *gin.Context, err error) {
	var validationErrs validator.ValidationErrors
	if errors.As(err, &validationErrs) {
		violations := make([]apierror.FieldViolation, 0, len(validationErrs))
		for _, fe := range validationErrs {
			violations = append(violations, apierror.FieldViolation{
				Field:       strings.ToLower(fe.Field()),
				Description: validationMessage(fe),
			})
		}
		apierror.BadRequest(c, "Validation failed.", violations...)
		return
	}
	apierror.BadRequest(c, "Invalid request payload.")
}

func validationMessage(fe validator.FieldError) string {
	switch fe.Tag() {
	case "required":
		return "This field is required."
	case "email":
		return "Must be a valid email address."
	case "min":
		return "Must be at least " + fe.Param() + " characters."
	case "max":
		return "Must be at most " + fe.Param() + " characters."
	default:
		return "Invalid value."
	}
}
