package handler

import (
	"errors"
	"log/slog"
	"net/http"

	"dyva-fin-be/internal/apierror"
	"dyva-fin-be/internal/domain"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// UserResponse is the JSON wire representation of a user resource.
type UserResponse struct {
	ID    uuid.UUID `json:"id"`
	Name  string    `json:"name"`
	Email string    `json:"email,omitempty"`
}

func toUserResponse(u domain.User) UserResponse {
	return UserResponse{
		ID:    u.ID,
		Name:  u.Name,
		Email: u.Email,
	}
}

type UserHandler struct {
	userService domain.UserService
	logger      *slog.Logger
}

func NewUserHandler(userService domain.UserService, logger *slog.Logger) *UserHandler {
	if logger == nil {
		logger = slog.Default()
	}
	return &UserHandler{
		userService: userService,
		logger:      logger,
	}
}

// RegisterRoutes registers all routes for the user domain on the given router group.
func (h *UserHandler) RegisterRoutes(rg *gin.RouterGroup) {
	users := rg.Group("/users")
	{
		users.GET("/:id", h.GetUserProfile)
	}
}

func (h *UserHandler) GetUserProfile(c *gin.Context) {
	idStr := c.Param("id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		apierror.BadRequest(c, "Invalid user ID format.", apierror.FieldViolation{
			Field:       "id",
			Description: "Must be a valid UUID.",
		})
		return
	}

	user, err := h.userService.GetUserProfile(c.Request.Context(), id)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			apierror.NotFound(c, "User not found.")
			return
		}
		h.logger.ErrorContext(c.Request.Context(), "failed to get user profile",
			slog.String("user_id", id.String()),
			slog.Any("error", err),
		)
		apierror.Internal(c, "Failed to retrieve user profile.")
		return
	}

	c.JSON(http.StatusOK, toUserResponse(user))
}
