-- name: GetTransactionById :one
SELECT * FROM transactions
WHERE transaction_id = $1 LIMIT 1;

-- name: GetTransactionByProject :many
SELECT * FROM transactions
WHERE project_id = $1;