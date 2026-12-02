-- +goose Up
CREATE ROLE marketplace_reader LOGIN;
GRANT USAGE ON SCHEMA public TO marketplace_reader;
GRANT SELECT ON ALL TABLES IN SCHEMA public TO marketplace_reader;
ALTER DEFAULT PRIVILEGES IN SCHEMA public GRANT SELECT ON TABLES TO marketplace_reader;

-- +goose Down
ALTER DEFAULT PRIVILEGES IN SCHEMA public REVOKE SELECT ON TABLES FROM marketplace_reader;
REVOKE SELECT ON ALL TABLES IN SCHEMA public FROM marketplace_reader;
REVOKE USAGE ON SCHEMA public FROM marketplace_reader;
DROP ROLE marketplace_reader;
