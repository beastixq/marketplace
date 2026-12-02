\getenv replication_password REPLICATION_PASSWORD

SELECT 'CREATE ROLE marketplace_replicator LOGIN REPLICATION'
WHERE NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'marketplace_replicator')
\gexec

ALTER ROLE marketplace_replicator LOGIN REPLICATION PASSWORD :'replication_password';
