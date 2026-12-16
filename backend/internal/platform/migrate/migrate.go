package migrate

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"sort"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Will413028/hawkr/backend/internal/platform/db"
)

type Module struct {
	Name string
	Dir  fs.FS
}

type file struct {
	name    string
	version string
	body    []byte
}

func (f file) checksum() string {
	s := sha256.Sum256(f.body)
	return hex.EncodeToString(s[:])
}

var extensions = []string{"pg_trgm"}

func Extensions() []string { return append([]string(nil), extensions...) }

func ExtensionsSQL() string {
	var b strings.Builder
	for _, e := range extensions {
		fmt.Fprintf(&b, "CREATE EXTENSION IF NOT EXISTS %s WITH SCHEMA public;\n", e)
	}
	return b.String()
}

func InstallExtensions(ctx context.Context, d *db.DB) error {
	if _, err := d.Pool().Exec(ctx, ExtensionsSQL()); err != nil {
		return fmt.Errorf("migrate：安裝 extension：%w", err)
	}
	return nil
}

const lockKey = 7_236_915_402

func Apply(ctx context.Context, d *db.DB, mods []Module) error {
	loaded := make([][]file, len(mods))
	for i, m := range mods {
		files, err := load(m)
		if err != nil {
			return err
		}
		loaded[i] = files
	}

	conn, err := d.Pool().Acquire(ctx)
	if err != nil {
		return fmt.Errorf("migrate：取得連線：%w", err)
	}
	defer conn.Release()
	if _, err := conn.Exec(ctx, "SELECT pg_advisory_lock($1)", lockKey); err != nil {
		return fmt.Errorf("migrate：取得 advisory lock：%w", err)
	}
	defer func() { _, _ = conn.Exec(context.WithoutCancel(ctx), "SELECT pg_advisory_unlock($1)", lockKey) }()

	if _, err := conn.Exec(ctx, `
		CREATE SCHEMA IF NOT EXISTS platform;
		CREATE TABLE IF NOT EXISTS platform.schema_migrations (
			module     text        NOT NULL,
			version    text        NOT NULL,
			name       text        NOT NULL,
			checksum   text        NOT NULL,
			applied_at timestamptz NOT NULL DEFAULT now(),
			PRIMARY KEY (module, version)
		)`); err != nil {
		return fmt.Errorf("migrate：建立紀錄表：%w", err)
	}

	if _, err := conn.Exec(ctx, ExtensionsSQL()); err != nil {
		return fmt.Errorf("migrate：安裝 extension：%w", err)
	}

	for i, m := range mods {
		if err := applyModule(ctx, conn, m.Name, loaded[i]); err != nil {
			return err
		}
	}
	return nil
}

func applyModule(ctx context.Context, conn *pgxpool.Conn, module string, files []file) error {
	rows, err := conn.Query(ctx, "SELECT version, checksum FROM platform.schema_migrations WHERE module = $1", module)
	if err != nil {
		return fmt.Errorf("migrate：讀取 %s 的紀錄：%w", module, err)
	}
	applied, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) ([2]string, error) {
		var v [2]string
		return v, r.Scan(&v[0], &v[1])
	})
	if err != nil {
		return fmt.Errorf("migrate：讀取 %s 的紀錄：%w", module, err)
	}

	byVersion := make(map[string]file, len(files))
	for _, f := range files {
		byVersion[f.version] = f
	}
	done := make(map[string]bool, len(applied))
	latest := ""
	for _, a := range applied {
		version, sum := a[0], a[1]
		f, ok := byVersion[version]
		if !ok {
			return fmt.Errorf("migrate：%s 已套用的版本 %s 不在 migration 目錄裡（檔案被刪除或改名）", module, version)
		}
		if f.checksum() != sum {
			return fmt.Errorf("migrate：%s 已套用的 %s 內容被修改；已套用的 migration 不得修改，請新增一個 migration", module, f.name)
		}
		done[version] = true
		latest = max(latest, version)
	}

	for _, f := range files {
		if done[f.version] {
			continue
		}
		if f.version < latest {
			return fmt.Errorf("migrate：%s 的 %s 版本早於已套用的 %s；請重新產生 migration，讓版本排在最後", module, f.name, latest)
		}
		if err := applyFile(ctx, conn, module, f); err != nil {
			return err
		}
	}
	return nil
}

func applyFile(ctx context.Context, conn *pgxpool.Conn, module string, f file) (err error) {
	tx, err := conn.Begin(ctx)
	if err != nil {
		return fmt.Errorf("migrate：%s/%s：開始 transaction：%w", module, f.name, err)
	}
	defer func() {
		if err != nil {
			_ = tx.Rollback(context.WithoutCancel(ctx))
		}
	}()
	if _, err = tx.Exec(ctx, string(f.body)); err != nil {
		return fmt.Errorf("migrate：%s/%s：%w", module, f.name, err)
	}
	if _, err = tx.Exec(ctx,
		"INSERT INTO platform.schema_migrations (module, version, name, checksum) VALUES ($1, $2, $3, $4)",
		module, f.version, f.name, f.checksum()); err != nil {
		return fmt.Errorf("migrate：%s/%s：寫入紀錄：%w", module, f.name, err)
	}
	if err = tx.Commit(ctx); err != nil {
		return fmt.Errorf("migrate：%s/%s：commit：%w", module, f.name, err)
	}
	return nil
}

func load(m Module) ([]file, error) {
	entries, err := fs.ReadDir(m.Dir, ".")
	if err != nil {
		return nil, fmt.Errorf("migrate：讀取 %s 的 migration 目錄：%w", m.Name, err)
	}
	var files []file
	for _, e := range entries {
		if e.IsDir() || path.Ext(e.Name()) != ".sql" {
			continue
		}
		version, _, _ := strings.Cut(strings.TrimSuffix(e.Name(), ".sql"), "_")
		if version == "" || strings.Trim(version, "0123456789") != "" {
			return nil, fmt.Errorf("migrate：%s 的 %s 檔名不是 <版本>_<名稱>.sql", m.Name, e.Name())
		}
		body, err := fs.ReadFile(m.Dir, e.Name())
		if err != nil {
			return nil, fmt.Errorf("migrate：讀取 %s/%s：%w", m.Name, e.Name(), err)
		}
		if d := directive(body); d != "" {
			return nil, fmt.Errorf("migrate：%s/%s 使用了尚未支援的 Atlas directive %q", m.Name, e.Name(), d)
		}
		files = append(files, file{name: e.Name(), version: version, body: body})
	}
	sort.Slice(files, func(i, j int) bool { return files[i].name < files[j].name })
	for i := 1; i < len(files); i++ {
		if files[i].version == files[i-1].version {
			return nil, fmt.Errorf("migrate：%s 有兩個版本相同的 migration：%s、%s", m.Name, files[i-1].name, files[i].name)
		}
	}

	want, err := fs.ReadFile(m.Dir, "atlas.sum")
	if err != nil {
		return nil, fmt.Errorf("migrate：讀取 %s 的 atlas.sum：%w", m.Name, err)
	}
	if got := sumFile(files); got != string(want) {
		return nil, fmt.Errorf("migrate：%s 的 atlas.sum 和 migration 檔不符；migration 檔被手動改過，或改完沒有跑 atlas migrate hash", m.Name)
	}
	return files, nil
}

func directive(body []byte) string {
	for _, line := range strings.Split(string(body), "\n") {
		line = strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(line, "-- atlas:"):
			return line
		case line == "" || strings.HasPrefix(line, "--"):
			continue
		default:
			return ""
		}
	}
	return ""
}

func sumFile(files []file) string {
	running := sha256.New()
	hashes := make([]string, len(files))
	for i, f := range files {
		running.Write([]byte(f.name))
		running.Write(f.body)
		hashes[i] = base64.StdEncoding.EncodeToString(running.Sum(nil))
	}
	total := sha256.New()
	for i, f := range files {
		total.Write([]byte(f.name))
		total.Write([]byte(hashes[i]))
	}
	var b strings.Builder
	fmt.Fprintf(&b, "h1:%s\n", base64.StdEncoding.EncodeToString(total.Sum(nil)))
	for i, f := range files {
		fmt.Fprintf(&b, "%s h1:%s\n", f.name, hashes[i])
	}
	return b.String()
}

func ForeignObjects(ctx context.Context, d *db.DB, module string) ([]string, error) {
	const q = `
		SELECT 'schema ' || nspname
		  FROM pg_namespace
		 WHERE nspname NOT IN ('pg_catalog', 'information_schema', 'public', 'platform', $1)
		   AND nspname NOT LIKE 'pg\_%'
		UNION ALL
		SELECT 'relation ' || n.nspname || '.' || c.relname
		  FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
		 WHERE n.nspname = 'public'
		   AND NOT EXISTS (SELECT 1 FROM pg_depend d WHERE d.classid = 'pg_class'::regclass AND d.objid = c.oid AND d.deptype = 'e')
		UNION ALL
		SELECT 'function ' || n.nspname || '.' || p.proname
		  FROM pg_proc p JOIN pg_namespace n ON n.oid = p.pronamespace
		 WHERE n.nspname = 'public'
		   AND NOT EXISTS (SELECT 1 FROM pg_depend d WHERE d.classid = 'pg_proc'::regclass AND d.objid = p.oid AND d.deptype = 'e')
		UNION ALL
		SELECT 'type ' || n.nspname || '.' || t.typname
		  FROM pg_type t JOIN pg_namespace n ON n.oid = t.typnamespace
		 WHERE n.nspname = 'public'
		   -- 表的 row type 與 array type 由 Postgres 自動建立，表本身已列在 relation 裡。
		   AND t.typrelid = 0 AND t.typcategory <> 'A'
		   AND NOT EXISTS (SELECT 1 FROM pg_depend d WHERE d.classid = 'pg_type'::regclass AND d.objid = t.oid AND d.deptype = 'e')
		ORDER BY 1`
	rows, err := d.Conn(ctx).Query(ctx, q, module)
	if err != nil {
		return nil, fmt.Errorf("migrate：檢查 %s 的物件：%w", module, err)
	}
	out, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, fmt.Errorf("migrate：檢查 %s 的物件：%w", module, err)
	}
	return out, nil
}

func DescribeSchema(ctx context.Context, d *db.DB, schema string) (string, error) {
	const q = `
		SELECT 'column ' || c.relname || '.' || a.attname || ' ' || format_type(a.atttypid, a.atttypmod)
		       || CASE WHEN a.attnotnull THEN ' not null' ELSE '' END
		       || CASE a.attidentity WHEN 'a' THEN ' identity always' WHEN 'd' THEN ' identity by default' ELSE '' END
		       || CASE a.attgenerated WHEN 's' THEN ' generated stored' WHEN 'v' THEN ' generated virtual' ELSE '' END
		       || COALESCE(' default ' || pg_get_expr(ad.adbin, ad.adrelid), '')
		       || CASE WHEN a.attcollation <> 0 AND a.attcollation <> t.typcollation
		               THEN ' collate ' || (SELECT collname FROM pg_collation WHERE oid = a.attcollation) ELSE '' END
		       || COALESCE(' comment ' || col_description(c.oid, a.attnum), '')
		  FROM pg_class c
		  JOIN pg_namespace n ON n.oid = c.relnamespace
		  JOIN pg_attribute a ON a.attrelid = c.oid AND a.attnum > 0 AND NOT a.attisdropped
		  JOIN pg_type t ON t.oid = a.atttypid
		  LEFT JOIN pg_attrdef ad ON ad.adrelid = c.oid AND ad.adnum = a.attnum
		 WHERE n.nspname = $1 AND c.relkind IN ('r', 'p', 'c')
		UNION ALL
		SELECT 'constraint ' || c.relname || '.' || con.conname || ' ' || pg_get_constraintdef(con.oid)
		  FROM pg_constraint con
		  JOIN pg_class c ON c.oid = con.conrelid
		  JOIN pg_namespace n ON n.oid = c.relnamespace
		 WHERE n.nspname = $1
		UNION ALL
		SELECT 'index ' || pg_get_indexdef(i.indexrelid)
		  FROM pg_index i
		  JOIN pg_class c ON c.oid = i.indexrelid
		  JOIN pg_namespace n ON n.oid = c.relnamespace
		 WHERE n.nspname = $1
		UNION ALL
		SELECT 'table ' || c.relname || COALESCE(' comment ' || obj_description(c.oid, 'pg_class'), '')
		  FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
		 WHERE n.nspname = $1 AND c.relkind IN ('r', 'p')
		UNION ALL
		SELECT 'sequence ' || c.relname || ' ' || format_type(s.seqtypid, NULL)
		       || ' start ' || s.seqstart || ' increment ' || s.seqincrement
		  FROM pg_sequence s
		  JOIN pg_class c ON c.oid = s.seqrelid
		  JOIN pg_namespace n ON n.oid = c.relnamespace
		 WHERE n.nspname = $1
		UNION ALL
		SELECT 'view ' || c.relname || ' ' || pg_get_viewdef(c.oid)
		  FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
		 WHERE n.nspname = $1 AND c.relkind IN ('v', 'm')
		UNION ALL
		SELECT 'function ' || pg_get_functiondef(p.oid)
		  FROM pg_proc p JOIN pg_namespace n ON n.oid = p.pronamespace
		 WHERE n.nspname = $1 AND p.prokind IN ('f', 'p')
		UNION ALL
		SELECT 'type ' || t.typname || ' ' ||
		       CASE t.typtype
		         WHEN 'e' THEN 'enum (' || (SELECT string_agg(quote_literal(e.enumlabel), ', ' ORDER BY e.enumsortorder)
		                                      FROM pg_enum e WHERE e.enumtypid = t.oid) || ')'
		         WHEN 'd' THEN 'domain ' || format_type(t.typbasetype, t.typtypmod)
		         ELSE t.typtype::text
		       END
		  FROM pg_type t JOIN pg_namespace n ON n.oid = t.typnamespace
		 WHERE n.nspname = $1 AND t.typtype IN ('e', 'd', 'c') AND t.typrelid = 0
		UNION ALL
		SELECT 'trigger ' || pg_get_triggerdef(tg.oid)
		  FROM pg_trigger tg
		  JOIN pg_class c ON c.oid = tg.tgrelid
		  JOIN pg_namespace n ON n.oid = c.relnamespace
		 WHERE n.nspname = $1 AND NOT tg.tgisinternal
		ORDER BY 1`
	rows, err := d.Conn(ctx).Query(ctx, q, schema)
	if err != nil {
		return "", fmt.Errorf("migrate：描述 schema %s：%w", schema, err)
	}
	lines, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return "", fmt.Errorf("migrate：描述 schema %s：%w", schema, err)
	}
	return strings.Join(lines, "\n"), nil
}

func DescribePub(ctx context.Context, d *db.DB, schema string) (string, error) {
	const q = `
		SELECT 'relation ' || c.relname || ' column ' || a.attnum || ' ' || a.attname || ' ' || format_type(a.atttypid, a.atttypmod)
		  FROM pg_class c
		  JOIN pg_namespace n ON n.oid = c.relnamespace
		  JOIN pg_attribute a ON a.attrelid = c.oid AND a.attnum > 0 AND NOT a.attisdropped
		 WHERE n.nspname = $1 AND c.relkind IN ('r', 'p', 'v', 'm', 'c') AND c.relname LIKE 'pub\_%'
		UNION ALL
		SELECT 'function ' || p.proname || '(' || pg_get_function_arguments(p.oid) || ') returns ' || pg_get_function_result(p.oid)
		  FROM pg_proc p JOIN pg_namespace n ON n.oid = p.pronamespace
		 WHERE n.nspname = $1 AND p.proname LIKE 'pub\_%'
		ORDER BY 1`
	rows, err := d.Conn(ctx).Query(ctx, q, schema)
	if err != nil {
		return "", fmt.Errorf("migrate：描述 %s 的 pub_*：%w", schema, err)
	}
	lines, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return "", fmt.Errorf("migrate：描述 %s 的 pub_*：%w", schema, err)
	}
	return strings.Join(lines, "\n"), nil
}

func FunctionsBreakingRule6(ctx context.Context, d *db.DB, schema string) ([]string, error) {
	rows, err := d.Conn(ctx).Query(ctx, `
		SELECT p.proname || '：' || CASE WHEN p.prosqlbody IS NULL THEN '不是 BEGIN ATOMIC' ELSE '回傳 ' || c.oid::regclass::text || ' 的整列' END
		  FROM pg_proc p
		  JOIN pg_namespace n ON n.oid = p.pronamespace
		  JOIN pg_type t ON t.oid = p.prorettype
		  LEFT JOIN pg_class c ON c.oid = t.typrelid
		 WHERE n.nspname = $1
		   AND NOT EXISTS (SELECT 1 FROM pg_depend dep WHERE dep.classid = 'pg_proc'::regclass AND dep.objid = p.oid AND dep.deptype = 'e')
		   AND ((p.prosqlbody IS NULL AND p.prorettype <> 'trigger'::regtype) OR c.relkind IN ('r', 'p', 'v', 'm', 'f'))
		 ORDER BY p.proname COLLATE "C"`, schema)
	if err != nil {
		return nil, fmt.Errorf("migrate：檢查 %s 的函式：%w", schema, err)
	}
	out, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, fmt.Errorf("migrate：檢查 %s 的函式：%w", schema, err)
	}
	return out, nil
}

var ErrNoSchema = errors.New("migrate：模組的 migration 必須建立與模組同名的 schema")

func HasOwnSchema(ctx context.Context, d *db.DB, module string) error {
	var exists bool
	if err := d.Conn(ctx).QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM pg_namespace WHERE nspname = $1)", module).Scan(&exists); err != nil {
		return fmt.Errorf("migrate：檢查 %s 的 schema：%w", module, err)
	}
	if !exists {
		return ErrNoSchema
	}
	return nil
}
