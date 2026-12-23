-- "The answer was lost", made on our side only: the platform accepts the post, and saving that fact here fails.
-- Run with: psql "$DATABASE_URL" -v target='<destination id from: go run ./scripts/trial targets>' -f scripts/trial/lose-answer.sql
-- Undo with restore-answer.sql as soon as the post is visible on the platform.
CREATE OR REPLACE FUNCTION trial_lose_answer() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  RAISE EXCEPTION 'trial: the answer is lost on purpose';
END $$;
CREATE TRIGGER trial_lose_answer BEFORE UPDATE ON post_targets FOR EACH ROW
  WHEN (OLD.id = :'target'::uuid AND NEW.status = 'PUBLISHED') EXECUTE FUNCTION trial_lose_answer();
