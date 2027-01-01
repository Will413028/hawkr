//go:build integration

package ids_test

import (
	"context"
	"slices"
	"testing"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
)

var pg *testdb.Server

func TestMain(m *testing.M) { testdb.Main(m, &pg) }

func TestPgxRoundTrips(t *testing.T) {
	ctx := context.Background()
	d := pg.NewDB(t)
	if _, err := d.Pool().Exec(ctx, `CREATE TABLE public.z (a uuid NOT NULL, b uuid)`); err != nil {
		t.Fatal(err)
	}
	id := ids.New[ids.SkuID](uuid.NewV7)
	rows := [][]any{{id, &id}, {id, (*ids.SkuID)(nil)}}
	if n, err := d.Pool().CopyFrom(ctx, pgx.Identifier{"public", "z"}, []string{"a", "b"}, pgx.CopyFromRows(rows)); err != nil || n != 2 {
		t.Fatalf("CopyFrom = %d, %v", n, err)
	}
	for _, optional := range []*ids.SkuID{nil, &id} {
		var single ids.SkuID
		var pointer *ids.SkuID
		var list []ids.SkuID
		err := d.Pool().QueryRow(ctx, `SELECT $1::uuid, $2::uuid, $3::uuid[]`, id, optional, []ids.SkuID{id, id}).Scan(&single, &pointer, &list)
		if err != nil {
			t.Fatal(err)
		}
		if single != id || (pointer == nil) != (optional == nil) || (pointer != nil && *pointer != id) || !slices.Equal(list, []ids.SkuID{id, id}) {
			t.Fatalf("讀回 %s %v %v", single, pointer, list)
		}
	}
	var aggregated []ids.SkuID
	if err := d.Pool().QueryRow(ctx, `SELECT array_agg(a) FROM public.z`).Scan(&aggregated); err != nil || !slices.Equal(aggregated, []ids.SkuID{id, id}) {
		t.Fatalf("array_agg = %v, %v", aggregated, err)
	}
	var single ids.SkuID
	if err := d.Pool().QueryRow(ctx, `SELECT NULL::uuid`).Scan(&single); err == nil {
		t.Fatal("NULL 掃進非指標要回錯誤")
	}
}
