package registry

import (
	"testing"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"

	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/model"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

func TestGoldenGovernanceRendering(t *testing.T) {
	cases := []struct {
		typ, params       string
		locale            uitext.Locale
		title, body, link string
	}{
		{"store_suspended", `{"store_id":"00000000-0000-7000-800c-00000000000b","measure_id":"0190a000-0000-7000-8000-000000000002","occurred_at":"2026-11-23T04:30:00Z"}`, uitext.ZhTW, "店家已被停權", "你的店家已於 2026/11/23 12:30 因平台措施被停權，部分功能受到限制。請到賣家中心查看詳情。", "/seller/measures/0190a000-0000-7000-8000-000000000002"},
		{"store_suspended", `{"store_id":"00000000-0000-7000-800c-00000000000b","measure_id":"0190a000-0000-7000-8000-000000000002","occurred_at":"2026-11-23T04:30:00Z"}`, uitext.EN, "Your store has been suspended", "Your store was suspended on 2026/11/23 12:30 because of a platform measure, and some features are restricted. See the seller center for details.", "/en/seller/measures/0190a000-0000-7000-8000-000000000002"},
		{"store_content_taken_down", `{"store_id":"00000000-0000-7000-800c-00000000000b","measure_id":"0190a000-0000-7000-8000-000000000002","item_count":2,"occurred_at":"2026-11-23T04:30:00Z"}`, uitext.ZhTW, "店家內容已被下架", "平台已於 2026/11/23 12:30 下架你店家的 2 項內容。請到賣家中心查看措施詳情與申覆方式。", "/seller/measures/0190a000-0000-7000-8000-000000000002"},
		{"store_content_taken_down", `{"store_id":"00000000-0000-7000-800c-00000000000b","measure_id":"0190a000-0000-7000-8000-000000000002","item_count":2,"occurred_at":"2026-11-23T04:30:00Z"}`, uitext.EN, "Content from your store was taken down", "The platform took down 2 item(s) of your store's content on 2026/11/23 12:30. See the seller center for the measure and how to appeal.", "/en/seller/measures/0190a000-0000-7000-8000-000000000002"},
		{"store_measure_issued", `{"store_id":"00000000-0000-7000-800c-00000000000b","measure_id":"0190a000-0000-7000-8000-000000000002","kind":"WARNING","occurred_at":"2026-11-23T04:30:00Z"}`, uitext.ZhTW, "店家收到警告", "平台已於 2026/11/23 12:30 對你的店家發出警告。請到賣家中心查看事由與後續處理。", "/seller/measures/0190a000-0000-7000-8000-000000000002"},
		{"store_measure_issued", `{"store_id":"00000000-0000-7000-800c-00000000000b","measure_id":"0190a000-0000-7000-8000-000000000002","kind":"WARNING","occurred_at":"2026-11-23T04:30:00Z"}`, uitext.EN, "Your store received a warning", "The platform issued a warning to your store on 2026/11/23 12:30. See the seller center for the grounds and next steps.", "/en/seller/measures/0190a000-0000-7000-8000-000000000002"},
		{"store_measure_revised", `{"store_id":"00000000-0000-7000-800c-00000000000b","measure_id":"0190a000-0000-7000-8000-000000000002","revision":2,"occurred_at":"2026-11-23T04:30:00Z"}`, uitext.ZhTW, "店家措施內容已更新", "平台已於 2026/11/23 12:30 更新對你的店家的措施內容（第 2 版）。請到賣家中心查看。", "/seller/measures/0190a000-0000-7000-8000-000000000002"},
		{"store_measure_revised", `{"store_id":"00000000-0000-7000-800c-00000000000b","measure_id":"0190a000-0000-7000-8000-000000000002","revision":2,"occurred_at":"2026-11-23T04:30:00Z"}`, uitext.EN, "A measure on your store was updated", "The platform updated a measure on your store on 2026/11/23 12:30 (revision 2). See the seller center.", "/en/seller/measures/0190a000-0000-7000-8000-000000000002"},
		{"store_measure_ended", `{"store_id":"00000000-0000-7000-800c-00000000000b","measure_id":"0190a000-0000-7000-8000-000000000002","occurred_at":"2026-11-23T04:30:00Z","store_suspension":"CONTINUES"}`, uitext.ZhTW, "店家措施已結束", "對你的店家的一項措施已於 2026/11/23 12:30 結束。請到賣家中心查看。你的店家仍有其他停權生效中。", "/seller/measures/0190a000-0000-7000-8000-000000000002"},
		{"store_measure_revoked", `{"store_id":"00000000-0000-7000-800c-00000000000b","measure_id":"0190a000-0000-7000-8000-000000000002","occurred_at":"2026-11-23T04:30:00Z","store_suspension":"CONTINUES"}`, uitext.EN, "A measure on your store has been revoked", "A measure on your store was revoked on 2026/11/23 12:30. See the seller center. Another suspension on your store is still in effect.", "/en/seller/measures/0190a000-0000-7000-8000-000000000002"},
		{"store_measure_ended", `{"store_id":"00000000-0000-7000-800c-00000000000b","measure_id":"0190a000-0000-7000-8000-000000000002","occurred_at":"2026-11-23T04:30:00Z","store_suspension":"LIFTED"}`, uitext.ZhTW, "店家已解除停權", "你的店家已於 2026/11/23 12:30 解除停權，可以恢復經營。", "/seller/measures/0190a000-0000-7000-8000-000000000002"},
		{"store_measure_revoked", `{"store_id":"00000000-0000-7000-800c-00000000000b","measure_id":"0190a000-0000-7000-8000-000000000002","occurred_at":"2026-11-23T04:30:00Z","store_suspension":"LIFTED"}`, uitext.EN, "Your store suspension has been lifted", "Your store suspension was lifted on 2026/11/23 12:30. You can run your store normally again.", "/en/seller/measures/0190a000-0000-7000-8000-000000000002"},
		{"store_measure_issued", `{"store_id":"00000000-0000-7000-800c-00000000000b","measure_id":"0190a000-0000-7000-8000-000000000002","occurred_at":"2026-11-23T04:30:00Z","kind":"TERMINATION","starts_at":"2026-12-23T04:30:00Z"}`, uitext.ZhTW, "平台通知終止合作", "平台已於 2026/11/23 12:30 對你的店家發出終止合作的措施。請到賣家中心查看事由與申覆方式。本次終止合作自 2026/12/23 12:30 起生效。", "/seller/measures/0190a000-0000-7000-8000-000000000002"},
		{"store_measure_ended", `{"store_id":"00000000-0000-7000-800c-00000000000b","measure_id":"0190a000-0000-7000-8000-000000000002","occurred_at":"2026-11-23T04:30:00Z"}`, uitext.ZhTW, "店家措施已結束", "對你的店家的一項措施已於 2026/11/23 12:30 結束。請到賣家中心查看。", "/seller/measures/0190a000-0000-7000-8000-000000000002"},
		{"store_measure_ended", `{"store_id":"00000000-0000-7000-800c-00000000000b","measure_id":"0190a000-0000-7000-8000-000000000002","occurred_at":"2026-11-23T04:30:00Z"}`, uitext.EN, "A measure on your store has ended", "A measure on your store ended on 2026/11/23 12:30. See the seller center.", "/en/seller/measures/0190a000-0000-7000-8000-000000000002"},
		{"store_measure_revoked", `{"store_id":"00000000-0000-7000-800c-00000000000b","measure_id":"0190a000-0000-7000-8000-000000000002","occurred_at":"2026-11-23T04:30:00Z"}`, uitext.ZhTW, "店家措施已撤銷", "對你的店家的一項措施已於 2026/11/23 12:30 撤銷。請到賣家中心查看。", "/seller/measures/0190a000-0000-7000-8000-000000000002"},
		{"store_measure_revoked", `{"store_id":"00000000-0000-7000-800c-00000000000b","measure_id":"0190a000-0000-7000-8000-000000000002","occurred_at":"2026-11-23T04:30:00Z"}`, uitext.EN, "A measure on your store has been revoked", "A measure on your store was revoked on 2026/11/23 12:30. See the seller center.", "/en/seller/measures/0190a000-0000-7000-8000-000000000002"},
		{"store_measure_request_decided", `{"store_id":"00000000-0000-7000-800c-00000000000b","measure_id":"0190a000-0000-7000-8000-000000000002","request_id":"0190a000-0000-7000-8000-000000000003","request_kind":"APPEAL","outcome":"REJECTED","occurred_at":"2026-11-23T04:30:00Z"}`, uitext.ZhTW, "申覆未獲通過", "你對店家措施提出的申覆已於 2026/11/23 12:30 審理完畢，未獲通過。請到賣家中心查看。", "/seller/measures/0190a000-0000-7000-8000-000000000002"},
		{"store_measure_request_decided", `{"store_id":"00000000-0000-7000-800c-00000000000b","measure_id":"0190a000-0000-7000-8000-000000000002","request_id":"0190a000-0000-7000-8000-000000000003","request_kind":"APPEAL","outcome":"REJECTED","occurred_at":"2026-11-23T04:30:00Z"}`, uitext.EN, "Your appeal was not accepted", "Your appeal against a measure on your store was reviewed on 2026/11/23 12:30 and was not accepted. See the seller center.", "/en/seller/measures/0190a000-0000-7000-8000-000000000002"},
		{"store_measure_request_decided", `{"store_id":"00000000-0000-7000-800c-00000000000b","measure_id":"0190a000-0000-7000-8000-000000000002","request_id":"0190a000-0000-7000-8000-000000000003","request_kind":"REMEDIATION","outcome":"ACCEPTED","occurred_at":"2026-11-23T04:30:00Z"}`, uitext.ZhTW, "解除請求已獲通過", "你提出的措施解除請求已於 2026/11/23 12:30 審理完畢，獲得通過，措施已結束。請到賣家中心查看。", "/seller/measures/0190a000-0000-7000-8000-000000000002"},
		{"kyc_approved", `{"store_id":"00000000-0000-7000-800c-00000000000b","application_id":"0190a000-0000-7000-8000-000000000007","occurred_at":"2026-11-23T04:30:00Z"}`, uitext.ZhTW, "店家審核已通過", "你的店家審核已於 2026/11/23 12:30 通過。請到賣家中心繼續設定。", "/seller/onboarding"},
		{"kyc_approved", `{"store_id":"00000000-0000-7000-800c-00000000000b","application_id":"0190a000-0000-7000-8000-000000000007","occurred_at":"2026-11-23T04:30:00Z"}`, uitext.EN, "Your store verification was approved", "Your store verification was approved on 2026/11/23 12:30. Continue the setup in the seller center.", "/en/seller/onboarding"},
		{"kyc_rejected", `{"store_id":"00000000-0000-7000-800c-00000000000b","application_id":"0190a000-0000-7000-8000-000000000007","occurred_at":"2026-11-23T04:30:00Z"}`, uitext.ZhTW, "店家審核被退回", "你的店家審核已於 2026/11/23 12:30 被退回。請到賣家中心查看退回原因並重新送出。", "/seller/onboarding"},
		{"kyc_rejected", `{"store_id":"00000000-0000-7000-800c-00000000000b","application_id":"0190a000-0000-7000-8000-000000000007","occurred_at":"2026-11-23T04:30:00Z"}`, uitext.EN, "Your store verification was returned", "Your store verification was returned on 2026/11/23 12:30. See the seller center for the reason and resubmit.", "/en/seller/onboarding"},
		{"store_case_inquiry", `{"store_id":"00000000-0000-7000-800c-00000000000b","inquiry_id":"0190a000-0000-7000-8000-000000000003","kind":"RECORDS","due_at":"2026-11-26T04:30:00Z","occurred_at":"2026-11-23T04:30:00Z"}`, uitext.ZhTW, "平台對你的店家發出詢問", "平台請你的店家提供相關紀錄，請於 2026/11/26 12:30 前回覆。詳情請到賣家中心查看。", "/seller/inquiries/0190a000-0000-7000-8000-000000000003"},
		{"store_case_inquiry", `{"store_id":"00000000-0000-7000-800c-00000000000b","inquiry_id":"0190a000-0000-7000-8000-000000000003","kind":"RECORDS","due_at":"2026-11-26T04:30:00Z","occurred_at":"2026-11-23T04:30:00Z"}`, uitext.EN, "The platform has sent your store an inquiry", "The platform asked your store to provide records. Please reply by 2026/11/26 12:30. See the seller center for details.", "/en/seller/inquiries/0190a000-0000-7000-8000-000000000003"},
		{"delegation_session_ended", `{"store_id":"00000000-0000-7000-800c-00000000000b","session_id":"0196a2b0-0000-7000-8000-000000000005","reason":"SELLER_REQUEST","end_kind":"ENDED","read_count":3,"change_count":2,"reveal_count":1,"occurred_at":"2026-11-23T04:30:00Z"}`, uitext.ZhTW, "平台人員的代行已結束", "平台人員於 2026/11/23 12:30 結束了對你店家的代行（理由：賣家要求）。期間讀取 3 次、修改 2 次、查看完整個資 1 次。你可以在「代行紀錄」看到每一筆動作。", "/seller-center/delegation-activity"},
		{"delegation_session_ended", `{"store_id":"00000000-0000-7000-800c-00000000000b","session_id":"0196a2b0-0000-7000-8000-000000000005","reason":"SELLER_REQUEST","end_kind":"EXPIRED","read_count":3,"change_count":2,"reveal_count":1,"occurred_at":"2026-11-23T04:30:00Z"}`, uitext.ZhTW, "平台人員的代行已結束", "平台人員對你店家的代行已於 2026/11/23 12:30 到期結束（理由：賣家要求）。期間讀取 3 次、修改 2 次、查看完整個資 1 次。你可以在「代行紀錄」看到每一筆動作。", "/seller-center/delegation-activity"},
		{"delegation_session_ended", `{"store_id":"00000000-0000-7000-800c-00000000000b","session_id":"0196a2b0-0000-7000-8000-000000000005","reason":"SELLER_REQUEST","end_kind":"REVOKED","read_count":3,"change_count":2,"reveal_count":1,"occurred_at":"2026-11-23T04:30:00Z"}`, uitext.ZhTW, "平台已撤銷一次代行", "平台已於 2026/11/23 12:30 撤銷對你店家的代行（理由：賣家要求）。撤銷前讀取 3 次、修改 2 次、查看完整個資 1 次。你可以在「代行紀錄」看到每一筆動作。", "/seller-center/delegation-activity"},
		{"delegation_session_ended", `{"store_id":"00000000-0000-7000-800c-00000000000b","session_id":"0196a2b0-0000-7000-8000-000000000005","reason":"SELLER_REQUEST","end_kind":"ENDED","read_count":3,"change_count":2,"reveal_count":1,"occurred_at":"2026-11-23T04:30:00Z"}`, uitext.EN, "Platform staff finished operating your store", "Platform staff finished operating your store at 2026/11/23 12:30 (reason: seller request). During the session they read 3 item(s), changed 2, and viewed full personal details 1 time(s). See every action in Delegation activity.", "/en/seller-center/delegation-activity"},
		{"delegation_session_ended", `{"store_id":"00000000-0000-7000-800c-00000000000b","session_id":"0196a2b0-0000-7000-8000-000000000005","reason":"SELLER_REQUEST","end_kind":"EXPIRED","read_count":3,"change_count":2,"reveal_count":1,"occurred_at":"2026-11-23T04:30:00Z"}`, uitext.EN, "Platform staff finished operating your store", "Platform staff access to your store expired at 2026/11/23 12:30 (reason: seller request). During the session they read 3 item(s), changed 2, and viewed full personal details 1 time(s). See every action in Delegation activity.", "/en/seller-center/delegation-activity"},
		{"delegation_session_ended", `{"store_id":"00000000-0000-7000-800c-00000000000b","session_id":"0196a2b0-0000-7000-8000-000000000005","reason":"SELLER_REQUEST","end_kind":"REVOKED","read_count":3,"change_count":2,"reveal_count":1,"occurred_at":"2026-11-23T04:30:00Z"}`, uitext.EN, "The platform revoked a staff session on your store", "The platform revoked staff access to your store at 2026/11/23 12:30 (reason: seller request). Before that they read 3 item(s), changed 2, and viewed full personal details 1 time(s). See every action in Delegation activity.", "/en/seller-center/delegation-activity"},
		{"store_deletion_requested", `{"store_id":"00000000-0000-7000-800c-00000000000b","event_id":"0190a000-0000-7000-8000-000000000007","occurred_at":"2026-11-23T04:30:00Z"}`, uitext.ZhTW, "已收到帳號刪除申請，商店關閉中", "我們於 2026/11/23 12:30 收到你的帳號刪除申請，你的商店已停止接單，訂單與售後全部結束後會關閉。此申請無法撤回。若這不是你的操作，請盡快聯絡客服。", ""},
		{"store_deletion_requested", `{"store_id":"00000000-0000-7000-800c-00000000000b","event_id":"0190a000-0000-7000-8000-000000000007","occurred_at":"2026-11-23T04:30:00Z"}`, uitext.EN, "We received your account deletion request; your store is closing", "We received your account deletion request on 2026/11/23 12:30. Your store has stopped taking orders and will close once all orders and after-sales cases are finished. This request cannot be withdrawn. If this was not you, please contact support as soon as possible.", ""},
		{"store_closed", `{"account_id":"00000000-0000-7000-800a-000000000001","store_id":"00000000-0000-7000-800c-00000000000b","event_id":"0190a000-0000-7000-8000-000000000007","occurred_at":"2026-11-23T04:30:00Z"}`, uitext.ZhTW, "商店已關閉", "你的商店已於 2026/11/23 12:30 關閉。還沒轉入的款項會繼續處理，請到帳號頁面查看。", "/seller-center/earnings"},
		{"store_closed", `{"account_id":"00000000-0000-7000-800a-000000000001","store_id":"00000000-0000-7000-800c-00000000000b","event_id":"0190a000-0000-7000-8000-000000000007","occurred_at":"2026-11-23T04:30:00Z"}`, uitext.EN, "Your store is closed", "Your store closed on 2026/11/23 12:30. Payments that haven't been transferred yet will still be processed. See your account page for details.", "/en/seller-center/earnings"},
		{"store_resumed", `{"store_id":"00000000-0000-7000-800c-00000000000b","event_id":"0190a000-0000-7000-8000-000000000007","occurred_at":"2026-11-23T04:30:00Z"}`, uitext.ZhTW, "商店已恢復營業", "你的商店已於 2026/11/23 12:30 恢復營業，可以繼續接單。", "/seller-center/suspended"},
		{"store_resumed", `{"store_id":"00000000-0000-7000-800c-00000000000b","event_id":"0190a000-0000-7000-8000-000000000007","occurred_at":"2026-11-23T04:30:00Z"}`, uitext.EN, "Your store is open again", "Your store reopened on 2026/11/23 12:30 and can take orders again.", "/en/seller-center/suspended"},
		{"buyer_deletion_requested", `{"buyer_id":"00000000-0000-7000-800b-00000000002a","event_id":"0190a000-0000-7000-8000-000000000007","occurred_at":"2026-11-23T04:30:00Z"}`, uitext.ZhTW, "已收到帳號刪除申請", "我們於 2026/11/23 12:30 收到你的帳號刪除申請，待未完成的訂單處理完畢後會刪除帳號，此申請無法撤回。若這不是你的操作，請盡快聯絡客服。", ""},
		{"buyer_deletion_requested", `{"buyer_id":"00000000-0000-7000-800b-00000000002a","event_id":"0190a000-0000-7000-8000-000000000007","occurred_at":"2026-11-23T04:30:00Z"}`, uitext.EN, "We received your account deletion request", "We received your account deletion request on 2026/11/23 12:30. Your account will be deleted once any open orders are settled, and this request cannot be withdrawn. If this was not you, please contact support as soon as possible.", ""},
		{"payout_account_activated", `{"store_id":"00000000-0000-7000-800c-00000000000b","occurred_at":"2026-11-23T04:30:00Z"}`, uitext.ZhTW, "收款帳戶已啟用", "你的收款帳戶已於 2026/11/23 12:30 啟用，之後的訂單款項可以轉入。", "/seller-center/earnings"},
		{"payout_account_activated", `{"store_id":"00000000-0000-7000-800c-00000000000b","occurred_at":"2026-11-23T04:30:00Z"}`, uitext.EN, "Your payout account is active", "Your payout account became active on 2026/11/23 12:30. Order proceeds can now be transferred to it.", "/en/seller-center/earnings"},
		{"payout_account_deadline", `{"store_id":"00000000-0000-7000-800c-00000000000b","deadline":"2026-11-26T04:30:00Z","tier":"SEVEN_DAYS","occurred_at":"2026-11-23T04:30:00Z"}`, uitext.ZhTW, "收款帳戶補件期限將至", "你的收款帳戶還有資料待補，請在 2026/11/26 12:30 前補齊，逾期收款功能可能受到限制。", "/seller-center/earnings"},
		{"payout_account_deadline", `{"store_id":"00000000-0000-7000-800c-00000000000b","deadline":"2026-11-26T04:30:00Z","tier":"SEVEN_DAYS","occurred_at":"2026-11-23T04:30:00Z"}`, uitext.EN, "Your payout account documents are due soon", "Your payout account still needs information. Please provide it by 2026/11/26 12:30; after that, payouts may be restricted.", "/en/seller-center/earnings"},
		{"rfq_invited", `{"store_id":"00000000-0000-7000-800c-00000000000b","publication_id":"0190a000-0000-7000-8000-000000000004","invite_id":"0190a000-0000-7000-8000-000000000003","occurred_at":"2026-11-23T04:30:00Z"}`, uitext.ZhTW, "有買家邀請你的店家報價", "有買家發出新的詢價並邀請你的店家回覆。", "/seller-center/rfqs/0190a000-0000-7000-8000-000000000004"},
		{"rfq_invited", `{"store_id":"00000000-0000-7000-800c-00000000000b","publication_id":"0190a000-0000-7000-8000-000000000004","invite_id":"0190a000-0000-7000-8000-000000000003","occurred_at":"2026-11-23T04:30:00Z"}`, uitext.EN, "A buyer invited your store to quote", "A buyer published a new request for quotation and invited your store to respond.", "/en/seller-center/rfqs/0190a000-0000-7000-8000-000000000004"},
		{"content_hidden", `{"enforcement_id":"0190a000-0000-7000-8000-00000000000a","buyer_id":"00000000-0000-7000-800b-00000000002a","source":"SOCIAL","category":"SPAM","appeal_deadline":"2027-05-26T04:30:00Z","occurred_at":"2026-11-23T04:30:00Z"}`, uitext.ZhTW, "你的內容已被隱藏", "你的留言於 2026/11/23 12:30 因「垃圾訊息」被隱藏。如有異議，可在 2027/05/26 12:30 前提出一次申覆。", "/account/enforcements/0190a000-0000-7000-8000-00000000000a"},
		{"content_hidden", `{"enforcement_id":"0190a000-0000-7000-8000-00000000000a","buyer_id":"00000000-0000-7000-800b-00000000002a","source":"SOCIAL","category":"SPAM","appeal_deadline":"2027-05-26T04:30:00Z","occurred_at":"2026-11-23T04:30:00Z"}`, uitext.EN, "Your content has been hidden", "Your comment was hidden on 2026/11/23 12:30 for the following reason: Spam. You can appeal once before 2027/05/26 12:30.", "/en/account/enforcements/0190a000-0000-7000-8000-00000000000a"},
		{"content_hide_lifted", `{"enforcement_id":"0190a000-0000-7000-8000-00000000000a","buyer_id":"00000000-0000-7000-800b-00000000002a","source":"REVIEW","occurred_at":"2026-11-23T04:30:00Z"}`, uitext.ZhTW, "內容隱藏已解除", "平台已於 2026/11/23 12:30 解除對你評價的隱藏。", "/account/enforcements/0190a000-0000-7000-8000-00000000000a"},
		{"content_hide_lifted", `{"enforcement_id":"0190a000-0000-7000-8000-00000000000a","buyer_id":"00000000-0000-7000-800b-00000000002a","source":"REVIEW","occurred_at":"2026-11-23T04:30:00Z"}`, uitext.EN, "The hide on your content has been lifted", "The platform lifted the hide on your review on 2026/11/23 12:30.", "/en/account/enforcements/0190a000-0000-7000-8000-00000000000a"},
		{"report_received", `{"report_id":"0190a000-0000-7000-8000-000000000004","buyer_id":"00000000-0000-7000-800b-00000000002a","occurred_at":"2026-11-23T04:30:00Z"}`, uitext.ZhTW, "已收到你的檢舉", "我們已收到你提交的檢舉資料，會依規定處理，處理結果會再通知你。", "/account/reports/0190a000-0000-7000-8000-000000000004"},
		{"report_received", `{"report_id":"0190a000-0000-7000-8000-000000000004","buyer_id":"00000000-0000-7000-800b-00000000002a","occurred_at":"2026-11-23T04:30:00Z"}`, uitext.EN, "We received your report", "We received the report you submitted and will handle it according to our policies. We will notify you of the outcome.", "/en/account/reports/0190a000-0000-7000-8000-000000000004"},
		{"store_report_received", `{"report_id":"0190a000-0000-7000-8000-000000000004","store_id":"00000000-0000-7000-800c-00000000000b","occurred_at":"2026-11-23T04:30:00Z"}`, uitext.ZhTW, "已收到你的檢舉", "我們已收到你提交的檢舉資料，會依規定處理，處理結果會再通知你。", ""},
		{"store_report_received", `{"report_id":"0190a000-0000-7000-8000-000000000004","store_id":"00000000-0000-7000-800c-00000000000b","occurred_at":"2026-11-23T04:30:00Z"}`, uitext.EN, "We received your report", "We received the report you submitted and will handle it according to our policies. We will notify you of the outcome.", ""},
		{"report_resolved", `{"report_id":"0190a000-0000-7000-8000-000000000004","buyer_id":"00000000-0000-7000-800b-00000000002a","outcome":"ACTION_TAKEN","occurred_at":"2026-11-23T04:30:00Z"}`, uitext.ZhTW, "你的檢舉有結果了", "你的檢舉已處理完畢：平台已依規定處理。", "/account/reports/0190a000-0000-7000-8000-000000000004"},
		{"report_resolved", `{"report_id":"0190a000-0000-7000-8000-000000000004","buyer_id":"00000000-0000-7000-800b-00000000002a","outcome":"ACTION_TAKEN","occurred_at":"2026-11-23T04:30:00Z"}`, uitext.EN, "Your report has an outcome", "Your report has been handled: the platform has taken action.", "/en/account/reports/0190a000-0000-7000-8000-000000000004"},
		{"store_report_resolved", `{"report_id":"0190a000-0000-7000-8000-000000000004","store_id":"00000000-0000-7000-800c-00000000000b","outcome":"NO_VIOLATION","occurred_at":"2026-11-23T04:30:00Z"}`, uitext.ZhTW, "你的檢舉有結果了", "你的檢舉已處理完畢：經審查，未發現違規。", ""},
		{"store_report_resolved", `{"report_id":"0190a000-0000-7000-8000-000000000004","store_id":"00000000-0000-7000-800c-00000000000b","outcome":"NO_VIOLATION","occurred_at":"2026-11-23T04:30:00Z"}`, uitext.EN, "Your report has an outcome", "Your report has been handled: after review, no violation was found.", ""},
		{"report_insufficient", `{"report_id":"0190a000-0000-7000-8000-000000000004","buyer_id":"00000000-0000-7000-800b-00000000002a","occurred_at":"2026-11-23T04:30:00Z"}`, uitext.ZhTW, "你的檢舉需要補充內容", "目前的資料不足以判斷，請到「我的檢舉」補充說明或附件。", "/account/reports/0190a000-0000-7000-8000-000000000004"},
		{"report_insufficient", `{"report_id":"0190a000-0000-7000-8000-000000000004","buyer_id":"00000000-0000-7000-800b-00000000002a","occurred_at":"2026-11-23T04:30:00Z"}`, uitext.EN, "Your report needs more information", "There is not enough information to review your report yet. Add more details or attachments under My reports.", "/en/account/reports/0190a000-0000-7000-8000-000000000004"},
		{"store_report_insufficient", `{"report_id":"0190a000-0000-7000-8000-000000000004","store_id":"00000000-0000-7000-800c-00000000000b","occurred_at":"2026-11-23T04:30:00Z"}`, uitext.ZhTW, "你的檢舉需要補充內容", "目前的資料不足以判斷。如要補充，請對同一則訊息再送一次檢舉。", ""},
		{"store_report_insufficient", `{"report_id":"0190a000-0000-7000-8000-000000000004","store_id":"00000000-0000-7000-800c-00000000000b","occurred_at":"2026-11-23T04:30:00Z"}`, uitext.EN, "Your report needs more information", "There is not enough information to review your report yet. To add details, report the same message again.", ""},
		{"report_resolved", `{"report_id":"0190a000-0000-7000-8000-000000000004","buyer_id":"00000000-0000-7000-800b-00000000002a","outcome":"DUPLICATE","case_outcome":"ACTION_TAKEN","occurred_at":"2026-11-23T04:30:00Z"}`, uitext.ZhTW, "你的檢舉有結果了", "你的檢舉已處理完畢：這項檢舉與先前的檢舉重複，已併入處理。本案的處理結果：平台已依規定處理。", "/account/reports/0190a000-0000-7000-8000-000000000004"},
		{"report_resolved", `{"report_id":"0190a000-0000-7000-8000-000000000004","buyer_id":"00000000-0000-7000-800b-00000000002a","outcome":"ABUSIVE","case_outcome":"NO_VIOLATION","occurred_at":"2026-11-23T04:30:00Z"}`, uitext.EN, "Your report has an outcome", "Your report has been handled: this report does not meet the acceptance rules. Result of the case: after review, no violation was found.", "/en/account/reports/0190a000-0000-7000-8000-000000000004"},
	}
	for _, c := range cases {
		e, ok := Lookup(c.typ)
		if !ok {
			t.Fatalf("沒有型別 %s", c.typ)
		}
		got, err := e.Render(c.locale, []byte(c.params))
		if err != nil {
			t.Errorf("%s/%s：%v", c.typ, c.locale, err)
			continue
		}
		if got.Title != c.title || got.Body != c.body || got.DeepLink != c.link || got.Locale != c.locale || got.ImageKey != "" || got.AggregationKey != "" || len(got.ActorAccounts) != 0 {
			t.Errorf("%s/%s 的輸出\n got  %+v\n want %q %q %q", c.typ, c.locale, got, c.title, c.body, c.link)
		}
	}
}

func TestGoldenGovernanceIdempotencyKeys(t *testing.T) {
	const id = "0190a000-0000-7000-8000-000000000002"
	const sup = "0190a000-0000-7000-8000-000000000009"
	at := "2026-11-23T04:30:00Z"
	for _, c := range []struct{ typ, params, want string }{
		{"store_suspended", `{"store_id":"00000000-0000-7000-800c-00000000000b","measure_id":"0190a000-0000-7000-8000-000000000002","occurred_at":"` + at + `"}`, "store_suspended:0190a000-0000-7000-8000-000000000002"},
		{"store_content_taken_down", `{"store_id":"00000000-0000-7000-800c-00000000000b","measure_id":"` + id + `","item_count":1,"occurred_at":"` + at + `"}`, "store_content_taken_down:" + id},
		{"store_measure_issued", `{"store_id":"00000000-0000-7000-800c-00000000000b","measure_id":"` + id + `","kind":"WARNING","occurred_at":"` + at + `"}`, "store_measure_issued:" + id},
		{"store_measure_revised", `{"store_id":"00000000-0000-7000-800c-00000000000b","measure_id":"` + id + `","revision":3,"occurred_at":"` + at + `"}`, "store_measure_revised:" + id + "/3"},
		{"store_measure_ended", `{"store_id":"00000000-0000-7000-800c-00000000000b","measure_id":"` + id + `","occurred_at":"` + at + `"}`, "store_measure_ended:" + id},
		{"store_measure_revoked", `{"store_id":"00000000-0000-7000-800c-00000000000b","measure_id":"` + id + `","occurred_at":"` + at + `"}`, "store_measure_revoked:" + id},
		{"store_measure_request_decided", `{"store_id":"00000000-0000-7000-800c-00000000000b","measure_id":"` + sup + `","request_id":"` + id + `","request_kind":"APPEAL","outcome":"REJECTED","occurred_at":"` + at + `"}`, "store_measure_request_decided:" + id},
		{"kyc_approved", `{"store_id":"00000000-0000-7000-800c-00000000000b","application_id":"` + id + `","occurred_at":"` + at + `"}`, "kyc_approved:" + id},
		{"kyc_rejected", `{"store_id":"00000000-0000-7000-800c-00000000000b","application_id":"` + id + `","occurred_at":"` + at + `"}`, "kyc_rejected:" + id},
		{"store_case_inquiry", `{"store_id":"00000000-0000-7000-800c-00000000000b","inquiry_id":"` + id + `","kind":"RECORDS","due_at":"` + at + `","occurred_at":"` + at + `"}`, "store_case_inquiry:" + id},
		{"store_deletion_requested", `{"store_id":"00000000-0000-7000-800c-00000000000b","event_id":"` + id + `","occurred_at":"` + at + `"}`, "store_deletion_requested:" + id},
		{"store_closed", `{"account_id":"00000000-0000-7000-800a-000000000001","store_id":"00000000-0000-7000-800c-00000000000b","event_id":"` + id + `","occurred_at":"` + at + `"}`, "store_closed:" + id},
		{"store_resumed", `{"store_id":"00000000-0000-7000-800c-00000000000b","event_id":"` + id + `","occurred_at":"` + at + `"}`, "store_resumed:" + id},
		{"delegation_session_ended", `{"store_id":"00000000-0000-7000-800c-00000000000b","session_id":"0196a2b0-0000-7000-8000-000000000005","reason":"SELLER_REQUEST","end_kind":"ENDED","read_count":3,"change_count":2,"reveal_count":1,"occurred_at":"` + at + `"}`, "delegation_session_ended:0196a2b0-0000-7000-8000-000000000005"},
		{"buyer_deletion_requested", `{"buyer_id":"00000000-0000-7000-800b-00000000002a","event_id":"` + id + `","occurred_at":"` + at + `"}`, "buyer_deletion_requested:" + id},
		{"payout_account_activated", `{"store_id":"00000000-0000-7000-800c-00000000000b","occurred_at":"` + at + `"}`, "payout_account_activated:00000000-0000-7000-800c-00000000000b"},
		{"payout_account_deadline", `{"store_id":"00000000-0000-7000-800c-00000000000b","deadline":"2026-11-26T04:30:00Z","tier":"SEVEN_DAYS","occurred_at":"` + at + `"}`, "payout_account_deadline:00000000-0000-7000-800c-00000000000b/1795667400/SEVEN_DAYS"},
		{"payout_account_deadline", `{"store_id":"00000000-0000-7000-800c-00000000000b","deadline":"2026-11-26T04:30:00Z","tier":"ONE_DAY","occurred_at":"` + at + `"}`, "payout_account_deadline:00000000-0000-7000-800c-00000000000b/1795667400/ONE_DAY"},
		{"rfq_invited", `{"store_id":"00000000-0000-7000-800c-00000000000b","publication_id":"` + sup + `","invite_id":"` + id + `","occurred_at":"` + at + `"}`, "rfq_invited:" + id},
		{"content_hidden", `{"enforcement_id":"` + id + `","buyer_id":"00000000-0000-7000-800b-00000000002a","source":"SOCIAL","category":"SPAM","occurred_at":"` + at + `"}`, "content_hidden:" + id},
		{"content_hide_lifted", `{"enforcement_id":"` + id + `","buyer_id":"00000000-0000-7000-800b-00000000002a","source":"SOCIAL","occurred_at":"` + at + `"}`, "content_hide_lifted:" + id},
		{"report_received", `{"report_id":"` + id + `","buyer_id":"00000000-0000-7000-800b-00000000002a","occurred_at":"` + at + `"}`, "report_received:" + id},
		{"store_report_received", `{"report_id":"` + id + `","store_id":"00000000-0000-7000-800c-00000000000b","occurred_at":"` + at + `"}`, "store_report_received:" + id},
		{"report_insufficient", `{"report_id":"` + id + `","buyer_id":"00000000-0000-7000-800b-00000000002a","occurred_at":"` + at + `"}`, "report_insufficient:" + id},
		{"report_insufficient", `{"report_id":"` + id + `","submission_seq":2,"buyer_id":"00000000-0000-7000-800b-00000000002a","occurred_at":"` + at + `"}`, "report_insufficient:" + id + "/2"},
		{"store_report_insufficient", `{"report_id":"` + id + `","submission_seq":1,"store_id":"00000000-0000-7000-800c-00000000000b","occurred_at":"` + at + `"}`, "store_report_insufficient:" + id + "/1"},
		{"report_received", `{"report_id":"` + id + `","submission_seq":2,"buyer_id":"00000000-0000-7000-800b-00000000002a","occurred_at":"` + at + `"}`, "report_received:" + id + "/2"},
		{"moderation_case_closed_buyers", `{"case_id":"` + id + `","outcome":"VIOLATION","occurred_at":"` + at + `"}`, "moderation_case_closed_buyers:" + id},
		{"moderation_case_closed_stores", `{"case_id":"` + id + `","outcome":"VIOLATION","occurred_at":"` + at + `"}`, "moderation_case_closed_stores:" + id},
	} {
		e, ok := Lookup(c.typ)
		if !ok {
			t.Fatalf("沒有型別 %s", c.typ)
		}
		got, err := e.IdempotencyKey([]byte(c.params))
		if err != nil || got != c.want {
			t.Errorf("%s 的冪等鍵 = %q（%v），預期 %q", c.typ, got, err, c.want)
		}
	}
}

func TestGovernanceSpawnedKeysFollowTheParentAndTheTarget(t *testing.T) {
	parent := uuid.MustParse("0190a000-0000-7000-8000-000000000002").String()
	if got, want := SpawnedKey("report_resolved", "moderation_case_closed_buyers:"+parent, idfixture.Buyer(3).UUID()), "report_resolved:moderation_case_closed_buyers:"+parent+"/"+idfixture.Buyer(3).String(); got != want {
		t.Fatalf("子意圖的鍵 = %q，預期 %q", got, want)
	}
	for _, name := range []string{"report_resolved", "store_report_resolved"} {
		e, _ := Lookup(name)
		if !e.Spec().Spawned || e.Spec().Audience() != map[string]model.Audience{"report_resolved": model.AudienceBuyer, "store_report_resolved": model.AudienceStore}[name] {
			t.Errorf("%s 要是對應受眾的 Spawned 型別：%+v", name, e.Spec())
		}
	}
}
