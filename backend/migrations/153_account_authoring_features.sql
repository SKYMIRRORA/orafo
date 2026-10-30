-- Private authoring preferences are scoped to both current actor and workspace.
CREATE TABLE account_authoring_documents (
 workspace_id uuid NOT NULL REFERENCES workspaces(id),
 actor_id uuid NOT NULL REFERENCES users(id),
 revision bigint NOT NULL CHECK(revision > 0),
 document jsonb NOT NULL CHECK(jsonb_typeof(document)='object' AND octet_length(document::text)<=3000000),
 updated_at timestamptz NOT NULL DEFAULT now(),
 PRIMARY KEY(workspace_id,actor_id)
);

CREATE TABLE billing_redemption_codes (
 id uuid PRIMARY KEY,
 workspace_id uuid NOT NULL REFERENCES workspaces(id),
 issuer_id uuid NOT NULL REFERENCES users(id),
 request_id uuid NOT NULL,
 request_hash text NOT NULL CHECK(request_hash ~ '^[0-9a-f]{64}$'),
 code_hash text NOT NULL UNIQUE CHECK(code_hash ~ '^[0-9a-f]{64}$'),
 credits bigint NOT NULL CHECK(credits BETWEEN 1 AND 5000000),
 expires_at timestamptz NOT NULL,
 max_uses integer NOT NULL CHECK(max_uses BETWEEN 1 AND 100),
 uses integer NOT NULL DEFAULT 0 CHECK(uses>=0 AND uses<=max_uses),
 created_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE(workspace_id,issuer_id,request_id)
);

-- Add a real, bounded top-up origin without changing historical grant rows or spend ordering.
ALTER TABLE billing_grants DROP CONSTRAINT billing_grants_source_check;
ALTER TABLE billing_grants ADD CONSTRAINT billing_grants_source_check CHECK(source IN ('purchase','developer','allowance','redemption'));
ALTER TABLE billing_grants DROP CONSTRAINT billing_grant_origin;
ALTER TABLE billing_grants ADD CONSTRAINT billing_grant_origin CHECK (
 (source='purchase' AND order_id IS NOT NULL AND bucket IN ('subscription','topup')) OR
 (source='developer' AND order_id IS NULL AND bucket='subscription') OR
 (source='allowance' AND order_id IS NULL AND bucket IN ('daily','trial')) OR
 (source='redemption' AND order_id IS NULL AND bucket='topup')
);

CREATE TABLE billing_redemption_requests (
 workspace_id uuid NOT NULL REFERENCES workspaces(id),
 actor_id uuid NOT NULL REFERENCES users(id),
 request_id uuid NOT NULL,
 code_id uuid NOT NULL REFERENCES billing_redemption_codes(id),
 request_hash text NOT NULL CHECK(request_hash ~ '^[0-9a-f]{64}$'),
 grant_id uuid NOT NULL UNIQUE REFERENCES billing_grants(id),
 credits bigint NOT NULL CHECK(credits>0),
 redeemed_at timestamptz NOT NULL DEFAULT now(),
 PRIMARY KEY(workspace_id,actor_id,request_id),
 UNIQUE(code_id,actor_id)
);
