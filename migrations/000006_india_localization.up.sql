ALTER TABLE users
    ADD COLUMN phone TEXT,
    ADD COLUMN state TEXT,
    ADD COLUMN pincode TEXT;

ALTER TABLE users
    ADD CONSTRAINT users_indian_phone_format
        CHECK (phone IS NULL OR phone ~ '^\+91[6-9][0-9]{9}$'),
    ADD CONSTRAINT users_indian_pincode_format
        CHECK (pincode IS NULL OR pincode ~ '^[1-9][0-9]{5}$');

CREATE UNIQUE INDEX idx_users_phone_unique ON users (phone) WHERE phone IS NOT NULL;

ALTER TABLE invoices
    ADD COLUMN currency TEXT NOT NULL DEFAULT 'INR' CHECK (currency = 'INR'),
    ADD COLUMN tax_details JSONB NOT NULL DEFAULT '{}'::jsonb;
