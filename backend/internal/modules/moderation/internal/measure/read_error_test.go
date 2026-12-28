package measure

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
)

func TestAMissingMeasureRowReadsAsMeasureNotFound(t *testing.T) {
	err := measureReadError(context.Background(), pgx.ErrNoRows)
	if apperr.KindOf(err) != apperr.KindNotFound || err.Error() != errMeasureNotFound(context.Background()).Error() {
		t.Fatalf("err=%v", err)
	}
	other := errors.New("boom")
	if got := measureReadError(context.Background(), other); !errors.Is(got, other) {
		t.Fatalf("err=%v", got)
	}
}
