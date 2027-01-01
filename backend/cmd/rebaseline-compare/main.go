package main

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/migrate"
)

const userSchemas = `n.nspname <> 'information_schema' AND n.nspname NOT LIKE 'pg\_%'`

const notFromExtension = `NOT EXISTS (SELECT 1 FROM pg_depend dep WHERE dep.objid = %s AND dep.classid = '%s'::regclass AND dep.deptype = 'e')`

type category struct {
	name     string
	required bool
	query    string
}

func owned(oid, class string) string { return fmt.Sprintf(notFromExtension, oid, class) }

func categories() []category {
	return []category{
		{"schema", true, `SELECT concat_ws(' | ', n.nspname, pg_get_userbyid(n.nspowner), n.nspacl::text, obj_description(n.oid, 'pg_namespace'))
			FROM pg_namespace n WHERE ` + userSchemas},
		{"extension", true, `SELECT concat_ws(' | ', e.extname, e.extversion, n.nspname) FROM pg_extension e JOIN pg_namespace n ON n.oid = e.extnamespace`},
		{"table", true, `SELECT concat_ws(' | ', n.nspname || '.' || c.relname, c.relkind::text, c.relpersistence::text, 'options=' || COALESCE(c.reloptions::text, ''),
			'toast=' || COALESCE(tc.reloptions::text, ''), 'replident=' || c.relreplident::text, pg_get_userbyid(c.relowner), 'acl=' || COALESCE(c.relacl::text, ''),
			'rls=' || c.relrowsecurity::text, obj_description(c.oid, 'pg_class'))
			FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace LEFT JOIN pg_class tc ON tc.oid = c.reltoastrelid
			WHERE c.relkind IN ('r', 'p') AND ` + userSchemas + ` AND ` + owned("c.oid", "pg_class")},
		{"column", true, `SELECT concat_ws(' | ', n.nspname || '.' || c.relname || '.' || a.attname, format_type(a.atttypid, a.atttypmod), 'notnull=' || a.attnotnull::text,
			'identity=' || a.attidentity::text, 'generated=' || a.attgenerated::text, 'default=' || COALESCE(pg_get_expr(ad.adbin, ad.adrelid), ''),
			'collation=' || COALESCE((SELECT collname FROM pg_collation WHERE oid = a.attcollation), ''), 'storage=' || a.attstorage::text,
			'compression=' || a.attcompression::text, 'statistics=' || COALESCE(a.attstattarget::text, ''), 'options=' || COALESCE((SELECT string_agg(o, ',' ORDER BY o) FROM unnest(a.attoptions) o WHERE o NOT LIKE 'pg\_attver=%'), ''),
			'acl=' || COALESCE(a.attacl::text, ''), col_description(c.oid, a.attnum))
			FROM pg_attribute a JOIN pg_class c ON c.oid = a.attrelid JOIN pg_namespace n ON n.oid = c.relnamespace
			LEFT JOIN pg_attrdef ad ON ad.adrelid = c.oid AND ad.adnum = a.attnum
			WHERE a.attnum > 0 AND NOT a.attisdropped AND c.relkind IN ('r', 'p', 'v', 'm', 'c', 'f') AND ` + userSchemas + ` AND ` + owned("c.oid", "pg_class")},
		{"constraint", true, `SELECT concat_ws(' | ', n.nspname, COALESCE(c.relname, t.typname), con.conname, pg_get_constraintdef(con.oid),
			'deferrable=' || con.condeferrable::text, 'deferred=' || con.condeferred::text, 'validated=' || con.convalidated::text, obj_description(con.oid, 'pg_constraint'))
			FROM pg_constraint con JOIN pg_namespace n ON n.oid = con.connamespace
			LEFT JOIN pg_class c ON c.oid = con.conrelid LEFT JOIN pg_type t ON t.oid = con.contypid WHERE ` + userSchemas},
		{"index", true, `SELECT concat_ws(' | ', pg_get_indexdef(i.indexrelid), 'unique=' || i.indisunique::text, 'valid=' || i.indisvalid::text,
			'replident=' || i.indisreplident::text, 'clustered=' || i.indisclustered::text, obj_description(i.indexrelid, 'pg_class'))
			FROM pg_index i JOIN pg_class c ON c.oid = i.indexrelid JOIN pg_namespace n ON n.oid = c.relnamespace
			WHERE ` + userSchemas + ` AND ` + owned("i.indrelid", "pg_class")},
		{"sequence", true, `SELECT concat_ws(' | ', s.schemaname || '.' || s.sequencename, s.data_type::text, 'start=' || s.start_value, 'min=' || s.min_value,
			'max=' || s.max_value, 'increment=' || s.increment_by, 'cycle=' || s.cycle::text, 'cache=' || s.cache_size, 'last=' || COALESCE(s.last_value::text, ''))
			FROM pg_sequences s`},
		{"view", true, `SELECT concat_ws(' | ', n.nspname || '.' || c.relname, pg_get_viewdef(c.oid), c.reloptions::text, pg_get_userbyid(c.relowner), c.relacl::text,
			obj_description(c.oid, 'pg_class'))
			FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace WHERE c.relkind IN ('v', 'm') AND ` + userSchemas + ` AND ` + owned("c.oid", "pg_class")},
		{"function", true, `SELECT concat_ws(' | ', pg_get_functiondef(p.oid), pg_get_userbyid(p.proowner), 'acl=' || COALESCE(p.proacl::text, ''),
			obj_description(p.oid, 'pg_proc'))
			FROM pg_proc p JOIN pg_namespace n ON n.oid = p.pronamespace WHERE p.prokind IN ('f', 'p') AND ` + userSchemas + ` AND ` + owned("p.oid", "pg_proc")},
		{"type", true, `SELECT concat_ws(' | ', n.nspname || '.' || t.typname, t.typtype::text,
			(SELECT string_agg(e.enumlabel, ',' ORDER BY e.enumsortorder) FROM pg_enum e WHERE e.enumtypid = t.oid),
			(SELECT string_agg(a.attname || ' ' || format_type(a.atttypid, a.atttypmod), ',' ORDER BY a.attnum) FROM pg_attribute a
				WHERE a.attrelid = t.typrelid AND a.attnum > 0 AND NOT a.attisdropped),
			CASE WHEN t.typtype = 'd' THEN format_type(t.typbasetype, t.typtypmod) END, t.typdefault, t.typnotnull::text, t.typacl::text, obj_description(t.oid, 'pg_type'))
			FROM pg_type t JOIN pg_namespace n ON n.oid = t.typnamespace LEFT JOIN pg_class c ON c.oid = t.typrelid
			WHERE (t.typtype IN ('e', 'd', 'r') OR c.relkind = 'c') AND ` + userSchemas + ` AND ` + owned("t.oid", "pg_type")},
		{"trigger", true, `SELECT concat_ws(' | ', pg_get_triggerdef(tg.oid), 'enabled=' || tg.tgenabled::text, obj_description(tg.oid, 'pg_trigger'))
			FROM pg_trigger tg JOIN pg_class c ON c.oid = tg.tgrelid JOIN pg_namespace n ON n.oid = c.relnamespace
			WHERE NOT tg.tgisinternal AND ` + userSchemas},
		{"rule", false, `SELECT pg_get_ruledef(r.oid) FROM pg_rewrite r JOIN pg_class c ON c.oid = r.ev_class JOIN pg_namespace n ON n.oid = c.relnamespace
			WHERE r.rulename <> '_RETURN' AND ` + userSchemas},
		{"policy", false, `SELECT concat_ws(' | ', schemaname, tablename, policyname, permissive, roles::text, cmd, qual, with_check) FROM pg_policies`},
		{"extended statistics", false, `SELECT pg_get_statisticsobjdef(oid) FROM pg_statistic_ext`},
		{"event trigger", false, `SELECT concat_ws(' | ', evtname, evtevent, evtenabled::text, evtfoid::regproc::text) FROM pg_event_trigger`},
		{"default privileges", false, `SELECT concat_ws(' | ', pg_get_userbyid(defaclrole), defaclnamespace::regnamespace::text, defaclobjtype::text, defaclacl::text) FROM pg_default_acl`},
		{"database or role setting", false, `SELECT concat_ws(' | ', COALESCE(r.rolname, ''), s.setconfig::text) FROM pg_db_role_setting s
			LEFT JOIN pg_roles r ON r.oid = s.setrole WHERE s.setdatabase IN (0, (SELECT oid FROM pg_database WHERE datname = current_database()))`},
	}
}

const rowsCategory = "row"

type snapshot map[string][]string

func main() {
	oldURL := flag.String("old", "", "由舊 migration 建立的資料庫")
	newURL := flag.String("new", "", "由 baseline 建立的資料庫")
	since := flag.String("since", "", "開始套用 migration 的時間（RFC 3339）；之後的時間戳視為套用當下的值")
	flag.Parse()

	differences, err := run(context.Background(), *oldURL, *newURL, *since)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	if differences > 0 {
		fmt.Printf("共 %d 項差異\n", differences)
		os.Exit(1)
	}
	fmt.Println("沒有差異")
}

func run(ctx context.Context, oldURL, newURL, since string) (int, error) {
	applied, err := time.Parse(time.RFC3339, since)
	if err != nil {
		return 0, fmt.Errorf("-since：%w", err)
	}
	before, err := read(ctx, oldURL, applied)
	if err != nil {
		return 0, fmt.Errorf("讀取舊資料庫：%w", err)
	}
	after, err := read(ctx, newURL, applied)
	if err != nil {
		return 0, fmt.Errorf("讀取新資料庫：%w", err)
	}

	names := []string{"describe"}
	required := map[string]bool{"describe": true, rowsCategory: true}
	for _, c := range categories() {
		names = append(names, c.name)
		required[c.name] = c.required
	}
	names = append(names, rowsCategory)

	differences := 0
	for _, name := range names {
		old, current := before[name], after[name]
		removed, added := subtract(old, current), subtract(current, old)
		fmt.Printf("%s：舊 %d，新 %d，只在舊 %d，只在新 %d\n", name, len(old), len(current), len(removed), len(added))
		for _, line := range removed {
			fmt.Printf("- [%s] %s\n", name, line)
		}
		for _, line := range added {
			fmt.Printf("+ [%s] %s\n", name, line)
		}
		differences += len(removed) + len(added)
		if required[name] && len(old) == 0 {
			fmt.Printf("! [%s] 舊資料庫讀到 0 項，查詢沒有比到東西\n", name)
			differences++
		}
		if len(old) > 0 && len(current) == 0 {
			fmt.Printf("! [%s] 舊資料庫有 %d 項，新資料庫是 0\n", name, len(old))
			differences++
		}
	}
	return differences, nil
}

func read(ctx context.Context, url string, applied time.Time) (snapshot, error) {
	d, err := db.Open(ctx, db.Config{URL: url, ConnectRetryBudget: 30 * time.Second})
	if err != nil {
		return nil, err
	}
	defer d.Close()

	strs := func(query string) ([]string, error) {
		rows, err := d.Pool().Query(ctx, query)
		if err != nil {
			return nil, err
		}
		return pgx.CollectRows(rows, pgx.RowTo[string])
	}

	out := snapshot{}
	for _, c := range categories() {
		lines, err := strs(c.query)
		if err != nil {
			return nil, fmt.Errorf("%s：%w", c.name, err)
		}
		out[c.name] = lines
	}

	schemas, err := strs("SELECT n.nspname::text FROM pg_namespace n WHERE " + userSchemas + " ORDER BY 1")
	if err != nil {
		return nil, err
	}
	for _, schema := range schemas {
		description, err := migrate.DescribeSchema(ctx, d, schema)
		if err != nil {
			return nil, err
		}
		for _, line := range strings.Split(description, "\n") {
			if line != "" {
				out["describe"] = append(out["describe"], schema+": "+line)
			}
		}
	}

	rows, err := d.Pool().Query(ctx, `SELECT n.nspname::text, c.relname::text FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
		WHERE c.relkind IN ('r', 'p') AND NOT c.relispartition AND `+userSchemas+` AND NOT (n.nspname = 'platform' AND c.relname = 'schema_migrations') ORDER BY 1, 2`)
	if err != nil {
		return nil, err
	}
	tables, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (pgx.Identifier, error) {
		var schema, table string
		err := r.Scan(&schema, &table)
		return pgx.Identifier{schema, table}, err
	})
	if err != nil {
		return nil, err
	}
	for _, table := range tables {
		values, err := strs("SELECT to_jsonb(t)::text FROM " + table.Sanitize() + " t")
		if err != nil {
			return nil, fmt.Errorf("%s：%w", table.Sanitize(), err)
		}
		for _, value := range values {
			normalized, err := normalize(value, applied)
			if err != nil {
				return nil, err
			}
			out[rowsCategory] = append(out[rowsCategory], strings.Join(table, ".")+" "+normalized)
		}
	}
	return out, nil
}

func normalize(row string, applied time.Time) (string, error) {
	dec := json.NewDecoder(strings.NewReader(row))
	dec.UseNumber()
	var values map[string]any
	if err := dec.Decode(&values); err != nil {
		return "", err
	}
	for column, value := range values {
		if text, ok := value.(string); ok {
			if at, err := time.Parse(time.RFC3339Nano, text); err == nil && !at.Before(applied) {
				values[column] = "<套用當下>"
			}
		}
	}
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(values); err != nil {
		return "", err
	}
	return strings.TrimSpace(b.String()), nil
}

func subtract(from, other []string) []string {
	count := map[string]int{}
	for _, line := range other {
		count[line]++
	}
	var out []string
	for _, line := range from {
		if count[line] > 0 {
			count[line]--
			continue
		}
		out = append(out, line)
	}
	slices.Sort(out)
	return out
}
