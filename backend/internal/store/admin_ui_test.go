package store

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/casperthygesen/harper-pad/backend/internal/pgtest"
	"github.com/jackc/pgx/v5/pgconn"
)

// TestAdminUIRole runs the admin store as harper_ui, the role of the admin UI process (migration 0003): every admin operation works with
// its grants, and the database refuses DDL and every table beyond them, the notes included.
func TestAdminUIRole(t *testing.T) {
	_, _, owner := adminFixture(t) // the owner applies the migrations and empties devices and invites
	ctx := context.Background()
	seedDevice(t, owner, "d1", "Desktop", t0.Add(-72*time.Hour), t0.Add(-time.Minute))

	pgtest.Login(t, "harper_ui", "ui")
	pool, err := Open(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	a := NewAdmin(pool)
	a.now = func() time.Time { return t0 }

	if ok, err := SchemaCurrent(ctx, pool, Migrations); err != nil || !ok {
		t.Errorf("SchemaCurrent = %v, %v", ok, err)
	}
	if accts, err := a.Accounts(ctx); err != nil || len(accts) != 1 {
		t.Errorf("Accounts = %v, %v", accts, err)
	}
	if devs, err := a.Devices(ctx); err != nil || len(devs) != 1 {
		t.Errorf("Devices = %v, %v", devs, err)
	}
	if d, err := a.RenameDevice(ctx, "d1", "Laptop"); err != nil || d.Name != "Laptop" {
		t.Errorf("RenameDevice = %+v, %v", d, err)
	}
	_, inv, err := a.CreateInvite(ctx, "Tablet", 15*time.Minute)
	if err != nil {
		t.Fatalf("CreateInvite: %v", err)
	}
	if invs, err := a.PendingInvites(ctx, t0); err != nil || len(invs) != 1 {
		t.Errorf("PendingInvites = %v, %v", invs, err)
	}
	if err := a.CancelInvite(ctx, inv.ID); err != nil {
		t.Errorf("CancelInvite: %v", err)
	}
	if err := a.RevokeDevice(ctx, "d1"); err != nil {
		t.Errorf("RevokeDevice: %v", err)
	}

	for name, sql := range map[string]string{
		"read notes":      `SELECT count(*) FROM docs`,
		"read settings":   `SELECT count(*) FROM settings`,
		"create a table":  `CREATE TABLE ui_must_not_exist (id int)`,
		"change a policy": `DROP POLICY sync_rows ON docs`,
		"turn off RLS":    `ALTER TABLE docs DISABLE ROW LEVEL SECURITY`,
		"add a device":    `INSERT INTO devices (id) VALUES ('x')`,
		"edit a token":    `UPDATE devices SET token_hash = ''`,
	} {
		_, err := pool.Exec(ctx, sql)
		var pgErr *pgconn.PgError
		if !errors.As(err, &pgErr) || (pgErr.Code != "42501" && pgErr.Code != "42P01") { // insufficient_privilege (or undefined_table for a hidden one)
			t.Errorf("%s: err = %v, want a permission error", name, err)
		}
	}
}
