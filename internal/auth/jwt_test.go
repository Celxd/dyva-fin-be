package auth

import (
	"errors"
	"testing"
	"time"

	"dyva-fin-be/internal/config"
	"dyva-fin-be/internal/domain"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

func testJWTConfig(ttl time.Duration) config.JWTConfig {
	return config.JWTConfig{
		Secret:         "super-secret-signing-key-32-bytes",
		Issuer:         "dyva-fin-be",
		AccessTokenTTL: ttl,
	}
}

func TestJWTManager_GenerateAndVerify(t *testing.T) {
	mgr := NewJWTManager(testJWTConfig(time.Hour))
	user := domain.User{
		ID:    uuid.New(),
		Name:  "Alice",
		Email: "alice@example.com",
		Role:  "user",
	}

	token, expiresIn, err := mgr.GenerateToken(user)
	if err != nil {
		t.Fatalf("expected no error generating token, got %v", err)
	}
	if token == "" || expiresIn != 3600 {
		t.Fatalf("unexpected token or expiresIn: token=%q expiresIn=%d", token, expiresIn)
	}

	claims, err := mgr.VerifyToken(token)
	if err != nil {
		t.Fatalf("expected no error verifying token, got %v", err)
	}
	if claims.UserID != user.ID || claims.Email != user.Email || claims.Role != user.Role {
		t.Errorf("unexpected claims: %+v", claims)
	}
	if claims.Subject != user.ID.String() || claims.Issuer != "dyva-fin-be" {
		t.Errorf("unexpected registered claims: %+v", claims.RegisteredClaims)
	}
}

func TestJWTManager_ExpiredToken(t *testing.T) {
	mgr := NewJWTManager(testJWTConfig(-time.Minute))
	user := domain.User{ID: uuid.New(), Email: "alice@example.com"}

	token, _, err := mgr.GenerateToken(user)
	if err != nil {
		t.Fatalf("unexpected generate error: %v", err)
	}

	_, err = mgr.VerifyToken(token)
	if !errors.Is(err, ErrExpiredToken) {
		t.Fatalf("expected ErrExpiredToken, got %v", err)
	}
}

func TestJWTManager_WrongSecret(t *testing.T) {
	issuerMgr := NewJWTManager(testJWTConfig(time.Hour))
	otherMgr := NewJWTManager(config.JWTConfig{
		Secret:         "different-secret",
		Issuer:         "dyva-fin-be",
		AccessTokenTTL: time.Hour,
	})

	token, _, err := issuerMgr.GenerateToken(domain.User{ID: uuid.New(), Email: "alice@example.com"})
	if err != nil {
		t.Fatalf("unexpected generate error: %v", err)
	}

	_, err = otherMgr.VerifyToken(token)
	if !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("expected ErrInvalidToken, got %v", err)
	}
}

func TestJWTManager_WrongIssuer(t *testing.T) {
	issuerMgr := NewJWTManager(testJWTConfig(time.Hour))
	verifierMgr := NewJWTManager(config.JWTConfig{
		Secret:         "super-secret-signing-key-32-bytes",
		Issuer:         "other-service",
		AccessTokenTTL: time.Hour,
	})

	token, _, err := issuerMgr.GenerateToken(domain.User{ID: uuid.New(), Email: "alice@example.com"})
	if err != nil {
		t.Fatalf("unexpected generate error: %v", err)
	}

	_, err = verifierMgr.VerifyToken(token)
	if !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("expected ErrInvalidToken, got %v", err)
	}
}

func TestJWTManager_RejectsAlgNone(t *testing.T) {
	mgr := NewJWTManager(testJWTConfig(time.Hour))
	claims := Claims{
		UserID: uuid.New(),
		Email:  "alice@example.com",
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    "dyva-fin-be",
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
		},
	}
	unsigned, err := jwt.NewWithClaims(jwt.SigningMethodNone, claims).SignedString(jwt.UnsafeAllowNoneSignatureType)
	if err != nil {
		t.Fatalf("unexpected sign error: %v", err)
	}

	_, err = mgr.VerifyToken(unsigned)
	if !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("expected ErrInvalidToken for alg=none, got %v", err)
	}
}
