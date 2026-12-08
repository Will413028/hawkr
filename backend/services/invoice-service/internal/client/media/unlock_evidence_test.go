package media

import "testing"

func TestUnlockEvidenceUsesInvoiceDocumentRefType(t *testing.T) {
	if InvoiceDocumentRefType == RefType {
		t.Fatal("解鎖證據不得與稅籍佐證共用 refType：ReleaseReferences 依 (ref_type, ref_id) 批次釋放")
	}
	if InvoiceDocumentRefType == "" {
		t.Fatal("InvoiceDocumentRefType 不得為空——空值會落進別人的 ref 空間")
	}
}

func TestFinalizeUnlockEvidenceEmptyTokenIsNoop(t *testing.T) {
	c := &Client{}
	key, err := c.FinalizeUnlockEvidence(t.Context(), "", 7001)
	if err != nil {
		t.Fatalf("空 token 不是錯誤：%v", err)
	}
	if key != "" {
		t.Fatalf("空 token 應回空字串，實得 %q", key)
	}
}
