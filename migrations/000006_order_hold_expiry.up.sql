-- Orders hold event quota from creation until payment or expiry.
ALTER TABLE orders
    ADD COLUMN expires_at DATETIME NULL AFTER payment_proof,
    ADD KEY idx_orders_status_expires_at (status, expires_at);

ALTER TABLE orders
    DROP CHECK chk_orders_status,
    ADD CONSTRAINT chk_orders_status CHECK (status IN ('pending', 'paid', 'cancelled', 'expired'));

-- Pending orders created by the previous version never held quota, so they
-- must not enter the expiry path (releasing them would inflate quota). Close
-- them instead; the customer simply creates a fresh order under the new rule.
UPDATE orders
SET status = 'cancelled'
WHERE status = 'pending';
