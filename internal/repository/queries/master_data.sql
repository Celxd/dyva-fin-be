-- Categories

-- name: ListCategories :many
SELECT category_id, name, is_active
FROM categories
WHERE (sqlc.narg(active)::boolean IS NULL OR is_active = sqlc.narg(active)::boolean)
  AND (sqlc.narg(q)::text IS NULL OR name ILIKE '%' || sqlc.narg(q)::text || '%')
ORDER BY name ASC
LIMIT $1 OFFSET $2;

-- name: CountCategories :one
SELECT COUNT(*)::bigint
FROM categories
WHERE (sqlc.narg(active)::boolean IS NULL OR is_active = sqlc.narg(active)::boolean)
  AND (sqlc.narg(q)::text IS NULL OR name ILIKE '%' || sqlc.narg(q)::text || '%');

-- name: ListAllActiveCategories :many
SELECT category_id, name, is_active
FROM categories
WHERE is_active = TRUE
ORDER BY name ASC;

-- name: GetCategoryByID :one
SELECT category_id, name, is_active
FROM categories
WHERE category_id = $1
LIMIT 1;

-- name: GetCategoryByNameInsensitive :one
SELECT category_id, name, is_active
FROM categories
WHERE LOWER(TRIM(name)) = LOWER(TRIM($1))
LIMIT 1;

-- name: CreateCategory :one
INSERT INTO categories (name, is_active)
VALUES ($1, $2)
RETURNING category_id, name, is_active;

-- name: UpdateCategory :one
UPDATE categories
SET name = $2,
    is_active = $3
WHERE category_id = $1
RETURNING category_id, name, is_active;

-- Vendors

-- name: ListVendors :many
SELECT vendor_id, name, contact, bank_account, notes, created_at, updated_at
FROM vendors
WHERE (sqlc.narg(q)::text IS NULL OR name ILIKE '%' || sqlc.narg(q)::text || '%')
ORDER BY name ASC
LIMIT $1 OFFSET $2;

-- name: CountVendors :one
SELECT COUNT(*)::bigint
FROM vendors
WHERE (sqlc.narg(q)::text IS NULL OR name ILIKE '%' || sqlc.narg(q)::text || '%');

-- name: GetVendorByID :one
SELECT vendor_id, name, contact, bank_account, notes, created_at, updated_at
FROM vendors
WHERE vendor_id = $1
LIMIT 1;

-- name: CreateVendor :one
INSERT INTO vendors (name, contact, bank_account, notes)
VALUES ($1, $2, $3, $4)
RETURNING vendor_id, name, contact, bank_account, notes, created_at, updated_at;

-- name: UpdateVendor :one
UPDATE vendors
SET name = $2,
    contact = $3,
    bank_account = $4,
    notes = $5,
    updated_at = CURRENT_TIMESTAMP
WHERE vendor_id = $1
RETURNING vendor_id, name, contact, bank_account, notes, created_at, updated_at;

-- name: DeleteVendor :execrows
DELETE FROM vendors
WHERE vendor_id = $1;

-- name: CountTransactionsByVendor :one
SELECT COUNT(*)::bigint
FROM transactions
WHERE vendor_id = $1;

-- Clients

-- name: ListClients :many
SELECT client_id, name, contact, created_at, updated_at
FROM clients
WHERE (sqlc.narg(q)::text IS NULL OR name ILIKE '%' || sqlc.narg(q)::text || '%')
ORDER BY name ASC
LIMIT $1 OFFSET $2;

-- name: CountClients :one
SELECT COUNT(*)::bigint
FROM clients
WHERE (sqlc.narg(q)::text IS NULL OR name ILIKE '%' || sqlc.narg(q)::text || '%');

-- name: GetClientByID :one
SELECT client_id, name, contact, created_at, updated_at
FROM clients
WHERE client_id = $1
LIMIT 1;

-- name: CreateClient :one
INSERT INTO clients (name, contact)
VALUES ($1, $2)
RETURNING client_id, name, contact, created_at, updated_at;

-- name: UpdateClient :one
UPDATE clients
SET name = $2,
    contact = $3,
    updated_at = CURRENT_TIMESTAMP
WHERE client_id = $1
RETURNING client_id, name, contact, created_at, updated_at;

-- name: DeleteClient :execrows
DELETE FROM clients
WHERE client_id = $1;

-- name: CountProjectsByClient :one
SELECT COUNT(*)::bigint
FROM projects
WHERE client_id = $1;
