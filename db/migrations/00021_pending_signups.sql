-- +goose Up
-- Self-service sign-up creates an account only after the address is proven: until then only the address and the hash
-- of the e-mailed token are kept. Nothing a stranger typed (password, name) is stored.
CREATE TABLE pending_signups (
  id         uuid PRIMARY KEY DEFAULT uuidv7(),
  email      text NOT NULL CHECK (email = lower(email) AND char_length(email) BETWEEN 3 AND 254),
  token_hash bytea NOT NULL UNIQUE,
  expires_at timestamptz NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX pending_signups_email_idx ON pending_signups (email);
CREATE INDEX pending_signups_expires_idx ON pending_signups (expires_at);

-- +goose Down
DROP TABLE IF EXISTS pending_signups;
