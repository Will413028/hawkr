package testdb

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"testing"

	"github.com/Will413028/hawkr/backend/internal/platform/db"
)

var sqlstatePattern = regexp.MustCompile(`^[0-9A-Z]{5}$`)

func FailFirstCommit(t *testing.T, d *db.DB, table, sqlstate string) (failed func() bool) {
	t.Helper()
	if !sqlstatePattern.MatchString(sqlstate) {
		t.Fatalf("testdb：SQLSTATE 格式不對 %q", sqlstate)
	}
	name := "testdb_fail_commit_" + strconv.FormatInt(dbSeq.Add(1), 10)
	ctx := context.Background()
	if _, err := d.Conn(ctx).Exec(ctx, fmt.Sprintf(`
CREATE SEQUENCE public.%[1]s_seq;
CREATE FUNCTION public.%[1]s() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
	IF nextval('public.%[1]s_seq') = 1 THEN
		RAISE EXCEPTION 'testdb: injected commit failure' USING ERRCODE = '%[2]s';
	END IF;
	RETURN NULL;
END $$;
CREATE CONSTRAINT TRIGGER %[1]s AFTER INSERT OR UPDATE OR DELETE ON %[3]s
	DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION public.%[1]s();`, name, sqlstate, table)); err != nil {
		t.Fatalf("testdb：建立提交失敗的 trigger：%v", err)
	}
	failed = func() bool {
		var called bool
		if err := d.Conn(ctx).QueryRow(ctx, "SELECT is_called FROM public."+name+"_seq").Scan(&called); err != nil {
			t.Errorf("testdb：讀 %s 的觸發狀態：%v", table, err)
		}
		return called
	}
	t.Cleanup(func() {
		if !failed() {
			t.Errorf("testdb：%s 沒有任何提交經過注入的失敗，測試沒有驗到重跑", table)
		}
	})
	return failed
}
