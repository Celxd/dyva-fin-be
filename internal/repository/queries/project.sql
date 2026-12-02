-- name: ListProjects :many
SELECT
    p.project_id,
    p.client_id,
    c.name AS client_name,
    p.code,
    p.name,
    p.status,
    p.contract_amount,
    p.approved_at,
    p.start_date,
    p.end_date,
    p.created_at,
    p.updated_at
FROM projects p
JOIN clients c ON c.client_id = p.client_id
WHERE (sqlc.narg(client_id)::uuid IS NULL OR p.client_id = sqlc.narg(client_id)::uuid)
  AND (sqlc.narg(status)::text IS NULL OR p.status = sqlc.narg(status)::text)
  AND (
      sqlc.narg(q)::text IS NULL
      OR p.name ILIKE '%' || sqlc.narg(q)::text || '%'
      OR COALESCE(p.code, '') ILIKE '%' || sqlc.narg(q)::text || '%'
  )
ORDER BY p.created_at DESC NULLS LAST, p.name ASC
LIMIT $1 OFFSET $2;

-- name: CountProjects :one
SELECT COUNT(*)::bigint
FROM projects p
WHERE (sqlc.narg(client_id)::uuid IS NULL OR p.client_id = sqlc.narg(client_id)::uuid)
  AND (sqlc.narg(status)::text IS NULL OR p.status = sqlc.narg(status)::text)
  AND (
      sqlc.narg(q)::text IS NULL
      OR p.name ILIKE '%' || sqlc.narg(q)::text || '%'
      OR COALESCE(p.code, '') ILIKE '%' || sqlc.narg(q)::text || '%'
  );

-- name: GetProjectByID :one
SELECT
    p.project_id,
    p.client_id,
    c.name AS client_name,
    p.code,
    p.name,
    p.status,
    p.contract_amount,
    p.approved_at,
    p.start_date,
    p.end_date,
    p.created_at,
    p.updated_at
FROM projects p
JOIN clients c ON c.client_id = p.client_id
WHERE p.project_id = $1
LIMIT 1;

-- name: GetProjectByCodeInsensitive :one
SELECT project_id, code
FROM projects
WHERE code IS NOT NULL AND LOWER(TRIM(code)) = LOWER(TRIM($1))
LIMIT 1;

-- name: CreateProject :one
INSERT INTO projects (
    client_id, code, name, status, contract_amount, approved_at, start_date, end_date, created_at, updated_at
)
VALUES (
    $1, $2, $3, $4, $5, $6, $7, $8, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP
)
RETURNING project_id, client_id, code, name, status, contract_amount, approved_at, start_date, end_date, created_at, updated_at;

-- name: UpdateProject :one
UPDATE projects
SET client_id = $2,
    code = $3,
    name = $4,
    status = $5,
    contract_amount = $6,
    approved_at = $7,
    start_date = $8,
    end_date = $9,
    updated_at = CURRENT_TIMESTAMP
WHERE project_id = $1
RETURNING project_id, client_id, code, name, status, contract_amount, approved_at, start_date, end_date, created_at, updated_at;

-- name: DeleteProject :execrows
DELETE FROM projects
WHERE project_id = $1;

-- name: CountProjectDependencies :one
SELECT
    (SELECT COUNT(*)::bigint FROM transactions t WHERE t.project_id = $1) AS transaction_count,
    (SELECT COUNT(*)::bigint FROM termins tm WHERE tm.project_id = $1) AS termin_count,
    (SELECT COUNT(*)::bigint FROM project_budgets_per_cat pb WHERE pb.project_id = $1) AS budget_count;
