DELETE FROM vendors
WHERE vendor_id IN (
    SELECT transactions.vendor_id
    FROM transactions
    JOIN projects ON projects.project_id = transactions.project_id
    WHERE projects.code = 'DEMO-EVENT-JKT-2027'
      AND transactions.vendor_id IS NOT NULL
);

DELETE FROM transactions
WHERE project_id IN (
    SELECT project_id
    FROM projects
    WHERE code = 'DEMO-EVENT-JKT-2027'
);

DELETE FROM project_budgets_per_cat
WHERE project_id IN (
    SELECT project_id
    FROM projects
    WHERE code = 'DEMO-EVENT-JKT-2027'
);

DELETE FROM termins
WHERE project_id IN (
    SELECT project_id
    FROM projects
    WHERE code = 'DEMO-EVENT-JKT-2027'
);

DELETE FROM projects
WHERE code = 'DEMO-EVENT-JKT-2027';

DELETE FROM clients
WHERE name = 'PT Sagara Teknologi Nusantara'
  AND contact = 'Finance team | finance@sagara.example | +62 21 5550 0188';
