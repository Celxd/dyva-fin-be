-- name: GetProjectBudgetLinesWithCategory :many
SELECT pb.id, pb.project_id, pb.category_id, c.name AS category_name, pb.budget_amount
FROM project_budgets_per_cat pb
JOIN categories c ON c.category_id = pb.category_id
WHERE pb.project_id = $1
ORDER BY c.name ASC;

-- name: GetProjectExpensesByCategory :many
SELECT
    t.category_id,
    c.name AS category_name,
    COALESCE(SUM(CASE
        WHEN t.direction = 'out' AND t.is_void = FALSE AND t.is_refund = FALSE THEN t.amount::bigint
        WHEN t.direction = 'out' AND t.is_void = FALSE AND t.is_refund = TRUE  THEN -t.amount::bigint
        ELSE 0
    END), 0)::bigint AS expense
FROM transactions t
JOIN categories c ON c.category_id = t.category_id
WHERE t.project_id = $1
  AND t.direction = 'out'
  AND t.is_void = FALSE
GROUP BY t.category_id, c.name
ORDER BY c.name ASC;

-- name: GetUsageForProjectsAggregated :many
WITH project_budgets AS (
    SELECT project_id, COALESCE(SUM(budget_amount), 0)::bigint AS total_budget, COUNT(*)::bigint AS budget_line_count
    FROM project_budgets_per_cat
    GROUP BY project_id
),
project_expenses AS (
    SELECT
        project_id,
        COALESCE(SUM(CASE
            WHEN direction = 'out' AND is_void = FALSE AND is_refund = FALSE THEN amount::bigint
            WHEN direction = 'out' AND is_void = FALSE AND is_refund = TRUE  THEN -amount::bigint
            ELSE 0
        END), 0)::bigint AS total_expense
    FROM transactions
    WHERE direction = 'out' AND is_void = FALSE
    GROUP BY project_id
)
SELECT
    p.project_id,
    p.code,
    p.name,
    p.client_id,
    cl.name AS client_name,
    p.status AS project_status,
    COALESCE(pb.total_budget, 0)::bigint AS budget,
    COALESCE(pe.total_expense, 0)::bigint AS expense,
    (COALESCE(pb.budget_line_count, 0) > 0)::boolean AS has_budget
FROM projects p
JOIN clients cl ON cl.client_id = p.client_id
LEFT JOIN project_budgets pb ON pb.project_id = p.project_id
LEFT JOIN project_expenses pe ON pe.project_id = p.project_id
WHERE (CARDINALITY(sqlc.narg(project_ids)::uuid[]) IS NULL OR p.project_id = ANY(sqlc.narg(project_ids)::uuid[]))
  AND (sqlc.narg(client_id)::uuid IS NULL OR p.client_id = sqlc.narg(client_id)::uuid)
  AND (sqlc.narg(project_status)::text IS NULL OR p.status = sqlc.narg(project_status)::text)
ORDER BY p.name ASC;

-- name: GetBudgetLinesUsageAggregated :many
WITH line_expenses AS (
    SELECT
        project_id,
        category_id,
        COALESCE(SUM(CASE
            WHEN direction = 'out' AND is_void = FALSE AND is_refund = FALSE THEN amount::bigint
            WHEN direction = 'out' AND is_void = FALSE AND is_refund = TRUE  THEN -amount::bigint
            ELSE 0
        END), 0)::bigint AS expense
    FROM transactions
    WHERE direction = 'out' AND is_void = FALSE
    GROUP BY project_id, category_id
),
budgeted_lines AS (
    SELECT
        pb.project_id,
        p.code AS project_code,
        p.name AS project_name,
        p.client_id,
        p.status AS project_status,
        pb.category_id,
        c.name AS category_name,
        pb.budget_amount::bigint AS budget_amount,
        COALESCE(le.expense, 0)::bigint AS expense
    FROM project_budgets_per_cat pb
    JOIN projects p ON p.project_id = pb.project_id
    JOIN categories c ON c.category_id = pb.category_id
    LEFT JOIN line_expenses le ON le.project_id = pb.project_id AND le.category_id = pb.category_id
),
unbudgeted_lines AS (
    SELECT
        le.project_id,
        p.code AS project_code,
        p.name AS project_name,
        p.client_id,
        p.status AS project_status,
        le.category_id,
        c.name AS category_name,
        0::bigint AS budget_amount,
        le.expense::bigint AS expense
    FROM line_expenses le
    JOIN projects p ON p.project_id = le.project_id
    JOIN categories c ON c.category_id = le.category_id
    LEFT JOIN project_budgets_per_cat pb ON pb.project_id = le.project_id AND pb.category_id = le.category_id
    WHERE pb.id IS NULL AND le.expense > 0
),
combined AS (
    SELECT * FROM budgeted_lines
    UNION ALL
    SELECT * FROM unbudgeted_lines
)
SELECT
    project_id,
    project_code,
    project_name,
    client_id,
    project_status,
    category_id,
    category_name,
    budget_amount,
    expense
FROM combined
WHERE (CARDINALITY(sqlc.narg(project_ids)::uuid[]) IS NULL OR project_id = ANY(sqlc.narg(project_ids)::uuid[]))
  AND (sqlc.narg(client_id)::uuid IS NULL OR client_id = sqlc.narg(client_id)::uuid)
  AND (sqlc.narg(project_status)::text IS NULL OR project_status = sqlc.narg(project_status)::text)
  AND (sqlc.narg(category_id)::uuid IS NULL OR category_id = sqlc.narg(category_id)::uuid)
ORDER BY project_name ASC, category_name ASC;
