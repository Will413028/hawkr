package grpc

import (
	"testing"

	"github.com/Will413028/hawkr/go-pkg/codemeta"
	"github.com/Will413028/hawkr/invoice-service/internal/domain"
	"github.com/Will413028/hawkr/invoice-service/internal/usecase"
)

func TestCorrectionStatusNotices_CoversEveryStatus(t *testing.T) {
	for _, s := range codemeta.AllInvoiceCorrectionStatuss {
		if usecase.CorrectionStatusNotices[s.Value] == "" {
			t.Errorf("狀態 %s（%s）沒有文案", s.Value, s.Label)
		}
	}
	if len(usecase.CorrectionStatusNotices) != len(codemeta.AllInvoiceCorrectionStatuss) {
		t.Errorf("文案表 %d 筆、狀態 %d 個 —— 多出來的是已刪除的狀態值",
			len(usecase.CorrectionStatusNotices), len(codemeta.AllInvoiceCorrectionStatuss))
	}

	got := usecase.CorrectionStatusNotices[codemeta.InvoiceCorrectionStatusReissueFailed.Value]
	if !contains(got, "已作廢") {
		t.Errorf("REISSUE_FAILED 的文案沒有說出原發票已作廢：%q", got)
	}
}

func contains(s, sub string) bool {
	return len(s) >= len(sub) && (func() bool {
		for i := 0; i+len(sub) <= len(s); i++ {
			if s[i:i+len(sub)] == sub {
				return true
			}
		}
		return false
	})()
}

func TestToCorrectionData_FillsStatusNotice(t *testing.T) {
	for _, s := range codemeta.AllInvoiceCorrectionStatuss {
		got := toCorrectionData(domain.CorrectionRequest{Status: s.Value})
		if got.GetStatusNotice() == "" {
			t.Errorf("status=%s 的 statusNotice 是空的 —— B06 的 toast 會沒有內文", s.Value)
		}
		if got.GetStatusNotice() != usecase.CorrectionStatusNotices[s.Value] {
			t.Errorf("status=%s 沒有走共用文案表", s.Value)
		}
	}
}

func TestShippingFeeNotice_IsTheVerbatimSpecString(t *testing.T) {
	const spec = "物流費用已包含在本張發票的銷售額中，另列的物流明細不是另一張發票。"
	if usecase.ShippingFeeNotice != spec {
		t.Fatalf("與 58A §B04 的定版字串不符：\n got=%q\nwant=%q", usecase.ShippingFeeNotice, spec)
	}
}

func TestProviderExchange_FillsRequestIdFromCorrelationId(t *testing.T) {
	cid := "corr-abc-123"
	got := toProviderExchange(domain.ProviderAuditLogEntry{
		ID: 1, Endpoint: "/json/f0401", CorrelationID: &cid,
	})
	if got.GetRequestId() != cid {
		t.Fatalf("request_id 沒填或沒取 correlation_id：%q", got.GetRequestId())
	}
	none := toProviderExchange(domain.ProviderAuditLogEntry{ID: 2, Endpoint: "/json/f0401"})
	if none.GetRequestId() != "" {
		t.Fatalf("沒有 correlation_id 時應為空字串，實得 %q", none.GetRequestId())
	}
}

func TestToComplaintInfo_FillsExpectedDocKind(t *testing.T) {
	got := toComplaintInfo(usecase.ComplaintView{
		Complaint:       domain.Complaint{ID: 1},
		ExpectedDocKind: "RECEIPT",
	})
	if got.GetExpectedDocKind() != "RECEIPT" {
		t.Fatalf("expected_doc_kind 沒填：%q —— S09 卡上那一行會是空的", got.GetExpectedDocKind())
	}
	none := toComplaintInfo(usecase.ComplaintView{Complaint: domain.Complaint{ID: 2}})
	if none.GetExpectedDocKind() != "" {
		t.Fatalf("沒有來源時應為空字串，實得 %q", none.GetExpectedDocKind())
	}
}

func TestToComplaintInfo_FillsCaseNoFromTSID(t *testing.T) {
	const id int64 = 7500965941417607168
	got := toComplaintInfo(usecase.ComplaintView{Complaint: domain.Complaint{ID: id}})
	if got.GetCaseNo() != "7500965941417607168" {
		t.Fatalf("case_no = %q，want 該列的 TSID —— 空字串會讓 B07 整個編號區塊消失",
			got.GetCaseNo())
	}
	if got.GetCaseNo() != got.GetComplaintId() {
		t.Fatalf("case_no(%q) ≠ complaint_id(%q)：58 §5.1.12 定義兩者同源",
			got.GetCaseNo(), got.GetComplaintId())
	}
	other := toComplaintInfo(usecase.ComplaintView{Complaint: domain.Complaint{ID: id + 1}})
	if other.GetCaseNo() == got.GetCaseNo() {
		t.Fatal("兩件不同的申訴拿到同一個案件編號 ⇒ 它是常數，對客服指稱案件沒有用")
	}
}

func TestToComplaintInfo_StoreIdIsCallerSupplied(t *testing.T) {
	got := toComplaintInfo(usecase.ComplaintView{Complaint: domain.Complaint{ID: 7, IssuerID: 900}})
	if got.GetStoreId() != "" {
		t.Fatalf("mapper 不該自己填 store_id（它拿不到 issuer_ref_id）：%q", got.GetStoreId())
	}
	got.StoreId = fmtID(2636840881)
	if got.GetStoreId() != "2636840881" {
		t.Fatalf("覆寫後 store_id = %q", got.GetStoreId())
	}
	if got.GetStoreId() == fmtID(900) {
		t.Fatal("store_id 取到 IssuerID（PK）了 —— 那是 §6 明令不可互換的兩個鍵")
	}
}
