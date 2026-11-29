package middleware

import (
	"errors"
	"strings"

	"dyva-fin-be/internal/apierror"
	"dyva-fin-be/internal/auth"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

const (
	contextClaimsKey = "auth_claims"
	contextUserIDKey = "auth_user_id"
)

// JWTAuth validates the Bearer JWT in the Authorization header and attaches claims to the Gin context.
func JWTAuth(tokenManager auth.TokenManager) gin.HandlerFunc {
	return func(c *gin.Context) {
		header := strings.TrimSpace(c.GetHeader("Authorization"))
		if header == "" {
			apierror.Unauthorized(c, "Missing Authorization header.")
			return
		}

		parts := strings.SplitN(header, " ", 2)
		if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") || strings.TrimSpace(parts[1]) == "" {
			apierror.Unauthorized(c, "Invalid Authorization header format. Expected 'Bearer <token>'.")
			return
		}

		claims, err := tokenManager.VerifyToken(strings.TrimSpace(parts[1]))
		if err != nil {
			if errors.Is(err, auth.ErrExpiredToken) {
				apierror.Unauthorized(c, "Access token has expired.")
				return
			}
			apierror.Unauthorized(c, "Invalid access token.")
			return
		}

		c.Set(contextClaimsKey, claims)
		c.Set(contextUserIDKey, claims.UserID)
		c.Next()
	}
}

// ClaimsFromContext retrieves the authenticated JWT claims stored by JWTAuth.
func ClaimsFromContext(c *gin.Context) (*auth.Claims, bool) {
	val, ok := c.Get(contextClaimsKey)
	if !ok {
		return nil, false
	}
	claims, ok := val.(*auth.Claims)
	return claims, ok && claims != nil
}

// UserIDFromContext retrieves the authenticated user ID stored by JWTAuth.
func UserIDFromContext(c *gin.Context) (uuid.UUID, bool) {
	val, ok := c.Get(contextUserIDKey)
	if !ok {
		return uuid.Nil, false
	}
	id, ok := val.(uuid.UUID)
	return id, ok && id != uuid.Nil
}
