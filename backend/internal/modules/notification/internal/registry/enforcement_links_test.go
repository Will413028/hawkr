package registry

import (
	"slices"
	"strings"
	"testing"

	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

func TestEveryNotificationIsClassifiedAndEnforcementOnesLinkToTheirDetail(t *testing.T) {
	enforcement := ids.MustParse[ids.MeasureID]("0190a000-0000-7000-8000-0000000000e1")
	other := ids.MustParse[ids.MeasureRequestID]("0190a000-0000-7000-8000-0000000000e2")
	deadline := exampleAt.AddDate(0, 0, 184)
	enforcementNotices := map[string]any{
		"buyer_measure_issued":       BuyerMeasureIssuedParams{AccountID: idfixture.Account(42), MeasureID: enforcement, Kind: BuyerMeasureWarning, Category: policy.Spam, OccurredAt: exampleAt},
		"buyer_measure_revised":      BuyerMeasureRevisedParams{AccountID: idfixture.Account(42), MeasureID: enforcement, Kind: BuyerMeasureRestriction, Revision: 2, OccurredAt: exampleAt},
		"buyer_measure_ended":        BuyerMeasureEndedParams{AccountID: idfixture.Account(42), MeasureID: enforcement, Kind: BuyerMeasureRestriction, Cause: BuyerMeasureEndExpired, OccurredAt: exampleAt},
		"enforcement_appeal_decided": EnforcementAppealDecidedParams{AccountID: idfixture.Account(42), RequestID: other, EnforcementID: enforcement, Outcome: EnforcementAppealAccepted, OccurredAt: exampleAt},
		"content_hidden":             ContentHiddenParams{EnforcementID: enforcement, BuyerID: idfixture.Buyer(42), Source: ContentSourceSocial, Category: policy.Spam, AppealDeadline: deadline, OccurredAt: exampleAt},
		"content_hide_lifted":        ContentHideLiftedParams{EnforcementID: enforcement, BuyerID: idfixture.Buyer(42), Source: ContentSourceSocial, OccurredAt: exampleAt},
	}
	rest := []string{
		"moderation_case_closed_buyers", "moderation_case_closed_stores",
		"announcement", "comment_created", "comment_replied_buyer", "comment_replied_store", "comment_liked_buyer", "comment_liked_store",
		"post_liked", "store_followed", "review_created", "post_published", "post_published_item", "chat_message_buyer",
		"chat_message_store", "product_restocked", "voucher_expiring", "order_paid_buyer", "order_payment_timeout_buyer", "order_store_suspended_buyer",
		"order_store_closed_buyer", "order_handling_overdue_buyer", "order_shipped_buyer", "order_new_seller", "order_cancelled_by_buyer_seller", "order_cancelled_by_seller_buyer",
		"order_cancelled_by_delegate_seller", "order_handling_due_soon_seller", "order_handling_overdue_seller", "transfer_succeeded_seller", "return_requested_seller", "not_received_reported_seller",
		"after_sale_withdrawn_seller", "return_shipped_seller", "return_auto_approved_seller", "return_auto_refunded_seller", "return_lapsed_seller", "not_received_auto_approved_seller",
		"return_approved_buyer", "return_rejected_buyer", "return_refunded_buyer", "return_lapsed_buyer", "return_confirmation_delayed_buyer", "not_received_approved_buyer",
		"not_received_rejected_buyer", "seller_refund_buyer", "order_refunded_by_delegate_seller", "store_suspended", "store_content_taken_down",
		"store_measure_issued", "store_measure_revised", "store_measure_ended", "store_measure_revoked", "store_measure_request_decided", "kyc_approved",
		"kyc_rejected", "store_case_inquiry", "store_deletion_requested", "store_closed", "store_resumed", "buyer_deletion_requested",
		"payout_account_activated", "payout_account_deadline", "rfq_invited", "report_received", "store_report_received", "report_resolved",
		"store_report_resolved", "report_insufficient", "store_report_insufficient", "delegation_session_ended",
	}
	for _, e := range All() {
		name := e.Spec().Name
		params, linked := enforcementNotices[name]
		if !linked {
			if !slices.Contains(rest, name) {
				t.Errorf("通知 %s 沒有分類：處分通知要列在 enforcementNotices，其他列在 rest", name)
			}
			continue
		}
		for l, prefix := range map[uitext.Locale]string{uitext.ZhTW: "", uitext.EN: "/en"} {
			got, err := e.Render(l, mustJSON(t, params))
			if err != nil {
				t.Errorf("%s/%s：%v", name, l, err)
				continue
			}
			if want := prefix + "/account/enforcements/" + enforcement.String(); got.DeepLink != want {
				t.Errorf("%s/%s 的連結 %q，預期 %q", name, l, got.DeepLink, want)
			}
		}
	}
	for name := range enforcementNotices {
		if _, ok := Lookup(name); !ok {
			t.Errorf("處分通知 %s 不在清單", name)
		}
	}
	for _, name := range rest {
		if _, ok := Lookup(name); !ok {
			t.Errorf("%s 不在清單", name)
		}
	}
}

func TestMeasureNoticesStateTheAppealDeadlineOnlyWhenOneIsGiven(t *testing.T) {
	deadline := exampleAt.AddDate(0, 0, 184)
	for name, params := range map[string][2]any{
		"buyer_measure_issued": {
			BuyerMeasureIssuedParams{MeasureID: exampleBuyerMeasureID, Kind: BuyerMeasureWarning, Category: policy.Spam, OccurredAt: exampleAt, AppealDeadline: &deadline},
			BuyerMeasureIssuedParams{MeasureID: exampleBuyerMeasureID, Kind: BuyerMeasureWarning, Category: policy.Spam, OccurredAt: exampleAt},
		},
		"buyer_measure_revised": {
			BuyerMeasureRevisedParams{MeasureID: exampleBuyerMeasureID, Kind: BuyerMeasureRestriction, OccurredAt: exampleAt, AppealDeadline: &deadline},
			BuyerMeasureRevisedParams{MeasureID: exampleBuyerMeasureID, Kind: BuyerMeasureRestriction, OccurredAt: exampleAt},
		},
		"buyer_measure_ended": {
			BuyerMeasureEndedParams{MeasureID: exampleBuyerMeasureID, Kind: BuyerMeasureRestriction, Cause: BuyerMeasureEndExpired, OccurredAt: exampleAt, AppealDeadline: &deadline},
			BuyerMeasureEndedParams{MeasureID: exampleBuyerMeasureID, Kind: BuyerMeasureRestriction, Cause: BuyerMeasureEndExpired, OccurredAt: exampleAt},
		},
	} {
		stated := "可在 " + uitext.FormatDateTime(uitext.ZhTW, deadline) + " 前提出一次申覆"
		for i, want := range []bool{true, false} {
			got, err := entryOf(t, name).Render(uitext.ZhTW, mustJSON(t, params[i]))
			if err != nil {
				t.Fatalf("%s：%v", name, err)
			}
			if strings.Contains(got.Body, stated) != want {
				t.Errorf("%s 第 %d 組的內文 %q", name, i, got.Body)
			}
		}
	}
}
