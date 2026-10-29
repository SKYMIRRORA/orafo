ALTER TABLE billing_grants DROP CONSTRAINT billing_grants_source_check;
ALTER TABLE billing_grants ADD CONSTRAINT billing_grants_source_check CHECK (source IN ('purchase','developer','allowance','redemption'));
ALTER TABLE billing_grants DROP CONSTRAINT billing_grant_origin;
ALTER TABLE billing_grants ADD CONSTRAINT billing_grant_origin CHECK (
 (source='purchase' AND order_id IS NOT NULL AND bucket IN ('subscription','topup')) OR
 (source='developer' AND order_id IS NULL AND bucket='subscription') OR
 (source='allowance' AND order_id IS NULL AND bucket IN ('daily','trial')) OR
 (source='redemption' AND order_id IS NULL AND bucket='topup')
);

CREATE TABLE billing_redemptions (
 id uuid PRIMARY KEY,
 workspace_id uuid NOT NULL REFERENCES workspaces(id),
 actor_id uuid NOT NULL REFERENCES users(id),
 code_digest text NOT NULL CHECK (char_length(code_digest)=64),
 grant_id uuid NOT NULL REFERENCES billing_grants(id),
 credits bigint NOT NULL CHECK (credits>0),
 created_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE (workspace_id, code_digest)
);

CREATE TABLE billing_plan_intents (
 workspace_id uuid PRIMARY KEY REFERENCES workspaces(id),
 actor_id uuid NOT NULL REFERENCES users(id),
 tier text NOT NULL,
 cycle text NOT NULL CHECK (cycle IN ('month','year')),
 revision bigint NOT NULL DEFAULT 1 CHECK (revision>=1),
 active boolean NOT NULL DEFAULT true,
 updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE account_preferences (
 workspace_id uuid NOT NULL REFERENCES workspaces(id),
 user_id uuid NOT NULL REFERENCES users(id),
 appearance text NOT NULL DEFAULT 'dark' CHECK (appearance IN ('dark','light')),
 watermark_show boolean NOT NULL DEFAULT true,
 watermark_text text NOT NULL DEFAULT 'AI生成' CHECK (char_length(watermark_text) BETWEEN 1 AND 8),
 plugin_ids jsonb NOT NULL DEFAULT '[]'::jsonb,
 plugins_all_disabled boolean NOT NULL DEFAULT false,
 budget_enabled boolean NOT NULL DEFAULT false,
 budget_threshold bigint NOT NULL DEFAULT 1000 CHECK (budget_threshold BETWEEN 1 AND 10000000),
 generation text NOT NULL DEFAULT 'manual' CHECK (generation IN ('manual','automatic')),
 revision bigint NOT NULL DEFAULT 1 CHECK (revision>=1),
 updated_at timestamptz NOT NULL DEFAULT now(),
 PRIMARY KEY (workspace_id, user_id)
);
