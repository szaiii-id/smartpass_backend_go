UPDATE orders SET status = 'cancelled' WHERE status = 'expired';
ALTER TABLE orders
    DROP CHECK chk_orders_status,
    ADD CONSTRAINT chk_orders_status CHECK (status IN ('pending', 'paid', 'cancelled'));
ALTER TABLE orders DROP INDEX idx_orders_status_expires_at;
ALTER TABLE orders DROP COLUMN expires_at;
