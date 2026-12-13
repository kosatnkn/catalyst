-- Schema of the `account` table used by the demo account feature
-- (account_retriever_postgres.go and account_persister_postgres.go).
--
-- Apply it to the database in `db.*` config before calling the `/accounts` endpoints, ex:
--   psql -h localhost -U <user> -d <database> -f persistence/postgres/schema.sql

CREATE TABLE IF NOT EXISTS account (
    id       INTEGER GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    owner    TEXT             NOT NULL UNIQUE,
    currency CHAR(3)          NOT NULL,
    balance  DOUBLE PRECISION NOT NULL DEFAULT 0
);
