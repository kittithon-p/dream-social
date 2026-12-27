-- +goose Up
-- People who may publish need no approval: the history says who released a version without one.
ALTER TABLE approval_history DROP CONSTRAINT approval_history_action_check;
ALTER TABLE approval_history ADD CONSTRAINT approval_history_action_check
  CHECK (action IN ('submitted', 'approved', 'rejected', 'changes_requested', 'commented', 'revoked', 'auto_approved', 'superseded', 'released'));
-- Back again after a Down: see there.
UPDATE approval_history SET action = 'released', comment = '' WHERE action = 'commented' AND comment = 'Released without an approval. (' || id || ')';
-- Whether whoever set the series up, or changed it last, could publish without an approval at that moment.
ALTER TABLE post_series ADD COLUMN skips_approval boolean NOT NULL DEFAULT false;

-- +goose Down
ALTER TABLE post_series DROP COLUMN skips_approval;
-- Nobody approved these versions, so the history must not say so. The id of the row tells the sentence from a comment a
-- person wrote, for the next Up.
UPDATE approval_history SET action = 'commented', comment = 'Released without an approval. (' || id || ')' WHERE action = 'released';
ALTER TABLE approval_history DROP CONSTRAINT approval_history_action_check;
ALTER TABLE approval_history ADD CONSTRAINT approval_history_action_check
  CHECK (action IN ('submitted', 'approved', 'rejected', 'changes_requested', 'commented', 'revoked', 'auto_approved', 'superseded'));
