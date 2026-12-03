DO $$
DECLARE
    demo_project_id INT;
    demo_user_id UUID;
    inserted_count INT;
BEGIN
    IF EXISTS (
        SELECT 1
        FROM projects
        WHERE code = 'DEMO-SEED-100-TX'
    ) THEN
        RAISE EXCEPTION 'Demo seed project code already exists';
    END IF;

    SELECT user_id
    INTO demo_user_id
    FROM users
    WHERE email = 'dyvafintrack@gmail.com'
    ORDER BY created_at
    LIMIT 1;

    IF demo_user_id IS NULL THEN
        RAISE EXCEPTION 'Demo seed requires the seeded superuser';
    END IF;

    INSERT INTO projects (
        code,
        name,
        description,
        status,
        contract_amount,
        start_date,
        end_date,
        created_at,
        updated_at
    )
    VALUES (
        'DEMO-SEED-100-TX',
        'Demo Construction Project',
        'Sample project and transactions created by migration 000007.',
        'completed',
        150000000,
        DATE '2026-01-01',
        DATE '2026-04-10',
        CURRENT_TIMESTAMP,
        CURRENT_TIMESTAMP
    )
    RETURNING project_id INTO demo_project_id;

    INSERT INTO transactions (
        project_id,
        direction,
        amount,
        stage,
        transaction_date,
        category_id,
        description,
        reference,
        created_by
    )
    SELECT
        demo_project_id,
        CASE WHEN item_no % 5 = 0 THEN 'in'::direction ELSE 'out'::direction END,
        250000 + (item_no * 12500),
        CASE WHEN item_no % 4 = 0 THEN 'planned'::stage ELSE 'realized'::stage END,
        DATE '2026-01-01' + (item_no - 1),
        (
            SELECT category_id
            FROM categories
            ORDER BY category_id
            OFFSET ((item_no - 1) % 6)
            LIMIT 1
        ),
        'Demo transaction #' || lpad(item_no::text, 3, '0'),
        'DEMO-TRX-' || lpad(item_no::text, 3, '0'),
        demo_user_id
    FROM generate_series(1, 100) AS series(item_no);

    GET DIAGNOSTICS inserted_count = ROW_COUNT;
    IF inserted_count <> 100 THEN
        RAISE EXCEPTION 'Expected 100 demo transactions, inserted %', inserted_count;
    END IF;
END;
$$;
