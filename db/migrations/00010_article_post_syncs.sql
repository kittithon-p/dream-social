-- +goose Up
-- Records, per post made from an article, which article revision and content the post has already been checked against,
-- so a repeated or late source event never cancels a post again after a person re-approved it.
CREATE TABLE article_post_syncs (
  post_id          uuid PRIMARY KEY REFERENCES posts (id) ON DELETE CASCADE,
  workspace_id     uuid NOT NULL REFERENCES workspaces (id) ON DELETE CASCADE,
  article_id       uuid NOT NULL REFERENCES articles (id) ON DELETE CASCADE,
  handled_revision integer NOT NULL,
  handled_hash     bytea NOT NULL,
  waiting_revision integer, -- set while a target is still publishing, so people are told only once
  updated_at       timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX article_post_syncs_article_idx ON article_post_syncs (article_id);

-- The previous webhook secret stops working at this time after a rotation.
ALTER TABLE integrations ADD COLUMN webhook_secret_prev_expires_at timestamptz;

-- +goose Down
ALTER TABLE integrations DROP COLUMN webhook_secret_prev_expires_at;
DROP TABLE article_post_syncs;
