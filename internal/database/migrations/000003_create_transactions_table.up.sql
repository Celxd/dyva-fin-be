CREATE TABLE transactions(
    transaction_id   UUID PRIMARY KEY DEFAULT gen_random_uuid (),
    project_id       UUID NOT NULL,
    direction        VARCHAR(255) NOT NULL,
    amount           INTEGER NOT NULL,
    transaction_date DATE NOT NULL,
    category_id      UUID NOT NULL,
    vendor_id        UUID NOT NULL,
    termin_id        UUID NOT NULL,
    description      VARCHAR(255),
    reference        VARCHAR(255),
    is_refund        BOOLEAN NOT NULL DEFAULT FALSE,
    is_void          BOOLEAN NOT NULL DEFAULT FALSE,
    created_by       UUID NOT NULL,
    created_at       TIMESTAMP NOT NULL DEFAULT NOW(),
    updated_at       TIMESTAMP NOT NULL DEFAULT NOW(),
    CONSTRAINT fk_transactions_user FOREIGN KEY (created_by) REFERENCES users (user_id)
);