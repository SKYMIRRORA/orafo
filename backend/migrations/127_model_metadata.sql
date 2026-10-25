-- Model descriptions and admission status are independent of provider routes,
-- credentials, price lists and existing runtime attempts.
CREATE TABLE model_metadata (
  id text PRIMARY KEY,
  revision bigint NOT NULL CHECK (revision > 0),
  document jsonb NOT NULL CHECK (jsonb_typeof(document) = 'object'),
  updated_by uuid NOT NULL REFERENCES users(id),
  updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE model_metadata_commands (
  id uuid PRIMARY KEY,
  actor_id uuid NOT NULL REFERENCES users(id),
  request_hash text NOT NULL,
  response jsonb NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now()
);
