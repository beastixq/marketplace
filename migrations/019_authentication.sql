-- +goose Up
CREATE SCHEMA authentication;

CREATE TABLE authentication.auth_state (
    user_id BIGINT PRIMARY KEY REFERENCES public.users(id) ON DELETE CASCADE,
    failed_attempts INTEGER NOT NULL CHECK (failed_attempts BETWEEN 0 AND 5),
    locked_until TIMESTAMPTZ,
    CHECK ((failed_attempts = 5) = (locked_until IS NOT NULL))
);

CREATE TABLE authentication.auth_challenges (
    id UUID NOT NULL UNIQUE,
    user_id BIGINT NOT NULL REFERENCES public.users(id) ON DELETE CASCADE,
    purpose TEXT NOT NULL CHECK (purpose IN ('login', 'recovery')),
    digest BYTEA NOT NULL CHECK (octet_length(digest) = 32),
    created_at TIMESTAMPTZ NOT NULL,
    expires_at TIMESTAMPTZ NOT NULL CHECK (expires_at > created_at),
    failed_attempts INTEGER NOT NULL CHECK (failed_attempts BETWEEN 0 AND 5),
    PRIMARY KEY (user_id, purpose)
);

-- +goose Down
DROP TABLE authentication.auth_challenges;
DROP TABLE authentication.auth_state;
DROP SCHEMA authentication;
