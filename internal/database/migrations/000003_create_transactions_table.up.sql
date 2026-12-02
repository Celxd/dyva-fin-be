CREATE TYPE stage AS ENUM ('realized', 'planned');

CREATE TYPE direction AS ENUM ('in', 'out');

CREATE TABLE
    transactions (
        transaction_id UUID PRIMARY KEY DEFAULT gen_random_uuid (),
        project_id UUID NOT NULL,
        direction direction DEFAULT 'out',
        amount INTEGER NOT NULL,
        stage stage DEFAULT 'planned',
        transaction_date DATE NOT NULL,
        category_id INT,
        vendor_id UUID,
        termin_id INT,
        description TEXT NOT NULL,
        reference TEXT,
        is_refund BOOLEAN NOT NULL DEFAULT FALSE,
        is_void BOOLEAN NOT NULL DEFAULT FALSE,
        created_by UUID NOT NULL,
        created_at TIMESTAMP NOT NULL DEFAULT NOW (),
        updated_at TIMESTAMP NOT NULL DEFAULT NOW (),
        CONSTRAINT fk_transactions_user FOREIGN KEY (created_by) REFERENCES users (user_id)
    );