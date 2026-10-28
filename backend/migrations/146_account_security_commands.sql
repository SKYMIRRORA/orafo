-- No passwords, password hashes, cookies or CSRF tokens are retained in receipts.
CREATE TABLE account_security_commands (
 actor_id uuid NOT NULL REFERENCES users(id),
 request_id uuid NOT NULL,
 session_id uuid NOT NULL,
 kind text NOT NULL CHECK(kind IN ('password','revoke_sessions')),
 request_hash text NOT NULL CHECK(request_hash ~ '^[0-9a-f]{64}$'),
 response jsonb NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now(),
 PRIMARY KEY(actor_id,request_id)
);
CREATE TABLE account_password_checks (
 actor_id uuid PRIMARY KEY REFERENCES users(id),
 hits integer NOT NULL CHECK(hits BETWEEN 1 AND 8),
 window_start timestamptz NOT NULL
);
