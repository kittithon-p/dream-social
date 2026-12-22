-- +goose Up
-- Supported interface languages come from the registry (apps/web/i18n/registry.json) and content languages are any
-- BCP 47 tag; both are validated in Go, so adding a language needs no schema change. Stored values are not rewritten.
ALTER TABLE users DROP CONSTRAINT users_locale_check, ALTER COLUMN locale SET DEFAULT 'en';
ALTER TABLE workspaces DROP CONSTRAINT workspaces_locale_check, ALTER COLUMN locale SET DEFAULT 'en', ALTER COLUMN currency SET DEFAULT 'USD';
ALTER TABLE brands DROP CONSTRAINT brands_default_language_check, ALTER COLUMN default_language SET DEFAULT 'en';

-- +goose Down
-- The old schema knows only th and en.
UPDATE users SET locale = 'en' WHERE locale NOT IN ('th', 'en');
UPDATE workspaces SET locale = 'en' WHERE locale NOT IN ('th', 'en');
UPDATE brands SET default_language = 'en' WHERE default_language NOT IN ('th', 'en');
ALTER TABLE users ADD CONSTRAINT users_locale_check CHECK (locale IN ('th', 'en')), ALTER COLUMN locale SET DEFAULT 'th';
ALTER TABLE workspaces ADD CONSTRAINT workspaces_locale_check CHECK (locale IN ('th', 'en')), ALTER COLUMN locale SET DEFAULT 'th',
  ALTER COLUMN currency SET DEFAULT 'THB';
ALTER TABLE brands ADD CONSTRAINT brands_default_language_check CHECK (default_language IN ('th', 'en')), ALTER COLUMN default_language SET DEFAULT 'th';
