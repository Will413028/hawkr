package usecase

import (
	"testing"
	"time"

	"github.com/Will413028/hawkr/go-pkg/codemeta"
)

func TestAdminJobTabs_PartitionsAllOperationStatuses(t *testing.T) {
	seen := map[string]string{}
	for tab, statuses := range adminJobTabs {
		for _, st := range statuses {
			if prev, dup := seen[st]; dup {
				t.Fatalf("狀態 %q 同時屬於 %q 與 %q —— 同一筆 job 會出現在兩個分頁，ADM 會處理兩次", st, prev, tab)
			}
			seen[st] = tab
		}
	}

	all := codemeta.AllInvoiceOperationStatuss
	if len(seen) != len(all) {
		t.Fatalf("分割計數不符：六個分頁共 %d 個狀態，CodeMeta 有 %d 個", len(seen), len(all))
	}
	for _, meta := range all {
		if _, ok := seen[meta.Value]; !ok {
			t.Fatalf("狀態 %q 不屬於任何分頁 —— 它的 job 在 A05 的六個分頁裡都看不到（不會報錯，是消失）", meta.Value)
		}
	}

	want := map[string]int{
		"PENDING": 4, "RETRYING": 2, "NEEDS_ATTENTION": 3,
		"NEEDS_MANUAL": 7, "COMPLETED": 2, "CANCELLED": 2,
	}
	for tab, n := range want {
		if got := len(adminJobTabs[tab]); got != n {
			t.Fatalf("分頁 %q 應有 %d 個狀態，實得 %d", tab, n, got)
		}
	}
}

func TestSellerComplaintViews_PartitionAllComplaintStatuses(t *testing.T) {
	seen := map[string]string{}
	for view, statuses := range sellerComplaintViews {
		for _, st := range statuses {
			if prev, dup := seen[st]; dup {
				t.Fatalf("狀態 %q 同時屬於視圖 %q 與 %q，賣家會在兩個分頁看到同一件案子", st, prev, view)
			}
			seen[st] = view
		}
	}
	all := codemeta.AllInvoiceComplaintStatuss
	if len(seen) != len(all) {
		t.Fatalf("三個視圖共涵蓋 %d 個狀態，CodeMeta 有 %d 個（必須窮盡）", len(seen), len(all))
	}
	for _, meta := range all {
		if _, ok := seen[meta.Value]; !ok {
			t.Fatalf("狀態 %q 不屬於任何視圖 —— 那件案子在 S09 三個分頁裡都看不到", meta.Value)
		}
	}
}

func TestAdminComplaintTabs_OverdueIsACrossCuttingView(t *testing.T) {
	overdue, ok := adminComplaintTabs["OVERDUE"]
	if !ok {
		t.Fatal("A07 必須有 OVERDUE 分頁")
	}
	if !overdue.IncludeDueOverdue {
		t.Fatal("🔴 OVERDUE 退化成單純 status='OVERDUE' —— 三類最該被看到的逾期案件會從這一頁消失")
	}
	for _, want := range []string{
		codemeta.InvoiceComplaintStatusOpen.Value,
		codemeta.InvoiceComplaintStatusSellerResponded.Value,
		codemeta.InvoiceComplaintStatusEscalatedToAdm.Value,
	} {
		if !containsString(overdue.DueOverdue, want) {
			t.Fatalf("OVERDUE 的橫切集合缺 %q（§6.1.16 三類之一）", want)
		}
	}
	if !containsString(adminComplaintTabs["AWAITING_SELLER"].Statuses, codemeta.InvoiceComplaintStatusOverdue.Value) {
		t.Fatal("AWAITING_SELLER 必須含 OVERDUE：兩者對賣家的手勢相同（該你回了）")
	}
}

func TestUploadStatusProjections_PendingCoversNullAndInFlight(t *testing.T) {
	pending := uploadStatusProjections["PENDING"]
	if !pending.IncludeNull {
		t.Fatal("🔴 PENDING 必須涵蓋 NULL（還沒查過）—— 少了它那批 job 在四個投影值下都撈不出來")
	}
	for _, code := range []int16{1, 2, 3, 31, 32} {
		if !containsInt16(pending.Codes, code) {
			t.Fatalf("PENDING 缺在途碼 %d（chk_invdoc_upload_recheck 的正面枚舉）", code)
		}
	}
	for name, want := range map[string]int16{"UPLOADED": 99, "FAILED": 91, "NOT_FOUND": -1} {
		p := uploadStatusProjections[name]
		if len(p.Codes) != 1 || p.Codes[0] != want {
			t.Fatalf("%s 應恰好對應 AMEGO 碼 %d，實得 %v", name, want, p.Codes)
		}
		if p.IncludeNull {
			t.Fatalf("%s 不得涵蓋 NULL —— 那會把「還沒查過」誤報成已有結論", name)
		}
	}
}

func TestOpenJobStatuses_DerivesFromTabsNotASecondList(t *testing.T) {
	open := openJobStatuses()
	for _, tab := range []string{"PENDING", "RETRYING", "NEEDS_ATTENTION", adminJobNeedsManualTab} {
		for _, st := range adminJobTabs[tab] {
			if !containsString(open, st) {
				t.Fatalf("openJobStatuses 漏了 %q（來自分頁 %q）", st, tab)
			}
		}
	}
	for _, tab := range []string{"COMPLETED", "CANCELLED"} {
		for _, st := range adminJobTabs[tab] {
			if containsString(open, st) {
				t.Fatalf("🔴 已了結的狀態 %q（分頁 %q）混進了 openJobStatuses", st, tab)
			}
		}
	}
}

func TestProjectProviderStatus_ThreeStates(t *testing.T) {
	if got := projectProviderStatus(false, ""); got != codemeta.InvoiceProviderAccountStatusNotStarted.Value {
		t.Fatalf("查無列應投影成 NOT_STARTED（上線當天的全體），實得 %q", got)
	}
	if got := projectProviderStatus(true, ""); got != codemeta.InvoiceProviderAccountStatusConfigError.Value {
		t.Fatalf("有列但 status 為空字串應投影成 CONFIG_ERROR，實得 %q", got)
	}
	if got := projectProviderStatus(true, "NO_SUCH_STATUS"); got != codemeta.InvoiceProviderAccountStatusConfigError.Value {
		t.Fatalf("有列但 status 為值域外應投影成 CONFIG_ERROR，實得 %q", got)
	}
	active := codemeta.InvoiceProviderAccountStatusActive.Value
	if got := projectProviderStatus(true, active); got != active {
		t.Fatalf("已知狀態應原樣回傳，實得 %q", got)
	}
}

func TestTimelineEventOf_ProjectsFiveValuesOnly(t *testing.T) {
	cases := []struct {
		subject, toStatus, want string
		ok                      bool
	}{
		{subjectDocument, codemeta.InvoiceDocumentStatusIssued.Value, codemeta.InvoiceDocumentTimelineEventIssued.Value, true},
		{subjectDocument, codemeta.InvoiceDocumentStatusVoided.Value, codemeta.InvoiceDocumentTimelineEventVoided.Value, true},
		{subjectDocument, codemeta.InvoiceDocumentStatusSuperseded.Value, codemeta.InvoiceDocumentTimelineEventReissued.Value, true},
		{subjectCorrectionRequest, codemeta.InvoiceCorrectionStatusUpdatedBeforeIssue.Value, codemeta.InvoiceDocumentTimelineEventUpdated.Value, true},
		{subjectDocument, codemeta.InvoiceDocumentStatusPending.Value, "", false},
		{subjectDocument, codemeta.InvoiceDocumentStatusIssueFailed.Value, "", false},
		{subjectCorrectionRequest, codemeta.InvoiceDocumentStatusIssued.Value, "", false},
	}
	for _, c := range cases {
		got, ok := timelineEventOf(c.subject, c.toStatus)
		if ok != c.ok || got != c.want {
			t.Fatalf("timelineEventOf(%q,%q) = (%q,%v)，預期 (%q,%v)", c.subject, c.toStatus, got, ok, c.want, c.ok)
		}
	}
}

func TestParseInvoiceDateRange_RejectsLooseFormatsAndUsesTaipeiDayBoundary(t *testing.T) {
	for _, bad := range []string{"2026-8-1", "2026/08/01", "20260801", "2026-13-01", "2026-08-01T00:00:00Z", "今天"} {
		if _, err := ParseInvoiceDateRange(bad, ""); err == nil {
			t.Fatalf("%q 應該被拒絕（格式驗證要在最上游一次做對）", bad)
		}
	}

	got, err := ParseInvoiceDateRange("2026-08-01", "2026-08-31")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	wantFrom := time.Date(2026, 7, 31, 16, 0, 0, 0, time.UTC)
	if !got.From.Equal(wantFrom) {
		t.Fatalf("下界應為台北日界換算的 %v，實得 %v", wantFrom, got.From.UTC())
	}
	wantTo := time.Date(2026, 8, 31, 15, 59, 59, 0, time.UTC)
	if !got.To.Equal(wantTo) {
		t.Fatalf("上界應為當日台北 23:59:59，實得 %v", got.To.UTC())
	}

	empty, err := ParseInvoiceDateRange("", "")
	if err != nil || empty.From != nil || empty.To != nil {
		t.Fatalf("空字串應是「不篩」，實得 %+v err=%v", empty, err)
	}
}

func containsInt16(set []int16, v int16) bool {
	for _, s := range set {
		if s == v {
			return true
		}
	}
	return false
}
