-- +goose Up
-- The delivery state of older challenges is unknown; require a fresh code.
ALTER TABLE authentication.auth_challenges
    ADD COLUMN sent BOOLEAN NOT NULL DEFAULT FALSE;

-- +goose Down
ALTER TABLE authentication.auth_challenges DROP COLUMN sent;
