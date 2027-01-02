//go:build integration

package social_test

import (
	"context"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Will413028/hawkr/backend/internal/modules/social/internal/reads"
	"github.com/Will413028/hawkr/backend/internal/modules/social/internal/visibility"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

type rowField struct {
	key string
	typ reflect.Type
}

func rowFields(t reflect.Type) []rowField {
	var out []rowField
	for i := 0; i < t.NumField(); i++ {
		sf := t.Field(i)
		if sf.Anonymous && sf.Type.Kind() == reflect.Struct {
			out = append(out, rowFields(sf.Type)...)
			continue
		}
		if sf.PkgPath != "" {
			continue
		}
		name := sf.Name
		if tag, ok := sf.Tag.Lookup("db"); ok {
			name = tag
		}
		out = append(out, rowField{key: normalizeColumn(name), typ: sf.Type})
	}
	return out
}

func normalizeColumn(s string) string { return strings.ToLower(strings.ReplaceAll(s, "_", "")) }

func scansInto(oid uint32, t reflect.Type) bool {
	if t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	switch oid {
	case pgtype.TextOID, pgtype.VarcharOID:
		return t.Kind() == reflect.String
	case pgtype.Int2OID, pgtype.Int4OID, pgtype.Int8OID:
		return slices.Contains([]reflect.Kind{reflect.Int16, reflect.Int32, reflect.Int64, reflect.Int}, t.Kind())
	case pgtype.ByteaOID:
		return t == reflect.TypeOf([]byte(nil))
	case pgtype.BoolOID:
		return t.Kind() == reflect.Bool
	case pgtype.UUIDOID:
		return t == reflect.TypeFor[uuid.UUID]() || reflect.PointerTo(t).Implements(reflect.TypeFor[pgtype.UUIDScanner]())
	case pgtype.TimestamptzOID:
		return t == reflect.TypeOf(time.Time{})
	}
	return false
}

func TestRegisteredQueriesDescribeTheirRowStructs(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	conn, err := f.db.Pool().Acquire(ctx)
	must(t, err)
	defer conn.Release()
	for _, e := range reads.Registry() {
		for _, v := range []visibility.Viewer{visibility.Anonymous, {BuyerID: idfixture.Buyer(42)}} {
			q, _ := e.Build(v).Sql()
			sd, err := conn.Conn().PgConn().Prepare(ctx, "", q, nil)
			if err != nil {
				t.Errorf("%s：Postgres 不接受這句 SQL：%v", e.Name, err)
				continue
			}
			fields := rowFields(reflect.TypeOf(e.Row))
			byKey := map[string]rowField{}
			for _, fl := range fields {
				byKey[fl.key] = fl
			}
			seen := map[string]bool{}
			for _, col := range sd.Fields {
				key := normalizeColumn(col.Name)
				fl, ok := byKey[key]
				switch {
				case !ok:
					t.Errorf("%s：欄位 %q 在 %T 裡沒有對應的欄位", e.Name, col.Name, e.Row)
				case !scansInto(col.DataTypeOID, fl.typ):
					t.Errorf("%s：欄位 %q（OID %d）掃不進 %s", e.Name, col.Name, col.DataTypeOID, fl.typ)
				}
				seen[key] = true
			}
			for _, fl := range fields {
				if !seen[fl.key] {
					t.Errorf("%s：%T 的欄位 %q 沒有對應的查詢欄位", e.Name, e.Row, fl.key)
				}
			}
			if len(sd.Fields) != len(fields) {
				t.Errorf("%s：查詢 %d 個欄位，%T 有 %d 個", e.Name, len(sd.Fields), e.Row, len(fields))
			}
		}
	}
}
