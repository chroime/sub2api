-- Retain a request snapshot independently of the short moderation excerpt.
-- NULL identifies older/evidence-only records whose request was not captured.
ALTER TABLE content_moderation_logs
    ADD COLUMN IF NOT EXISTS input_content TEXT;
