DELETE FROM transactions
WHERE project_id IN (
    SELECT project_id
    FROM projects
    WHERE code = 'DEMO-SEED-100-TX'
);

DELETE FROM projects
WHERE code = 'DEMO-SEED-100-TX';
