-- Runs once, as the bootstrap superuser, when the stack's PostgreSQL is first initialised, as the cluster does in production.
-- The roles log in with a client certificate only, so they have no password.
--   harper_admin  owns the database and so the tables; harper-pad-admin applies the migrations as this role.
--   harper_sync   the public API's role: only the row-level grants of the migrations (no DDL, no ownership).
--   harper_ui     the admin UI's role: only the grants of migration 0003 (no DDL, no ownership, no notes).
CREATE ROLE harper_admin LOGIN;
CREATE ROLE harper_sync LOGIN;
CREATE ROLE harper_ui LOGIN;
ALTER DATABASE harper OWNER TO harper_admin;
