ALTER TABLE orders
    ADD COLUMN payment_status VARCHAR(20) NOT NULL DEFAULT 'unverified',
    ADD COLUMN verified_at DATETIME NULL,
    ADD COLUMN verified_by BIGINT UNSIGNED NULL,
    ADD COLUMN verification_note VARCHAR(255) NULL;

CREATE INDEX idx_orders_payment_status ON orders (payment_status);

ALTER TABLE orders
    ADD CONSTRAINT fk_orders_verified_by FOREIGN KEY (verified_by) REFERENCES users (id) ON DELETE SET NULL;
