package sellerside

import (
	"errors"
	"testing"

	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/model"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
)

func TestClosureCausePrecedence(t *testing.T) {
	for name, c := range map[string]struct {
		facts closureFacts
		want  string
	}{
		"只有需求變更":      {closureFacts{RequestChanged: true}, model.WriteClosedRequestChanged},
		"進行中的成交排在前面":  {closureFacts{ActiveAcceptance: true, RequestChanged: true}, model.WriteClosedActiveAcceptance},
		"需求變更排在期限前":   {closureFacts{DeadlinePassed: true, RequestChanged: true}, model.WriteClosedRequestChanged},
		"進行中的成交排在期限前": {closureFacts{DeadlinePassed: true, ActiveAcceptance: true}, model.WriteClosedActiveAcceptance},
		"只有期限":        {closureFacts{DeadlinePassed: true}, model.WriteClosedDeadlinePassed},
		"買家已刪排在前面":    {closureFacts{RequesterDeleted: true, RequestChanged: true}, model.WriteClosedRequesterDeleted},
		"買家已刪排在已結束前":  {closureFacts{RequesterDeleted: true, RequestClosed: true}, model.WriteClosedRequesterDeleted},
		"婉拒排在已結束前":    {closureFacts{Declined: true, RequestClosed: true}, model.WriteClosedDeclined},
		"已結束排在期限前":    {closureFacts{RequestClosed: true, DeadlinePassed: true, ActiveAcceptance: true, RequestChanged: true}, model.WriteClosedRequestClosed},
		"婉拒排在前面":      {closureFacts{Declined: true, RequestChanged: true}, model.WriteClosedDeclined},
		"沒有原因":        {closureFacts{}, ""},
	} {
		if got := c.facts.cause(); got != c.want {
			t.Errorf("%s：%q，要 %q", name, got, c.want)
		}
	}
}

func TestRequestChangedWriteErrorHasItsOwnReason(t *testing.T) {
	err := closedError(model.WriteClosedRequestChanged)
	var ae *apperr.Error
	if !errors.As(err, &ae) || ae.Kind() != apperr.KindFailedPrecondition || ae.Reason != apperr.ReasonRfqRequestChanged {
		t.Fatalf("err = %v", err)
	}
}
