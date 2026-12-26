package measure

import (
	"errors"
	"testing"
	"time"

	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/sanction"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/errsentence"
)

func TestActionUnavailableErrorSaysTheFirstReasonText(t *testing.T) {
	read := time.Date(2026, 10, 16, 12, 0, 0, 0, time.UTC)
	type cell struct {
		status sanction.MeasureStatus
		kind   sanction.MeasureKind
		state  sanction.MeasureState
	}
	var cells []cell
	for _, kind := range sanction.MeasureKindValues() {
		cells = append(cells, cell{sanction.MeasureStatusRevoked, kind, sanction.StateRevoked})
		if !kind.Restrictive() {
			cells = append(cells, cell{sanction.MeasureStatusEnforced, kind, sanction.StateIssued})
			continue
		}
		for _, state := range []sanction.MeasureState{sanction.StateActive, sanction.StateEnded, sanction.StateScheduled} {
			cells = append(cells, cell{sanction.MeasureStatusEnforced, kind, state})
		}
	}
	requestSets := [][]sanction.MeasureRequest{
		nil,
		{{Kind: sanction.RequestKindAppeal, State: sanction.RequestPending}},
		{{Kind: sanction.RequestKindAppeal, State: sanction.RequestRejected}},
		{{Kind: sanction.RequestKindRemediation, State: sanction.RequestPending}},
	}
	checked, withReasons := 0, 0
	for _, c := range cells {
		for _, requests := range requestSets {
			m := sanction.Measure{Kind: c.kind, Status: c.status, State: c.state, Basis: sanction.BasisViolation, ReadAt: read, Requests: requests}
			for _, action := range sanction.MeasureActionValues() {
				reasons := m.ActionUnavailableReasons(action)
				err := errActionUnavailable(m, action)
				var ae *apperr.Error
				if apperr.KindOf(err) != apperr.KindFailedPrecondition || !errors.As(err, &ae) {
					t.Fatalf("%+v %s：%v", c, action, err)
				}
				checked++
				if len(reasons) == 0 {
					if errsentence.Of(ae) == "" {
						t.Errorf("%+v %s：清單為空時也要有通用文字", c, action)
					}
					continue
				}
				withReasons++
				want := sanction.ActionUnavailableText(reasons[0], action).String()
				if want == "" || errsentence.Of(ae) != want {
					t.Errorf("%+v %s：錯誤文字 %q，第一個原因 %q 的文字是 %q", c, action, errsentence.Of(ae), reasons[0], want)
				}
			}
		}
	}
	if checked != len(cells)*len(requestSets)*len(sanction.MeasureActionValues()) || withReasons == 0 {
		t.Fatalf("checked=%d withReasons=%d", checked, withReasons)
	}
}
