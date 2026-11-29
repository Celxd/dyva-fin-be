ALTER TABLE users
    DROP CONSTRAINT users_email_key,
    ALTER COLUMN email DROP NOT NULL;
