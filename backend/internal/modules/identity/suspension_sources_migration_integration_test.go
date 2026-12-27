//go:build integration

package identity_test

import (
	"context"
	"io/fs"
	"testing"
	"uuid"

	. "github.com/Will413028/hawkr/backend/internal/modules/identity"
)

func TestSuspensionSourcesMigrationGivesOldRowsTheirOwnIDAsTheSource(t *testing.T) {
	t.Parallel()
	const target = "20261227065951_identity_suspension_sources.sql"
	ctx := context.Background()
	d := pg.NewDB(t)
	dir := Migrations()
	files, err := fs.Glob(dir, "*.sql")
	if err != nil {
		t.Fatal(err)
	}
	apply := func(name string) {
		body, err := fs.ReadFile(dir, name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := d.Pool().Exec(ctx, string(body)); err != nil {
			t.Fatalf("套用 %s：%v", name, err)
		}
	}
	for _, name := range files {
		if name >= target {
			break
		}
		apply(name)
	}
	var account int64
	if err := d.Pool().QueryRow(ctx, "INSERT INTO identity.accounts DEFAULT VALUES RETURNING id").Scan(&account); err != nil {
		t.Fatal(err)
	}
	insert := func(ref *string) (id uuid.UUID) {
		if err := d.Pool().QueryRow(ctx, "INSERT INTO identity.account_suspensions (account_id, reason_category, source_ref, suspended_at, released_at, release_reason) VALUES ($1, 'OTHER', $2, now(), now(), 'r') RETURNING id", account, ref).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	kept := "moderation:case:1"
	without, with := insert(nil), insert(&kept)

	apply(target)

	for id, want := range map[uuid.UUID]string{without: without.String(), with: kept} {
		var got string
		if err := d.Pool().QueryRow(ctx, "SELECT source_ref FROM identity.account_suspensions WHERE id = $1", id).Scan(&got); err != nil || got != want {
			t.Fatalf("source_ref = %q, %v，預期 %q", got, err, want)
		}
	}
}
