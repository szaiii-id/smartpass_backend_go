ALTER TABLE orders DROP FOREIGN KEY fk_orders_verified_by;
DROP INDEX idx_orders_payment_status ON orders;
ALTER TABLE orders
    DROP COLUMN verification_note,
    DROP COLUMN verified_by,
    DROP COLUMN verified_at,
    DROP COLUMN payment_status;
