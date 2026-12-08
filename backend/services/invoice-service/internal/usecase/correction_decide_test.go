package usecase

import (
	"testing"

	"github.com/Will413028/hawkr/go-pkg/codemeta"
)

func TestDecideCorrectionRoute(t *testing.T) {
	issued := codemeta.InvoiceDocumentStatusIssued.Value
	pending := codemeta.InvoiceDocumentStatusPending.Value

	allPass := CorrectionFacts{
		DocumentStatus:      issued,
		OperationOpen:       false,
		TrackSufficient:     true,
		CarrierValid:        true,
		WithinVoidDeadline:  true,
		NoExistingAllowance: true,
		ProviderAvailable:   true,
		AlreadyReported:     false,
	}
	with := func(mut func(*CorrectionFacts)) CorrectionFacts {
		f := allPass
		mut(&f)
		return f
	}

	cases := []struct {
		name       string
		facts      CorrectionFacts
		wantRoute  CorrectionRoute
		wantReason string
	}{
		{
			name:      "尚未開立 ＋ 還有 operation 可攔 → R03（不做任何 R04 預檢）",
			facts:     with(func(f *CorrectionFacts) { f.DocumentStatus = pending; f.OperationOpen = true }),
			wantRoute: RouteUpdateBeforeIssue,
		},
		{
			name: "尚未開立 ＋ 字軌不足／載具無效／已過期限／有折讓 → 仍走 R03",
			facts: with(func(f *CorrectionFacts) {
				f.DocumentStatus = pending
				f.OperationOpen = true
				f.TrackSufficient = false
				f.CarrierValid = false
				f.WithinVoidDeadline = false
				f.NoExistingAllowance = false
			}),
			wantRoute: RouteUpdateBeforeIssue,
		},
		{
			name:       "尚未開立 ＋ 沒有可攔的 operation → 婉拒（不得對未開立的憑證做作廢）",
			facts:      with(func(f *CorrectionFacts) { f.DocumentStatus = pending; f.OperationOpen = false }),
			wantRoute:  RouteReject,
			wantReason: codemeta.InvoiceCorrectionRejectReasonPastVoidDeadline.Value,
		},
		{
			name:      "已開立 ＋ 六項全過 → R04 作廢重開",
			facts:     allPass,
			wantRoute: RouteVoidAndReissue,
		},
		{
			name: "已申報優先於其他理由（同時有多項不過時，回最終局的那一個）",
			facts: with(func(f *CorrectionFacts) {
				f.AlreadyReported = true
				f.TrackSufficient = false
				f.CarrierValid = false
			}),
			wantRoute:  RouteReject,
			wantReason: codemeta.InvoiceCorrectionRejectReasonAlreadyReported.Value,
		},
		{
			name:       "已逾可作廢期限",
			facts:      with(func(f *CorrectionFacts) { f.WithinVoidDeadline = false }),
			wantRoute:  RouteReject,
			wantReason: codemeta.InvoiceCorrectionRejectReasonPastVoidDeadline.Value,
		},
		{
			name:       "已存在折讓（作廢會使折讓失去依據）",
			facts:      with(func(f *CorrectionFacts) { f.NoExistingAllowance = false }),
			wantRoute:  RouteReject,
			wantReason: codemeta.InvoiceCorrectionRejectReasonAllowanceExists.Value,
		},
		{
			name:       "字軌餘量不足（先確保可開再作廢）",
			facts:      with(func(f *CorrectionFacts) { f.TrackSufficient = false }),
			wantRoute:  RouteReject,
			wantReason: codemeta.InvoiceCorrectionRejectReasonTrackInsufficient.Value,
		},
		{
			name:       "更正後的載具無效",
			facts:      with(func(f *CorrectionFacts) { f.CarrierValid = false }),
			wantRoute:  RouteReject,
			wantReason: codemeta.InvoiceCorrectionRejectReasonCarrierInvalid.Value,
		},
		{
			name:       "服務商暫時不可用（買家稍後可再申請一次）",
			facts:      with(func(f *CorrectionFacts) { f.ProviderAvailable = false }),
			wantRoute:  RouteReject,
			wantReason: codemeta.InvoiceCorrectionRejectReasonProviderUnavailable.Value,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := decideCorrectionRoute(tc.facts)
			if got.Route != tc.wantRoute {
				t.Fatalf("Route = %v, want %v", got.Route, tc.wantRoute)
			}
			if got.RejectReason != tc.wantReason {
				t.Errorf("RejectReason = %q, want %q（買家會直接讀到這個碼對應的文字）",
					got.RejectReason, tc.wantReason)
			}
		})
	}
}

func TestDecideCorrectionRoute_NonRejectCarriesNoReason(t *testing.T) {
	for _, f := range []CorrectionFacts{
		{DocumentStatus: codemeta.InvoiceDocumentStatusPending.Value, OperationOpen: true},
		{
			DocumentStatus:  codemeta.InvoiceDocumentStatusIssued.Value,
			TrackSufficient: true, CarrierValid: true, WithinVoidDeadline: true,
			NoExistingAllowance: true, ProviderAvailable: true,
		},
	} {
		if got := decideCorrectionRoute(f); got.Route != RouteReject && got.RejectReason != "" {
			t.Errorf("Route=%v 不是婉拒，卻帶了理由碼 %q", got.Route, got.RejectReason)
		}
	}
}

func TestDecideCorrectionRoute_InProgressIsNotReject(t *testing.T) {
	inProgress := []string{
		codemeta.InvoiceDocumentStatusVoiding.Value,
		codemeta.InvoiceDocumentStatusIssuing.Value,
	}
	terminal := []string{
		codemeta.InvoiceDocumentStatusVoided.Value,
		codemeta.InvoiceDocumentStatusSuperseded.Value,
		codemeta.InvoiceDocumentStatusCancelledBeforeIssue.Value,
		codemeta.InvoiceDocumentStatusNotApplicable.Value,
		codemeta.InvoiceDocumentStatusResolvedExternally.Value,
	}

	for _, s := range inProgress {
		t.Run("進行中/"+s, func(t *testing.T) {
			got := decideCorrectionRoute(CorrectionFacts{DocumentStatus: s, OperationOpen: false})
			if got.Route != RouteOperationInProgress {
				t.Fatalf("Route = %v, want RouteOperationInProgress（呼叫端回 9351）", got.Route)
			}
			if got.RejectReason != "" {
				t.Errorf("RejectReason = %q，進行中不是婉拒，不得帶理由碼", got.RejectReason)
			}
			if got.RejectReason == codemeta.InvoiceCorrectionRejectReasonPastVoidDeadline.Value {
				t.Errorf("回了 PAST_VOID_DEADLINE —— 那句話對買家是終局的，而實情是等幾秒（#3020）")
			}
		})
	}

	for _, s := range terminal {
		t.Run("真終態/"+s, func(t *testing.T) {
			got := decideCorrectionRoute(CorrectionFacts{DocumentStatus: s, OperationOpen: false})
			if got.Route != RouteReject {
				t.Fatalf("Route = %v, want RouteReject（真終態沒有東西會再動它，"+
					"回『請稍後再試』會讓買家永遠等下去）", got.Route)
			}
		})
	}
}
