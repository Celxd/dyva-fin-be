-- name: GetProjectReportTransactions :many
SELECT
    t.transaction_id,
    t.category_id,
    c.name AS category_name,
    t.transaction_date,
    t.description,
    v.name AS vendor_name,
    t.reference,
    t.direction,
    t.is_refund,
    t.amount
FROM transactions t
JOIN categories c ON c.category_id = t.category_id
LEFT JOIN vendors v ON v.vendor_id = t.vendor_id
WHERE t.project_id = $1
  AND t.is_void = FALSE
ORDER BY c.name ASC, t.transaction_date ASC, t.created_at ASC;
