-- name: ListTerminsByProject :many
SELECT
    tm.termin_id,
    tm.project_id,
    tm.sequence_no,
    tm.label,
    tm.amount,
    tm.due_date,
    COALESCE(tm.is_cancelled, FALSE)::boolean AS is_cancelled,
    COALESCE(SUM(CASE
        WHEN t.direction = 'in' AND t.is_void = FALSE AND t.is_refund = FALSE THEN t.amount::bigint
        WHEN t.direction = 'in' AND t.is_void = FALSE AND t.is_refund = TRUE  THEN -t.amount::bigint
        ELSE 0
    END), 0)::bigint AS paid_amount
FROM termins tm
LEFT JOIN transactions t ON t.termin_id = tm.termin_id
WHERE tm.project_id = $1
GROUP BY tm.termin_id, tm.project_id, tm.sequence_no, tm.label, tm.amount, tm.due_date, tm.is_cancelled
ORDER BY tm.sequence_no ASC NULLS LAST, tm.due_date ASC;

-- name: GetTerminByID :one
SELECT
    tm.termin_id,
    tm.project_id,
    tm.sequence_no,
    tm.label,
    tm.amount,
    tm.due_date,
    COALESCE(tm.is_cancelled, FALSE)::boolean AS is_cancelled,
    COALESCE(SUM(CASE
        WHEN t.direction = 'in' AND t.is_void = FALSE AND t.is_refund = FALSE THEN t.amount::bigint
        WHEN t.direction = 'in' AND t.is_void = FALSE AND t.is_refund = TRUE  THEN -t.amount::bigint
        ELSE 0
    END), 0)::bigint AS paid_amount
FROM termins tm
LEFT JOIN transactions t ON t.termin_id = tm.termin_id
WHERE tm.termin_id = $1
GROUP BY tm.termin_id, tm.project_id, tm.sequence_no, tm.label, tm.amount, tm.due_date, tm.is_cancelled
LIMIT 1;

-- name: GetMaxTerminSequenceNo :one
SELECT COALESCE(MAX(sequence_no), 0)::int AS max_seq
FROM termins
WHERE project_id = $1;

-- name: GetTerminByProjectAndSequence :one
SELECT termin_id
FROM termins
WHERE project_id = $1 AND sequence_no = $2
LIMIT 1;

-- name: CreateTermin :one
INSERT INTO termins (project_id, sequence_no, label, amount, due_date, is_cancelled)
VALUES ($1, $2, $3, $4, $5, FALSE)
RETURNING termin_id;

-- name: UpdateTermin :one
UPDATE termins
SET sequence_no = $2,
    label = $3,
    amount = $4,
    due_date = $5,
    is_cancelled = $6
WHERE termin_id = $1
RETURNING termin_id;

-- name: CountNonVoidTransactionsByTermin :one
SELECT COUNT(*)::bigint
FROM transactions
WHERE termin_id = $1 AND is_void = FALSE;
