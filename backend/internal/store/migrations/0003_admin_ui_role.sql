-- harper_ui is the role of the admin UI process (docs/sync.md, "The admin UI"): it serves the operator page and nothing else. It
-- owns nothing and has no DDL; the migrations are applied by `harper-pad-admin migrate` as harper_admin, the owner. Each grant is what a
-- query in internal/store/admin.go needs. It has no grant on docs or settings, so it cannot read a note even if row security were off.
-- The cluster creates the role (backend/README.md); this file fails until it exists.
GRANT SELECT ON schema_migrations TO harper_ui;        -- to know the schema is current before it reports ready
GRANT SELECT ON clients TO harper_ui;
GRANT SELECT, DELETE ON devices TO harper_ui;          -- list and revoke
GRANT UPDATE (name) ON devices TO harper_ui;           -- rename
GRANT SELECT, INSERT, DELETE ON invites TO harper_ui;  -- list, create (and purge the expired ones), cancel
