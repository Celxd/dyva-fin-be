-- name: GetById :one
SELECT user_id, name, email FROM users
WHERE user_id = $1 LIMIT 1;

-- name: CreateUser :one
INSERT INTO users (name, email, password_hash, role)
VALUES ($1, $2, $3, $4)
RETURNING user_id, name, email, role, created_at, updated_at;

-- name: GetByEmail :one
SELECT user_id, name, email, password_hash, role
FROM users
WHERE email = $1
LIMIT 1;
