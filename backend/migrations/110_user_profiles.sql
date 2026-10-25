-- Public-facing display names are independent of users.name (the login name).
CREATE TABLE user_profiles (
 user_id uuid PRIMARY KEY REFERENCES users(id),
 display_name text NOT NULL CHECK (char_length(display_name) BETWEEN 1 AND 40),
 revision bigint NOT NULL CHECK (revision > 0),
 updated_at timestamptz NOT NULL DEFAULT now()
);
