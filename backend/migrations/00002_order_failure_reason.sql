-- +goose Up
-- Why a payment failed ("Card declined", "Insufficient funds"), shown on the
-- order page. Only set when status = 'failed'.
ALTER TABLE orders ADD COLUMN failure_reason text;
ALTER TABLE orders ADD CONSTRAINT orders_failure_reason_chk
    CHECK (failure_reason IS NULL OR status = 'failed');

-- +goose Down
ALTER TABLE orders DROP CONSTRAINT IF EXISTS orders_failure_reason_chk;
ALTER TABLE orders DROP COLUMN IF EXISTS failure_reason;
