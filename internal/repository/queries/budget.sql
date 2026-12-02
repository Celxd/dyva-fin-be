-- name: GetBudgetByID :one
SELECT id, project_id, category_id, budget_amount
FROM project_budgets_per_cat
WHERE id = $1
LIMIT 1;

-- name: GetBudgetByProjectAndCategory :one
SELECT id, project_id, category_id, budget_amount
FROM project_budgets_per_cat
WHERE project_id = $1 AND category_id = $2
LIMIT 1;

-- name: CreateBudget :one
INSERT INTO project_budgets_per_cat (project_id, category_id, budget_amount)
VALUES ($1, $2, $3)
RETURNING id, project_id, category_id, budget_amount;

-- name: UpdateBudgetAmount :one
UPDATE project_budgets_per_cat
SET budget_amount = $2
WHERE id = $1
RETURNING id, project_id, category_id, budget_amount;

-- name: DeleteBudget :execrows
DELETE FROM project_budgets_per_cat
WHERE id = $1 AND project_id = $2;

-- name: CountNonVoidTransactionsByProjectAndCategory :one
SELECT COUNT(*)::bigint
FROM transactions
WHERE project_id = $1 AND category_id = $2 AND is_void = FALSE;
