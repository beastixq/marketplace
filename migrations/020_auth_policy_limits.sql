-- +goose Up
ALTER TABLE authentication.auth_state
    DROP CONSTRAINT auth_state_failed_attempts_check,
    DROP CONSTRAINT auth_state_check,
    ADD CONSTRAINT auth_state_failed_attempts_check CHECK (failed_attempts >= 0),
    ADD CONSTRAINT auth_state_check CHECK (locked_until IS NULL OR failed_attempts > 0);

ALTER TABLE authentication.auth_challenges
    DROP CONSTRAINT auth_challenges_failed_attempts_check,
    ADD CONSTRAINT auth_challenges_failed_attempts_check CHECK (failed_attempts >= 0);

-- +goose Down
ALTER TABLE authentication.auth_challenges
    DROP CONSTRAINT auth_challenges_failed_attempts_check,
    ADD CONSTRAINT auth_challenges_failed_attempts_check CHECK (failed_attempts BETWEEN 0 AND 5);

ALTER TABLE authentication.auth_state
    DROP CONSTRAINT auth_state_failed_attempts_check,
    DROP CONSTRAINT auth_state_check,
    ADD CONSTRAINT auth_state_failed_attempts_check CHECK (failed_attempts BETWEEN 0 AND 5),
    ADD CONSTRAINT auth_state_check CHECK ((failed_attempts = 5) = (locked_until IS NOT NULL));
