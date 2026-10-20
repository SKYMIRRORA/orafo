ALTER TABLE billing_subscriptions ADD COLUMN source text NOT NULL DEFAULT 'purchase' CHECK(source IN ('purchase','developer'));
ALTER TABLE billing_grants ADD COLUMN source text NOT NULL DEFAULT 'purchase' CHECK(source IN ('purchase','developer'));
ALTER TABLE billing_grants ALTER COLUMN order_id DROP NOT NULL;
ALTER TABLE billing_grants ADD CONSTRAINT billing_grant_origin CHECK (
 (source='purchase' AND order_id IS NOT NULL) OR
 (source='developer' AND order_id IS NULL AND bucket='subscription')
);
