package announce

import (
	"context"
	"fmt"
	"log/slog"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
)

func TestPermanentOnlyCoversErrorsThatRetryingCannotFix(t *testing.T) {
	cases := map[string]struct {
		err  error
		want bool
	}{
		"找不到":      {fmt.Errorf("寫入：%w", apperr.DeveloperOnly(apperr.KindNotFound, "x")), true},
		"輸入不合法":    {apperr.DeveloperOnly(apperr.KindInvalidInput, "x"), true},
		"CHECK 違反": {fmt.Errorf("寫入：%w", &pgconn.PgError{Code: "23514"}), true},
		"唯一鍵違反":    {&pgconn.PgError{Code: "23505"}, true},
		"資料例外":     {&pgconn.PgError{Code: "22001"}, true},
		"死結":       {&pgconn.PgError{Code: "40P01"}, false},
		"序列化失敗":    {&pgconn.PgError{Code: "40001"}, false},
		"取消":       {context.Canceled, false},
		"逾時":       {context.DeadlineExceeded, false},
		"未分類":      {fmt.Errorf("連線中斷"), false},
		"暫時不可用":    {apperr.DeveloperOnly(apperr.KindUnavailable, "x"), false},
	}
	for name, c := range cases {
		if got := permanent(c.err); got != c.want {
			t.Errorf("%s：permanent = %v，預期 %v", name, got, c.want)
		}
	}
}

func TestNewClampsChunk(t *testing.T) {
	for chunk, want := range map[int]int{-1: ChunkSize, 0: ChunkSize, 7: 7, MaxChunk: MaxChunk, MaxChunk + 1: MaxChunk, 5000: MaxChunk} {
		if got := New(Deps{Logger: slog.New(slog.DiscardHandler), Chunk: chunk}).d.Chunk; got != want {
			t.Errorf("Chunk %d → %d，預期 %d", chunk, got, want)
		}
	}
}
