CREATE TABLE
    vendors (
        vendor_id UUID PRIMARY KEY DEFAULT gen_random_uuid (),
        name TEXT NOT NULL,
        contact TEXT,
        bank_account TEXT,
        notes TEXT,
        created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
        updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
    );

CREATE TABLE
    clients (
        client_id UUID PRIMARY KEY DEFAULT gen_random_uuid (),
        name TEXT NOT NULL,
        contact TEXT,
        created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
        updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
    );

CREATE TABLE
    categories (
        category_id UUID PRIMARY KEY DEFAULT gen_random_uuid (),
        name TEXT NOT NULL,
        is_active BOOLEAN NOT NULL DEFAULT TRUE
    );

CREATE TABLE
    projects (
        project_id UUID PRIMARY KEY DEFAULT gen_random_uuid (),
        client_id UUID NOT NULL, -- FK -> clients(client_id)
        code TEXT,
        name TEXT NOT NULL,
        status TEXT,
        contract_amount BIGINT NOT NULL,
        approved_at DATE,
        start_date DATE,
        end_date DATE,
        created_at TIMESTAMP,
        updated_at TIMESTAMP,
        CONSTRAINT fk_project_client FOREIGN KEY (client_id) REFERENCES clients (client_id)
    );

-- ---------------------------------------------------------------------------
-- termins (payment installments received from the client)
-- ---------------------------------------------------------------------------
CREATE TABLE
    termins (
        termin_id UUID PRIMARY KEY DEFAULT gen_random_uuid (),
        project_id UUID NOT NULL,
        sequence_no INT,
        label TEXT,
        amount BIGINT NOT NULL,
        due_date DATE NOT NULL,
        is_cancelled BOOLEAN,
        CONSTRAINT fk_termins_project FOREIGN KEY (project_id) REFERENCES projects (project_id)
    );

-- ---------------------------------------------------------------------------
-- project_budgets_per_cat
-- ---------------------------------------------------------------------------
CREATE TABLE
    project_budgets_per_cat (
        id UUID PRIMARY KEY DEFAULT gen_random_uuid (),
        project_id UUID NOT NULL,
        category_id UUID NOT NULL, -- FK -> categories(category_id)
        budget_amount BIGINT NOT NULL,
        CONSTRAINT fk_budgets_project FOREIGN KEY (project_id) REFERENCES projects (project_id),
        CONSTRAINT fk_budgets_category FOREIGN KEY (category_id) REFERENCES categories (category_id)
    );