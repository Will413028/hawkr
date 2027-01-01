package write

import (
	"context"
	"log/slog"
	"testing"

	"github.com/Will413028/hawkr/backend/internal/modules/im/internal/model"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

func TestClosedGuardErrorPrefersTheSender(t *testing.T) {
	s := New(Deps{Logger: slog.New(slog.DiscardHandler)})
	l := uitext.LocaleFrom(context.Background())
	gone := apperr.DeveloperOnly(apperr.KindNotFound, "gone")
	cases := []struct {
		name            string
		sender          model.PartyKind
		buyerErr, store error
		wantNil         bool
		wantReceiver    bool
	}{
		{"都通過", model.PartyStore, nil, nil, true, false},
		{"店家寄件人、雙方停用", model.PartyStore, gone, gone, false, false},
		{"買家寄件人、雙方停用", model.PartyBuyer, gone, gone, false, false},
		{"店家寄件人、只有買家停用", model.PartyStore, gone, nil, false, true},
		{"買家寄件人、只有店家停用", model.PartyBuyer, nil, gone, false, true},
		{"店家寄件人、只有店家停用", model.PartyStore, nil, gone, false, false},
		{"買家寄件人、只有買家停用", model.PartyBuyer, gone, nil, false, false},
	}
	for _, c := range cases {
		err := s.closedGuardError(l, c.buyerErr, c.store, c.sender)
		if c.wantNil {
			if err != nil {
				t.Errorf("%s：%v", c.name, err)
			}
			continue
		}
		if apperr.KindOf(err) != apperr.KindFailedPrecondition {
			t.Errorf("%s：kind %v", c.name, apperr.KindOf(err))
			continue
		}
		if got := model.ReasonOf(err) == model.ReasonReceiverDeleted; got != c.wantReceiver {
			t.Errorf("%s：receiver_deleted=%v，預期 %v", c.name, got, c.wantReceiver)
		}
	}
}
