package auth

import (
	"errors"
	"fmt"
	"time"

	"dyva-fin-be/internal/config"
	"dyva-fin-be/internal/domain"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

var (
	// ErrInvalidToken indicates a malformed, untrusted, or invalid JWT.
	ErrInvalidToken = errors.New("invalid token")
	// ErrExpiredToken indicates the JWT has passed its expiration time.
	ErrExpiredToken = errors.New("token has expired")
)

// Claims represents the custom JWT payload embedded in access tokens.
type Claims struct {
	UserID uuid.UUID `json:"uid"`
	Email  string    `json:"email"`
	Role   string    `json:"role,omitempty"`
	jwt.RegisteredClaims
}

// TokenManager generates and verifies JWT access tokens.
type TokenManager interface {
	GenerateToken(user domain.User) (token string, expiresIn int64, err error)
	VerifyToken(tokenString string) (*Claims, error)
}

type jwtManager struct {
	secret []byte
	issuer string
	ttl    time.Duration
}

// NewJWTManager creates a TokenManager backed by HS256 JWT signing.
func NewJWTManager(cfg config.JWTConfig) TokenManager {
	return &jwtManager{
		secret: []byte(cfg.Secret),
		issuer: cfg.Issuer,
		ttl:    cfg.AccessTokenTTL,
	}
}

func (m *jwtManager) GenerateToken(user domain.User) (string, int64, error) {
	if len(m.secret) == 0 {
		return "", 0, errors.New("jwt secret is not configured")
	}

	now := time.Now().UTC()
	exp := now.Add(m.ttl)

	claims := Claims{
		UserID: user.ID,
		Email:  user.Email,
		Role:   user.Role,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   user.ID.String(),
			Issuer:    m.issuer,
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(exp),
			ID:        uuid.NewString(),
		},
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	signed, err := token.SignedString(m.secret)
	if err != nil {
		return "", 0, fmt.Errorf("sign jwt: %w", err)
	}

	return signed, int64(m.ttl.Seconds()), nil
}

func (m *jwtManager) VerifyToken(tokenString string) (*Claims, error) {
	if len(m.secret) == 0 {
		return nil, ErrInvalidToken
	}

	parserOpts := []jwt.ParserOption{
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithExpirationRequired(),
	}
	if m.issuer != "" {
		parserOpts = append(parserOpts, jwt.WithIssuer(m.issuer))
	}

	claims := &Claims{}
	token, err := jwt.ParseWithClaims(tokenString, claims, func(t *jwt.Token) (any, error) {
		return m.secret, nil
	}, parserOpts...)
	if err != nil {
		if errors.Is(err, jwt.ErrTokenExpired) {
			return nil, ErrExpiredToken
		}
		return nil, ErrInvalidToken
	}
	if !token.Valid || claims.UserID == uuid.Nil {
		return nil, ErrInvalidToken
	}

	return claims, nil
}
