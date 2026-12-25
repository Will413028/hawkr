package read

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/ordering/internal/model"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

func TestMissingRecordsSpeakTheRequestLocaleAndKeepTheirSentinel(t *testing.T) {
	t.Parallel()
	en := uitext.WithLocale(context.Background(), uitext.EN)
	for name, tc := range map[string]struct {
		err      error
		sentinel error
		text     string
		locale   uitext.Locale
	}{
		"order, en":         {orderNotFound(en), model.ErrOrderNotFound, "This order could not be found.", uitext.EN},
		"order, default":    {notFound(context.Background(), pgx.ErrNoRows), model.ErrOrderNotFound, "找不到這張訂單", uitext.ZhTW},
		"after-sale, en":    {afterSaleNotFound(en), model.ErrAfterSaleNotFound, "This after-sales request could not be found.", uitext.EN},
		"after-sale, zh-TW": {afterSaleNotFound(context.Background()), model.ErrAfterSaleNotFound, "找不到這筆售後申請", uitext.ZhTW},
	} {
		var public *apperr.Error
		if !errors.As(tc.err, &public) {
			t.Errorf("%s: no public error in %v", name, tc.err)
			continue
		}
		if sentence, ok := public.UserSentence(); !ok || sentence.String() != tc.text || sentence.Lang() != tc.locale || apperr.KindOf(tc.err) != apperr.KindNotFound {
			t.Errorf("%s: public error = %+v", name, public)
		}
		if !errors.Is(tc.err, tc.sentinel) {
			t.Errorf("%s: %v no longer matches its sentinel", name, tc.err)
		}
	}
}
