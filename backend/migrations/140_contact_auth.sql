-- Login channels are platform settings, separate from workspace-owner authority.
-- Installation and upgrades never enable a channel or link an unverified profile.
CREATE TABLE auth_login_settings (
 singleton boolean PRIMARY KEY DEFAULT true CHECK(singleton),
 revision bigint NOT NULL DEFAULT 1 CHECK(revision > 0),
 email_enabled boolean NOT NULL DEFAULT false,
 phone_enabled boolean NOT NULL DEFAULT false,
 updated_at timestamptz NOT NULL DEFAULT now()
);
INSERT INTO auth_login_settings(singleton) VALUES(true);

CREATE TABLE auth_verified_contacts (
 user_id uuid NOT NULL REFERENCES users(id),
 method text NOT NULL CHECK(method IN ('email','phone')),
 address text NOT NULL,
 verified_at timestamptz NOT NULL DEFAULT now(),
 PRIMARY KEY(user_id,method), UNIQUE(method,address)
);

CREATE TABLE auth_contact_codes (
 id uuid PRIMARY KEY,
 purpose text NOT NULL CHECK(purpose IN ('login','bind')),
 method text NOT NULL CHECK(method IN ('email','phone')),
 address text NOT NULL,
 subject_user_id uuid REFERENCES users(id),
 -- A membership revision is monotonic even when disable/enable timestamps
 -- come from an older transaction. Unverified addresses retain the same empty shape.
 membership_revisions jsonb NOT NULL DEFAULT '{}' CHECK(jsonb_typeof(membership_revisions)='object'),
 settings_revision bigint NOT NULL,
 code_digest text NOT NULL,
 state text NOT NULL DEFAULT 'pending' CHECK(state IN ('pending','delivered','failed','consumed')),
 expires_at timestamptz NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX auth_contact_codes_expiry ON auth_contact_codes(expires_at);
CREATE INDEX auth_contact_codes_target ON auth_contact_codes(method,address);
CREATE INDEX auth_contact_codes_subject ON auth_contact_codes(subject_user_id,method);

-- Shared by every API process; no in-memory rate limit can protect provider cost.
CREATE TABLE auth_contact_limits (
 key text PRIMARY KEY,
 window_start timestamptz NOT NULL DEFAULT now(),
 hits integer NOT NULL DEFAULT 0 CHECK(hits >= 0),
 last_hit timestamptz
);
CREATE INDEX auth_contact_limits_expiry ON auth_contact_limits(window_start);

CREATE TABLE auth_contact_audit (
 id uuid PRIMARY KEY,
 actor_user_id uuid NOT NULL REFERENCES users(id),
 action text NOT NULL CHECK(action IN ('settings','bind','remove')),
 method text CHECK(method IN ('email','phone')),
 settings_revision bigint,
 created_at timestamptz NOT NULL DEFAULT now()
);
