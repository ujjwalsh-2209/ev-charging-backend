ALTER TABLE invoices
    DROP COLUMN tax_details,
    DROP COLUMN currency;

DROP INDEX IF EXISTS idx_users_phone_unique;

ALTER TABLE users
    DROP CONSTRAINT users_indian_pincode_format,
    DROP CONSTRAINT users_indian_phone_format,
    DROP COLUMN pincode,
    DROP COLUMN state,
    DROP COLUMN phone;
