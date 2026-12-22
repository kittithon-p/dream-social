-- +goose Up
-- Phase 4: OAuth 2.1 authorization server for MCP clients (ChatGPT, Claude) and MCP bookkeeping.
-- Clients are public (PKCE S256, token_endpoint_auth_method = none). Codes and tokens are stored only as SHA-256 digests.
CREATE TABLE oauth_clients (
  id                  uuid PRIMARY KEY DEFAULT uuidv7(),
  client_id           text NOT NULL UNIQUE CHECK (char_length(client_id) BETWEEN 8 AND 2048),
  client_name         text NOT NULL DEFAULT '' CHECK (char_length(client_name) <= 200),
  redirect_uris       text[] NOT NULL CHECK (cardinality(redirect_uris) BETWEEN 1 AND 20),
  metadata_url        text, -- CIMD: the HTTPS URL the metadata document was fetched from (= client_id)
  created_via         text NOT NULL CHECK (created_via IN ('dcr', 'cimd', 'static')),
  client_uri          text,
  logo_uri            text,
  metadata            jsonb NOT NULL DEFAULT '{}'::jsonb,
  metadata_expires_at timestamptz, -- CIMD cache expiry (HTTP cache headers, clamped)
  registration_ip     inet,
  disabled_at         timestamptz,
  created_at          timestamptz NOT NULL DEFAULT now(),
  updated_at          timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX oauth_clients_created_idx ON oauth_clients (created_via, created_at);

-- Authorization codes: 60 s, single use, bound to client + redirect URI + PKCE challenge + user + workspace + brands + scopes + resource.
CREATE TABLE oauth_authorization_codes (
  id                    uuid PRIMARY KEY DEFAULT uuidv7(),
  code_hash             bytea NOT NULL UNIQUE,
  client_id             text NOT NULL REFERENCES oauth_clients (client_id) ON DELETE CASCADE,
  user_id               uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
  workspace_id          uuid NOT NULL REFERENCES workspaces (id) ON DELETE CASCADE,
  brand_ids             uuid[], -- NULL = every brand the user can access (re-evaluated on every call)
  scopes                text[] NOT NULL CHECK (cardinality(scopes) > 0),
  resource              text NOT NULL,
  redirect_uri          text NOT NULL,
  code_challenge        text NOT NULL CHECK (char_length(code_challenge) BETWEEN 43 AND 128),
  code_challenge_method text NOT NULL CHECK (code_challenge_method = 'S256'),
  token_family_id       uuid, -- set on redemption; a second redemption revokes this family
  expires_at            timestamptz NOT NULL,
  used_at               timestamptz,
  created_at            timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX oauth_authorization_codes_expires_idx ON oauth_authorization_codes (expires_at);

-- Opaque access + refresh tokens. One row per issued pair; refresh rotation creates a new row in the same family.
-- Re-using a rotated refresh token revokes the whole family (RFC 9700 refresh token reuse detection).
CREATE TABLE oauth_tokens (
  id                 uuid PRIMARY KEY DEFAULT uuidv7(),
  family_id          uuid NOT NULL,
  client_id          text NOT NULL REFERENCES oauth_clients (client_id) ON DELETE CASCADE,
  user_id            uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
  workspace_id       uuid NOT NULL REFERENCES workspaces (id) ON DELETE CASCADE,
  brand_ids          uuid[],
  scopes             text[] NOT NULL CHECK (cardinality(scopes) > 0),
  resource           text NOT NULL, -- audience (RFC 8707), e.g. https://social.sunnybooks.com/mcp
  access_hash        bytea NOT NULL UNIQUE,
  refresh_hash       bytea UNIQUE,
  access_expires_at  timestamptz NOT NULL,
  refresh_expires_at timestamptz,
  rotated_at         timestamptz,
  revoked_at         timestamptz,
  revoked_reason     text,
  last_used_at       timestamptz,
  created_at         timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX oauth_tokens_family_idx ON oauth_tokens (family_id);
CREATE INDEX oauth_tokens_user_ws_idx ON oauth_tokens (user_id, workspace_id) WHERE revoked_at IS NULL;
CREATE INDEX oauth_tokens_expiry_idx ON oauth_tokens (refresh_expires_at);

-- Which OAuth client created a post through MCP (policy allow_ai_self_approval=false: the same client cannot approve it).
CREATE TABLE mcp_post_origins (
  post_id         uuid PRIMARY KEY REFERENCES posts (id) ON DELETE CASCADE,
  workspace_id    uuid NOT NULL REFERENCES workspaces (id) ON DELETE CASCADE,
  oauth_client_id text NOT NULL,
  user_id         uuid REFERENCES users (id) ON DELETE SET NULL,
  tool            text NOT NULL,
  created_at      timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX mcp_post_origins_ws_idx ON mcp_post_origins (workspace_id, oauth_client_id);

-- +goose Down
DROP TABLE IF EXISTS mcp_post_origins;
DROP TABLE IF EXISTS oauth_tokens;
DROP TABLE IF EXISTS oauth_authorization_codes;
DROP TABLE IF EXISTS oauth_clients;
