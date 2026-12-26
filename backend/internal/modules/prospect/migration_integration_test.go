//go:build integration

package prospect_test

import (
	"context"
	"io/fs"
	"slices"
	"strings"
	"testing"

	"github.com/Will413028/hawkr/backend/internal/modules/prospect/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
)

func TestProspectContactsMigrationBackfillsExistingProspects(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	d := pg.NewDB(t)
	files, err := fs.Glob(seller.Migrations(), "*.sql")
	must(t, err)
	last := len(files) - 1
	for last >= 0 && !strings.HasSuffix(files[last], "_prospect_contacts.sql") {
		last--
	}
	if last < 1 {
		t.Fatalf("migrations=%v", files)
	}
	exec := func(sql string, args ...any) {
		t.Helper()
		_, err := d.Pool().Exec(ctx, sql, args...)
		must(t, err)
	}
	for _, name := range files[:last] {
		raw, err := fs.ReadFile(seller.Migrations(), name)
		must(t, err)
		exec(string(raw))
	}
	seed := func(name, status string, email, phone, website, social *string, createdBy int64) int64 {
		t.Helper()
		var id int64
		must(t, d.Pool().QueryRow(ctx, `INSERT INTO seller.prospects (display_name, vendor_type, status, public_email, public_phone, public_website, public_social, created_by_account_id, updated_by_account_id, created_at, updated_at)
			VALUES ($1, 'BUSINESS', $2, $3, $4, $5, $6, $7, $7, now(), now()) RETURNING prospect_id`, name, status, email, phone, website, social, createdBy).Scan(&id))
		return id
	}
	identifier := func(id int64, live bool, kind, value string) {
		t.Helper()
		exec(`INSERT INTO seller.prospect_identifiers (prospect_id, live, kind, value_normalized) VALUES ($1, $2, $3, $4)`, id, live, kind, value)
	}
	merged := seed("合併過的", "ACTIVE", ptr("Hello@Example.COM"), ptr("+886-2-1234-5678"), ptr("https://www.example.com/shop"), ptr("https://www.threads.com/@dailyfarm"), 7)
	for _, k := range [][2]string{
		{"EMAIL", "hello@example.com"}, {"PHONE", "0212345678"}, {"DOMAIN", "example.com"}, {"SOCIAL", "threads:dailyfarm"},
		{"EMAIL", "l@example.com"}, {"PHONE", "0233334444"}, {"DOMAIN", "loser.tw"}, {"SOCIAL", "facebook:loserpage"}, {"SOCIAL", "line:loserline"},
	} {
		identifier(merged, true, k[0], k[1])
	}
	archived := seed("封存的", "ARCHIVED", ptr("待確認"), nil, ptr("https://linktr.ee/a"), nil, 8)
	identifier(archived, false, "DOMAIN", "linktr.ee")
	onlyExtras := seed("只有合併帶來的", "ACTIVE", nil, nil, nil, nil, 9)
	identifier(onlyExtras, true, "EMAIL", "z@y.tw")
	identifier(onlyExtras, true, "EMAIL", "x@y.tw")
	social := seed("社群網站", "ACTIVE", nil, nil, ptr("https://www.instagram.com/i_honey.tw"), nil, 10)
	identifier(social, true, "SOCIAL", "instagram:i_honey.tw")
	empty := seed("沒有聯絡方式", "ACTIVE", nil, nil, nil, nil, 11)

	raw, err := fs.ReadFile(seller.Migrations(), files[last])
	must(t, err)
	exec(string(raw))

	rows, err := d.Pool().Query(ctx, `SELECT prospect_id, kind, value, COALESCE(match_key, ''), is_primary FROM seller.prospect_contacts ORDER BY prospect_id, kind, value`)
	must(t, err)
	got := map[int64][]string{}
	for rows.Next() {
		var id int64
		var kind, value, key string
		var primary bool
		must(t, rows.Scan(&id, &kind, &value, &key, &primary))
		if want := model.ContactMatchKey(model.ContactKind(kind), value); want != key {
			t.Errorf("prospect %d %s %q: stored key %q, the parser says %q", id, kind, value, key, want)
		}
		entry := kind + ":" + value
		if primary {
			entry += "*"
		}
		got[id] = append(got[id], entry)
	}
	must(t, rows.Err())
	want := map[int64][]string{
		merged: {
			"EMAIL:Hello@Example.COM*", "EMAIL:l@example.com", "PHONE:+886-2-1234-5678*", "PHONE:0233334444",
			"SOCIAL:https://line.me/@loserline", "SOCIAL:https://www.facebook.com/loserpage", "SOCIAL:https://www.threads.com/@dailyfarm*",
			"WEBSITE:https://www.example.com/shop*", "WEBSITE:loser.tw",
		},
		archived:   {"EMAIL:待確認*", "WEBSITE:https://linktr.ee/a*"},
		onlyExtras: {"EMAIL:x@y.tw*", "EMAIL:z@y.tw"},
		social:     {"WEBSITE:https://www.instagram.com/i_honey.tw*"},
	}
	for id, w := range want {
		slices.Sort(w)
		slices.Sort(got[id])
		if !slices.Equal(got[id], w) {
			t.Errorf("prospect %d contacts=%v, want %v", id, got[id], w)
		}
	}
	if len(got[empty]) != 0 {
		t.Errorf("a prospect without contacts got %v", got[empty])
	}
	var keysOfMerged []string
	must(t, d.Pool().QueryRow(ctx, `SELECT array_agg(match_key ORDER BY match_key) FROM seller.prospect_contacts WHERE prospect_id = $1 AND match_key IS NOT NULL`, merged).Scan(&keysOfMerged))
	wantKeys := []string{"DOMAIN:example.com", "DOMAIN:loser.tw", "EMAIL:hello@example.com", "EMAIL:l@example.com", "PHONE:0212345678", "PHONE:0233334444", "SOCIAL:facebook:loserpage", "SOCIAL:line:loserline", "SOCIAL:threads:dailyfarm"}
	if !slices.Equal(keysOfMerged, wantKeys) {
		t.Errorf("the keys of the merged prospect changed: %v, want %v", keysOfMerged, wantKeys)
	}
	var noPrimary int64
	must(t, d.Pool().QueryRow(ctx, `SELECT count(*) FROM (SELECT prospect_id, kind FROM seller.prospect_contacts GROUP BY 1, 2 HAVING count(*) FILTER (WHERE is_primary) <> 1) x`).Scan(&noPrimary))
	if noPrimary != 0 {
		t.Errorf("%d (prospect, kind) groups without exactly one primary", noPrimary)
	}
	var createdBy, updatedBy int64
	must(t, d.Pool().QueryRow(ctx, `SELECT created_by_admin_id, updated_by_admin_id FROM seller.prospects WHERE prospect_id = $1`, merged).Scan(&createdBy, &updatedBy))
	if createdBy != 7 || updatedBy != 7 {
		t.Errorf("audit columns: created=%d updated=%d", createdBy, updatedBy)
	}
	var oldColumns int64
	must(t, d.Pool().QueryRow(ctx, `SELECT count(*) FROM information_schema.columns WHERE table_schema = 'seller' AND table_name = 'prospects' AND column_name IN ('public_email', 'public_phone', 'public_website', 'public_social', 'created_by_account_id', 'updated_by_account_id')`).Scan(&oldColumns))
	var identifiersTable *string
	must(t, d.Pool().QueryRow(ctx, `SELECT to_regclass('seller.prospect_identifiers')::text`).Scan(&identifiersTable))
	if oldColumns != 0 || identifiersTable != nil {
		t.Errorf("old columns=%d identifiers table=%v", oldColumns, identifiersTable)
	}
}
