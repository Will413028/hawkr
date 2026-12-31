package refusal_test

import (
	"maps"
	"slices"
	"testing"

	"github.com/Will413028/hawkr/backend/internal/httpapi"
)

var coveredFields = []string{
	"/hawkr.assistant.v1alpha1.AssistantAppService/SendAssistantMessage session_id",
	"/hawkr.assistant.v1alpha1.AssistantAppService/WatchAssistantTurn turn_id",
	"/hawkr.buyer.v1alpha1.BuyerAppService/BlockAuthor message_id",
	"/hawkr.buyer.v1alpha1.BuyerAppService/DeleteAddress id",
	"/hawkr.buyer.v1alpha1.BuyerAppService/GetAddress id",
	"/hawkr.buyer.v1alpha1.BuyerAppService/ListSpendingRecords store_id",
	"/hawkr.buyer.v1alpha1.BuyerAppService/UnblockBuyer buyer_id",
	"/hawkr.buyer.v1alpha1.BuyerAppService/UpdateAddress address.id",
	"/hawkr.buyer.v1alpha1.BuyerAppService/UpdateProfile profile.avatar_staged_token",
	"/hawkr.identity.v1alpha1.IdentityAppService/LinkIdentity id_token",
	"/hawkr.identity.v1alpha1.IdentityAppService/RevokeSession session_id",
	"/hawkr.identity.v1alpha1.IdentityPublicService/ExchangeIdToken id_token",
	"/hawkr.payment.v1alpha1.PaymentAppService/CreatePayment order_nos",
	"/hawkr.payment.v1alpha1.PaymentAppService/GetPayment order_no",
	"/hawkr.procurement.v1alpha1.BuyerProcurementAppService/AcceptSellerQuote request_id",
	"/hawkr.procurement.v1alpha1.BuyerProcurementAppService/AcceptSellerQuote seller_response_id",
	"/hawkr.procurement.v1alpha1.BuyerProcurementAppService/CancelRun run_id",
	"/hawkr.procurement.v1alpha1.BuyerProcurementAppService/DeleteConversation conversation_id",
	"/hawkr.procurement.v1alpha1.BuyerProcurementAppService/DeleteShortlistEntry request_id",
	"/hawkr.procurement.v1alpha1.BuyerProcurementAppService/DeleteShortlistEntry seller_response_id",
	"/hawkr.procurement.v1alpha1.BuyerProcurementAppService/ExecuteRfqPublication approval_id",
	"/hawkr.procurement.v1alpha1.BuyerProcurementAppService/ExecuteRfqPublication expected_revision_id",
	"/hawkr.procurement.v1alpha1.BuyerProcurementAppService/ExecuteRfqPublication request_id",
	"/hawkr.procurement.v1alpha1.BuyerProcurementAppService/GetCandidateSearch request_id",
	"/hawkr.procurement.v1alpha1.BuyerProcurementAppService/GetCandidateSearch run_id",
	"/hawkr.procurement.v1alpha1.BuyerProcurementAppService/GetConversationMessages conversation_id",
	"/hawkr.procurement.v1alpha1.BuyerProcurementAppService/GetRuntimeSnapshot conversation_id",
	"/hawkr.procurement.v1alpha1.BuyerProcurementAppService/GetSnapshot request_id",
	"/hawkr.procurement.v1alpha1.BuyerProcurementAppService/ListSellerResponses publication_id",
	"/hawkr.procurement.v1alpha1.BuyerProcurementAppService/ListSellerResponses request_id",
	"/hawkr.procurement.v1alpha1.BuyerProcurementAppService/PreviewQuoteCheckout request_id",
	"/hawkr.procurement.v1alpha1.BuyerProcurementAppService/PreviewQuoteCheckout seller_response_id",
	"/hawkr.procurement.v1alpha1.BuyerProcurementAppService/PreviewRfqPrice expected_revision_id",
	"/hawkr.procurement.v1alpha1.BuyerProcurementAppService/PreviewRfqPrice request_id",
	"/hawkr.procurement.v1alpha1.BuyerProcurementAppService/PreviewRfqPublication candidate_set_id",
	"/hawkr.procurement.v1alpha1.BuyerProcurementAppService/PreviewRfqPublication expected_revision_id",
	"/hawkr.procurement.v1alpha1.BuyerProcurementAppService/PreviewRfqPublication request_id",
	"/hawkr.procurement.v1alpha1.BuyerProcurementAppService/PreviewRfqPublication selected_candidate_ids",
	"/hawkr.procurement.v1alpha1.BuyerProcurementAppService/PutShortlistEntry request_id",
	"/hawkr.procurement.v1alpha1.BuyerProcurementAppService/PutShortlistEntry seller_response_id",
	"/hawkr.procurement.v1alpha1.BuyerProcurementAppService/RenameConversation conversation_id",
	"/hawkr.procurement.v1alpha1.BuyerProcurementAppService/ResumeRun clarification.option_id",
	"/hawkr.procurement.v1alpha1.BuyerProcurementAppService/ResumeRun interrupt_id",
	"/hawkr.procurement.v1alpha1.BuyerProcurementAppService/Rewind expected_revision_id",
	"/hawkr.procurement.v1alpha1.BuyerProcurementAppService/Rewind request_id",
	"/hawkr.procurement.v1alpha1.BuyerProcurementAppService/StartCandidateSearch request_id",
	"/hawkr.procurement.v1alpha1.BuyerProcurementAppService/SubmitAnswer expected_revision_id",
	"/hawkr.procurement.v1alpha1.BuyerProcurementAppService/SubmitAnswer reference_images.images.reference_image_id",
	"/hawkr.procurement.v1alpha1.BuyerProcurementAppService/SubmitAnswer reference_images.images.staged_token",
	"/hawkr.procurement.v1alpha1.BuyerProcurementAppService/SubmitAnswer request_id",
	"/hawkr.procurement.v1alpha1.BuyerProcurementAppService/SubmitTurn request_id",
	"/hawkr.procurement.v1alpha1.BuyerProcurementAppService/ToggleSelection candidate_id",
	"/hawkr.procurement.v1alpha1.BuyerProcurementAppService/ToggleSelection candidate_set_id",
	"/hawkr.procurement.v1alpha1.BuyerProcurementAppService/ToggleSelection request_id",
	"/hawkr.procurement.v1alpha1.BuyerProcurementAppService/WatchRun run_id",
}

func init() { coveredFields = append(coveredFields, coveredFieldsB...) }

var pendingFields = []string{
	"/hawkr.chat.v1alpha1.ChatAppService/GetPresence conversation_ids",
	"/hawkr.chat.v1alpha1.ChatAppService/GetStoreConversationByBuyer buyer_id",
	"/hawkr.chat.v1alpha1.ChatAppService/GetStorePresence conversation_ids",
	"/hawkr.chat.v1alpha1.ChatAppService/ListMessages conversation_id",
	"/hawkr.chat.v1alpha1.ChatAppService/MarkConversationRead conversation_id",
	"/hawkr.chat.v1alpha1.ChatAppService/SendMessage content.image_staged_token",
	"/hawkr.chat.v1alpha1.ChatAppService/SendMessage conversation_id",
	"/hawkr.chat.v1alpha1.ChatAppService/SendMessageToBuyer content.image_staged_token",
	"/hawkr.chat.v1alpha1.ChatAppService/SendMessageToStore content.image_staged_token",
	"/hawkr.chat.v1alpha1.ChatAppService/StreamEvents cursors",
	"/hawkr.chat.v1alpha1.ChatAppService/StreamStoreEvents cursors",
	"/hawkr.moderation.v1alpha1.ModerationAppService/AddReportSupplement evidence_staged_tokens",
	"/hawkr.moderation.v1alpha1.ModerationAppService/AddReportSupplement report_id",
	"/hawkr.moderation.v1alpha1.ModerationAppService/GetMyEnforcement enforcement_id",
	"/hawkr.moderation.v1alpha1.ModerationAppService/GetMyReport report_id",
	"/hawkr.moderation.v1alpha1.ModerationAppService/SubmitEnforcementAppeal enforcement_id",
	"/hawkr.moderation.v1alpha1.ModerationAppService/SubmitReport evidence_staged_tokens",
	"/hawkr.moderation.v1alpha1.ModerationAppService/SubmitReport order_no",
	"/hawkr.moderation.v1alpha1.ModerationAppService/SubmitReport target.id#SUBJECT_KIND_CHAT_MESSAGE",
	"/hawkr.notification.v1alpha1.NotificationAppService/BatchDeleteInboxItems ids",
	"/hawkr.notification.v1alpha1.NotificationAppService/DeleteDeviceToken token",
	"/hawkr.notification.v1alpha1.NotificationAppService/MarkInboxItemRead id",
	"/hawkr.ordering.v1alpha1.OrderingAppService/ApproveNotReceivedReport report_id",
	"/hawkr.ordering.v1alpha1.OrderingAppService/ApproveReturnRequest return_label.staged_token",
	"/hawkr.ordering.v1alpha1.OrderingAppService/ApproveReturnRequest return_request_id",
	"/hawkr.ordering.v1alpha1.OrderingAppService/CancelOrder order_no",
	"/hawkr.ordering.v1alpha1.OrderingAppService/CancelSellerOrder order_no",
	"/hawkr.ordering.v1alpha1.OrderingAppService/ConfirmCheckout voucher_id",
	"/hawkr.ordering.v1alpha1.OrderingAppService/ConfirmReceipt order_no",
	"/hawkr.ordering.v1alpha1.OrderingAppService/ConfirmReturnReceipt evidence_staged_tokens",
	"/hawkr.ordering.v1alpha1.OrderingAppService/ConfirmReturnReceipt return_request_id",
	"/hawkr.ordering.v1alpha1.OrderingAppService/CreateReturnRequest evidence_staged_tokens",
	"/hawkr.ordering.v1alpha1.OrderingAppService/CreateReturnRequest order_no",
	"/hawkr.ordering.v1alpha1.OrderingAppService/ExtendReturnConfirmation return_request_id",
	"/hawkr.ordering.v1alpha1.OrderingAppService/GetAfterSale after_sale_id",
	"/hawkr.ordering.v1alpha1.OrderingAppService/GetOrder order_no",
	"/hawkr.ordering.v1alpha1.OrderingAppService/GetSellerAfterSale after_sale_id",
	"/hawkr.ordering.v1alpha1.OrderingAppService/GetSellerOrder order_no",
	"/hawkr.ordering.v1alpha1.OrderingAppService/ListSellerOrders buyer_id",
	"/hawkr.ordering.v1alpha1.OrderingAppService/PreviewCheckout voucher_id",
	"/hawkr.ordering.v1alpha1.OrderingAppService/RefundReturnWithoutShipping return_request_id",
	"/hawkr.ordering.v1alpha1.OrderingAppService/RefundSellerOrder order_no",
	"/hawkr.ordering.v1alpha1.OrderingAppService/RejectNotReceivedReport report_id",
	"/hawkr.ordering.v1alpha1.OrderingAppService/RejectReturnRequest return_request_id",
	"/hawkr.ordering.v1alpha1.OrderingAppService/ReportNotReceived order_no",
	"/hawkr.ordering.v1alpha1.OrderingAppService/RevealRecipientContact order_no",
	"/hawkr.ordering.v1alpha1.OrderingAppService/ShipOrder order_no",
	"/hawkr.ordering.v1alpha1.OrderingAppService/ShipReturn return_request_id",
	"/hawkr.ordering.v1alpha1.OrderingAppService/WithdrawAfterSale after_sale_id",
	"/hawkr.review.v1alpha1.ReviewAppService/CreateReview image_staged_tokens",
	"/hawkr.review.v1alpha1.ReviewAppService/CreateReview order_item_id",
	"/hawkr.review.v1alpha1.ReviewAppService/CreateReview order_no",
	"/hawkr.review.v1alpha1.ReviewAppService/ListMyReviews order_item_id",
	"/hawkr.review.v1alpha1.ReviewAppService/ReplyReview review_id",
	"/hawkr.social.v1alpha1.SocialAppService/CancelPostSchedule post_id",
	"/hawkr.social.v1alpha1.SocialAppService/CreatePost image_staged_token",
	"/hawkr.social.v1alpha1.SocialAppService/CreatePost product_id",
	"/hawkr.social.v1alpha1.SocialAppService/DeleteComment comment_id",
	"/hawkr.social.v1alpha1.SocialAppService/DeleteForumEntry entry_id",
	"/hawkr.social.v1alpha1.SocialAppService/DeletePost post_id",
	"/hawkr.social.v1alpha1.SocialAppService/GetMyPost post_id",
	"/hawkr.social.v1alpha1.SocialAppService/ListStoreComments post_id",
	"/hawkr.social.v1alpha1.SocialAppService/PublishPost post_id",
	"/hawkr.social.v1alpha1.SocialAppService/SchedulePost post_id",
	"/hawkr.social.v1alpha1.SocialAppService/UnpublishPost post_id",
	"/hawkr.social.v1alpha1.SocialAppService/UpdateComment comment.id",
	"/hawkr.social.v1alpha1.SocialAppService/UpdateForumEntry entry.id",
	"/hawkr.social.v1alpha1.SocialAppService/UpdatePost post.id",
	"/hawkr.social.v1alpha1.SocialAppService/UpdatePost post.image_staged_token",
	"/hawkr.social.v1alpha1.SocialAppService/UpdatePost post.product_id",
	"GET /api/files/app/after_sale_evidence/{evidence} evidence",
}

func declaredFields() map[string]string {
	out := map[string]string{}
	for _, f := range httpapi.RefusalFields() {
		out[f.Procedure+" "+f.Field] = f.Refusal
	}
	return out
}

func rosterProblems(declared map[string]string, covered, pending []string) []string {
	var problems []string
	listed := map[string]bool{}
	for _, key := range slices.Concat(covered, pending) {
		switch {
		case listed[key]:
			problems = append(problems, "名單重複列了 "+key)
		case declared[key] == "":
			problems = append(problems, "名單列了宣告表沒有要求拒絕案例的 "+key)
		}
		listed[key] = true
	}
	for _, key := range slices.Sorted(maps.Keys(declared)) {
		if !listed[key] {
			problems = append(problems, "沒有拒絕案例也不在待補清單："+key)
		}
	}
	return problems
}

func TestEveryOwnedFieldHasARefusalCaseOrIsPending(t *testing.T) {
	for _, problem := range rosterProblems(declaredFields(), coveredFields, pendingFields) {
		t.Error(problem)
	}
}

func TestRosterProblemsReportsBothDirections(t *testing.T) {
	declared := map[string]string{"/a id": httpapi.RefusedNotFound, "/b id": httpapi.RefusedNotFound}
	for name, c := range map[string]struct {
		covered, pending []string
		want             int
	}{
		"齊全":        {covered: []string{"/a id"}, pending: []string{"/b id"}},
		"少一案":       {covered: []string{"/a id"}, want: 1},
		"多一案":       {covered: []string{"/a id", "/c id"}, pending: []string{"/b id"}, want: 1},
		"有案例又列在待補":  {covered: []string{"/a id", "/b id"}, pending: []string{"/b id"}, want: 1},
		"待補的項目不在表裡": {covered: []string{"/a id", "/b id"}, pending: []string{"/c id"}, want: 1},
	} {
		t.Run(name, func(t *testing.T) {
			if got := rosterProblems(declared, c.covered, c.pending); len(got) != c.want {
				t.Fatalf("problems = %q，要 %d 個", got, c.want)
			}
		})
	}
}
