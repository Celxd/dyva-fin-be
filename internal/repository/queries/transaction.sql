-- name: GetTransactionById :one
SELECT * FROM transactions
WHERE transaction_id = $1 LIMIT 1;

-- name: GetTransactionByProject :many
SELECT * FROM transactions
WHERE project_id = $1
ORDER BY transaction_date DESC, created_at DESC, transaction_id DESC
LIMIT sqlc.arg(page_limit)::bigint OFFSET sqlc.arg(page_offset)::bigint;

-- name: CountTransactionsByProject :one
SELECT COUNT(*)::bigint
FROM transactions
WHERE project_id = $1;

-- name: CreateTransaction :one
INSERT INTO transactions (
    project_id, direction, amount, stage, transaction_date, description, created_by
)
VALUES ($1, $2, $3, $4, $5, $6, $7)
RETURNING *;

-- name: UpdateTransaction :one
UPDATE transactions
SET direction = COALESCE(sqlc.narg(direction)::direction, direction),
    stage = COALESCE(sqlc.narg(stage)::stage, stage),
    transaction_date = COALESCE(sqlc.narg(transaction_date)::date, transaction_date),
    description = COALESCE(sqlc.narg(description)::text, description),
    amount = COALESCE(sqlc.narg(amount)::bigint, amount),
    updated_at = CURRENT_TIMESTAMP
WHERE transaction_id = sqlc.arg(transaction_id)
RETURNING *;

-- name: DeleteTransaction :execrows
DELETE FROM transactions
WHERE transaction_id = $1;

-- name: GetTransactionAttachmentLink :one
SELECT file_link FROM transactions
WHERE transaction_id = $1;

-- name: LockTransactionForAttachmentUpdate :one
SELECT file_link FROM transactions
WHERE transaction_id = $1
FOR UPDATE;

-- name: SetTransactionAttachmentLink :execrows
UPDATE transactions
SET file_link = sqlc.narg(file_link)::text,
    updated_at = CURRENT_TIMESTAMP
WHERE transaction_id = sqlc.arg(transaction_id);

-- name: DeleteTransactionAndGetAttachmentLink :one
DELETE FROM transactions
WHERE transaction_id = $1
RETURNING file_link;