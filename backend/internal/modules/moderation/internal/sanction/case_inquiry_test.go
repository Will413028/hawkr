package sanction

import (
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
	"slices"
	"testing"
	"time"
	"uuid"
)

var inquiryEpoch = time.Date(2026, 10, 19, 9, 0, 0, 0, time.UTC)

func openInquiry() CaseInquiry {
	return CaseInquiry{
		ID: ids.New[ids.CaseInquiryID](uuid.NewV7), CaseID: ids.New[ids.CaseID](uuid.NewV7), StoreID: idfixture.Store(1), Kind: InquiryKindRecords, Message: "請提供批次", CreatedAt: inquiryEpoch, CreatedByAdminID: idfixture.Admin(7),
		DueAt: inquiryEpoch.Add(InquiryDefaultDue),
	}
}

func repliedInquiry(received time.Time) CaseInquiry {
	i := openInquiry()
	i.Reply = &InquiryReply{Body: "已附上", Channel: InquiryChannelEmail, ReceivedAt: received, RecordedAt: received.Add(time.Hour), RecordedByAdminID: idfixture.Admin(8)}
	return i
}

func withdrawnInquiry(at time.Time, cause InquiryWithdrawCause) CaseInquiry {
	i := openInquiry()
	i.Withdrawn = &InquiryWithdrawal{At: at, AdminID: idfixture.Admin(9), Cause: cause}
	return i
}

func TestInquiryStateIsDerivedFromTheFacts(t *testing.T) {
	for name, tt := range map[string]struct {
		inquiry CaseInquiry
		want    InquiryState
	}{
		"沒有回覆也沒有撤回": {openInquiry(), InquiryStateOpen},
		"已回覆":       {repliedInquiry(inquiryEpoch.Add(time.Hour)), InquiryStateReplied},
		"管理員撤回":     {withdrawnInquiry(inquiryEpoch.Add(time.Hour), InquiryWithdrawAdmin), InquiryStateWithdrawn},
		"案件結案時撤回":   {withdrawnInquiry(inquiryEpoch.Add(time.Hour), InquiryWithdrawCaseClosed), InquiryStateWithdrawn},
	} {
		if got := tt.inquiry.State(); got != tt.want {
			t.Errorf("%s：State=%s，預期 %s", name, got, tt.want)
		}
		if got := tt.inquiry.Open(); got != (tt.want == InquiryStateOpen) {
			t.Errorf("%s：Open=%v", name, got)
		}
	}
	if got := InquiryStateValues(); !slices.Equal(got, []InquiryState{InquiryStateOpen, InquiryStateReplied, InquiryStateWithdrawn}) {
		t.Errorf("InquiryStateValues=%v", got)
	}
}

func TestInquiryAvailability(t *testing.T) {
	for name, tt := range map[string]struct {
		inquiry               CaseInquiry
		recordReply, withdraw []InquiryBlock
	}{
		"等賣家回覆": {openInquiry(), nil, nil},
		"已回覆":   {repliedInquiry(inquiryEpoch.Add(time.Hour)), []InquiryBlock{InquiryBlockReplied}, []InquiryBlock{InquiryBlockReplied}},
		"已撤回":   {withdrawnInquiry(inquiryEpoch.Add(time.Hour), InquiryWithdrawCaseClosed), []InquiryBlock{InquiryBlockWithdrawn}, []InquiryBlock{InquiryBlockWithdrawn}},
	} {
		a := tt.inquiry.Availability()
		if !slices.Equal(a.RecordReply, tt.recordReply) || !slices.Equal(a.Withdraw, tt.withdraw) {
			t.Errorf("%s：RecordReply=%v Withdraw=%v", name, a.RecordReply, a.Withdraw)
		}
	}
}

func TestEveryInquiryBlockHasADistinctSentence(t *testing.T) {
	seen := map[string]InquiryBlock{}
	for _, b := range InquiryBlockValues() {
		msg := b.Text().String()
		if msg == "" {
			t.Errorf("InquiryBlock %s 沒有句子", b)
		}
		if prev, dup := seen[msg]; dup {
			t.Errorf("InquiryBlock %s 與 %s 是同一句：%q", b, prev, msg)
		}
		seen[msg] = b
	}
	if InquiryBlock("UNKNOWN").Text().String() != "" {
		t.Error("不認得的原因不得有句子")
	}
}
