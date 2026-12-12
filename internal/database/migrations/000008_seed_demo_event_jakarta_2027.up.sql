DO $$
DECLARE
    demo_client_id UUID;
    demo_project_id INT;
    demo_user_id UUID;
    inserted_count INT;
BEGIN
    IF EXISTS (
        SELECT 1
        FROM projects
        WHERE code = 'DEMO-EVENT-JKT-2027'
    ) THEN
        RAISE EXCEPTION 'Demo event project code already exists';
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

    INSERT INTO clients (name, contact)
    VALUES (
        'PT Sagara Teknologi Nusantara',
        'Finance team | finance@sagara.example | +62 21 5550 0188'
    )
    RETURNING client_id INTO demo_client_id;

    INSERT INTO projects (
        client_id,
        code,
        name,
        description,
        status,
        contract_amount,
        approved_at,
        start_date,
        end_date,
        created_at,
        updated_at
    )
    VALUES (
        demo_client_id,
        'DEMO-EVENT-JKT-2027',
        'Sagara Product Launch Jakarta 2027',
        'A two-day product launch for 600 guests at JIExpo Kemayoran, covering venue, stage and AV production, catering, guest logistics, and event staffing.',
        'active',
        1250000000,
        DATE '2026-11-20',
        DATE '2026-12-01',
        DATE '2027-03-21',
        CURRENT_TIMESTAMP,
        CURRENT_TIMESTAMP
    )
    RETURNING project_id INTO demo_project_id;

    INSERT INTO vendors (name, contact, notes)
    VALUES
        ('JIExpo Event Services', 'venue@jiexpo.example | +62 21 2664 5000', 'DEMO-EVENT-JKT-2027 | Venue rental and event operations for the Sagara product launch.'),
        ('Garuda Kreasi Produksi', 'production@gkp.example | +62 21 5550 0210', 'DEMO-EVENT-JKT-2027 | Stage, lighting, sound, and LED wall production.'),
        ('Rasa Kota Catering', 'events@rasakota.example | +62 21 5550 0310', 'DEMO-EVENT-JKT-2027 | Guest catering and crew meals.'),
        ('Hotel Cempaka Kemayoran', 'groups@cempaka.example | +62 21 5550 0410', 'DEMO-EVENT-JKT-2027 | Accommodation for out-of-town speakers and production crew.'),
        ('Lintas Acara Logistik', 'ops@lintasacara.example | +62 21 5550 0510', 'DEMO-EVENT-JKT-2027 | Local transport, loading, and event-day logistics.'),
        ('Ruang Cetak Jakarta', 'studio@ruangcetak.example | +62 21 5550 0610', 'DEMO-EVENT-JKT-2027 | Badges, signage, and printed event materials.');

    INSERT INTO termins (project_id, sequence_no, label, amount, due_date, is_cancelled)
    VALUES
        (demo_project_id, 1, 'Booking fee - 30%', 375000000, DATE '2026-12-15', FALSE),
        (demo_project_id, 2, 'Production milestone - 40%', 500000000, DATE '2027-02-01', FALSE),
        (demo_project_id, 3, 'Event completion - 30%', 375000000, DATE '2027-03-25', FALSE);

    INSERT INTO project_budgets_per_cat (project_id, category_id, budget_amount)
    SELECT demo_project_id, category.category_id, budget.budget_amount
    FROM (
        VALUES
            ('Biaya Personil', 180000000::BIGINT),
            ('Biaya Sewa', 150000000::BIGINT),
            ('Biaya Perjalanan Dinas', 45000000::BIGINT),
            ('Biaya Akomodasi', 60000000::BIGINT),
            ('Belanja Habis Pakai', 95000000::BIGINT),
            ('Biaya Lainnya', 350000000::BIGINT)
    ) AS budget(category_name, budget_amount)
    JOIN categories AS category ON category.name = budget.category_name;

    GET DIAGNOSTICS inserted_count = ROW_COUNT;
    IF inserted_count <> 6 THEN
        RAISE EXCEPTION 'Expected 6 event budget categories, inserted %', inserted_count;
    END IF;

    WITH demo_transactions (
        direction,
        amount,
        stage,
        transaction_date,
        category_name,
        vendor_name,
        termin_label,
        description,
        reference
    ) AS (
        VALUES
            ('in'::direction, 375000000::BIGINT, 'realized'::stage, DATE '2026-12-10', NULL::TEXT, NULL::TEXT, 'Booking fee - 30%', 'Client booking fee received (30% contract milestone)', 'SAGARA-INV-2026-001'),
            ('out'::direction, 45000000::BIGINT, 'realized'::stage, DATE '2026-12-05', 'Biaya Sewa', 'JIExpo Event Services', NULL::TEXT, 'JIExpo hall booking deposit', 'JIE-DEP-2026-117'),
            ('out'::direction, 60000000::BIGINT, 'realized'::stage, DATE '2026-12-08', 'Biaya Lainnya', 'Garuda Kreasi Produksi', NULL::TEXT, 'Stage and AV production advance payment', 'GKP-ADV-2026-044'),
            ('out'::direction, 30000000::BIGINT, 'planned'::stage, DATE '2027-01-15', 'Biaya Sewa', 'JIExpo Event Services', NULL::TEXT, 'Remaining venue rental balance', 'JIE-BAL-2027-117'),
            ('out'::direction, 90000000::BIGINT, 'planned'::stage, DATE '2027-02-01', 'Biaya Lainnya', 'Garuda Kreasi Produksi', NULL::TEXT, 'Stage, lighting, sound, and LED wall production balance', 'GKP-BAL-2027-044'),
            ('out'::direction, 42000000::BIGINT, 'planned'::stage, DATE '2027-03-05', 'Biaya Lainnya', 'Rasa Kota Catering', NULL::TEXT, 'Catering for 600 guests across two event days', 'RK-CAT-2027-208'),
            ('out'::direction, 18000000::BIGINT, 'planned'::stage, DATE '2027-03-10', 'Biaya Akomodasi', 'Hotel Cempaka Kemayoran', NULL::TEXT, 'Hotel rooms for speakers and production crew', 'HC-GRP-2027-063'),
            ('out'::direction, 12000000::BIGINT, 'planned'::stage, DATE '2027-03-12', 'Biaya Perjalanan Dinas', 'Lintas Acara Logistik', NULL::TEXT, 'Airport transfers and local transport for event team', 'LAL-TRN-2027-031'),
            ('out'::direction, 8500000::BIGINT, 'planned'::stage, DATE '2027-03-14', 'Belanja Habis Pakai', 'Ruang Cetak Jakarta', NULL::TEXT, 'Guest badges, directional signage, and printed programs', 'RCJ-PRN-2027-092'),
            ('out'::direction, 24000000::BIGINT, 'planned'::stage, DATE '2027-03-15', 'Biaya Personil', NULL::TEXT, NULL::TEXT, 'Event crew, registration staff, and stage managers', 'PAY-EVENT-2027-014'),
            ('out'::direction, 15000000::BIGINT, 'planned'::stage, DATE '2027-03-16', 'Biaya Personil', NULL::TEXT, NULL::TEXT, 'Freelance photographers and event documentation', 'PAY-EVENT-2027-015'),
            ('out'::direction, 22000000::BIGINT, 'planned'::stage, DATE '2027-03-17', 'Biaya Lainnya', NULL::TEXT, NULL::TEXT, 'Guest speaker and moderator honoraria', 'HON-SPEAKER-2027-006'),
            ('in'::direction, 500000000::BIGINT, 'planned'::stage, DATE '2027-02-01', NULL::TEXT, NULL::TEXT, 'Production milestone - 40%', 'Client production milestone payment (40% contract milestone)', 'SAGARA-INV-2027-002'),
            ('in'::direction, 375000000::BIGINT, 'planned'::stage, DATE '2027-03-25', NULL::TEXT, NULL::TEXT, 'Event completion - 30%', 'Client final payment after event completion (30% contract milestone)', 'SAGARA-INV-2027-003')
    )
    INSERT INTO transactions (
        project_id,
        direction,
        amount,
        stage,
        transaction_date,
        category_id,
        vendor_id,
        termin_id,
        description,
        reference,
        created_by
    )
    SELECT
        demo_project_id,
        demo_transactions.direction,
        demo_transactions.amount,
        demo_transactions.stage,
        demo_transactions.transaction_date,
        category.category_id,
        vendor.vendor_id,
        termin.termin_id,
        demo_transactions.description,
        demo_transactions.reference,
        demo_user_id
    FROM demo_transactions
    LEFT JOIN categories AS category ON category.name = demo_transactions.category_name
    LEFT JOIN vendors AS vendor
        ON vendor.name = demo_transactions.vendor_name
        AND vendor.notes LIKE 'DEMO-EVENT-JKT-2027 | %'
    LEFT JOIN termins AS termin
        ON termin.project_id = demo_project_id
        AND termin.label = demo_transactions.termin_label;

    GET DIAGNOSTICS inserted_count = ROW_COUNT;
    IF inserted_count <> 14 THEN
        RAISE EXCEPTION 'Expected 14 demo event transactions, inserted %', inserted_count;
    END IF;
END;
$$;
