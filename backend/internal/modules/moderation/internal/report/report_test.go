package report

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/errsentence"
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

func input() model.SubmitInput {
	request := uuid.New()
	return model.SubmitInput{
		RequestID:       &request,
		ReporterBuyerID: idfixture.Buyer(1), Target: model.Target{Kind: model.TargetComment, ContentID: uuid.NewV7()}, Category: policy.Spam,
	}
}

func TestValidateAcceptsExactlyTheApplicableCategoriesOfTheTarget(t *testing.T) {
	for _, kind := range model.TargetKinds() {
		for _, c := range policy.Values() {
			in := input()
			in.Category = c
			in.Target = model.Target{Kind: kind, ContentID: uuid.NewV7()}
			switch kind {
			case model.TargetBuyer:
				in.Target = model.Target{Kind: kind, BuyerID: idfixture.Buyer(9)}
			case model.TargetStore:
				in.Target = model.Target{Kind: kind, StoreID: idfixture.Store(9)}
			case model.TargetPost, model.TargetComment, model.TargetForumEntry, model.TargetReview, model.TargetChatMessage, model.TargetReviewReply, model.TargetProduct:
			}
			if kind.OwnsStoreReportFields() {
				in.Description = "說明"
			}
			_, err := Validate(context.Background(), in)
			want := slices.Contains(policy.ReporterSelectableFor(contentkind.Kind(kind)), c)
			if (err == nil) != want {
				t.Errorf("%s %s：err = %v，預期可選 = %v", kind, c, err, want)
			}
		}
	}
	in := input()
	in.Category = ""
	if _, err := Validate(context.Background(), in); err == nil {
		t.Error("空的類別不能通過")
	}
}

func TestValidateRequiresARequestID(t *testing.T) {
	in := input()
	in.RequestID = nil
	_, err := Validate(context.Background(), in)
	var ae *apperr.Error
	if !errors.As(err, &ae) || ae.FieldViolations()[0].Field != "RequestID" {
		t.Fatalf("err = %v", err)
	}
}

func TestValidateCapsTheDescription(t *testing.T) {
	in := input()
	in.Description = strings.Repeat("字", model.MaxDescriptionRunes)
	if _, err := Validate(context.Background(), in); err != nil {
		t.Fatal(err)
	}
	in.Description += "字"
	if _, err := Validate(context.Background(), in); err == nil {
		t.Error("超過上限不能通過")
	}
}

func TestValidateReporterErrorPointsAtTheOffendingField(t *testing.T) {
	for name, tt := range map[string]struct {
		buyer, store int64
		want         []string
	}{
		"沒有檢舉人":   {idfixture.Buyer(0), idfixture.Store(0), []string{"ReporterBuyerID", "ReporterStoreID"}},
		"兩者都有":    {idfixture.Buyer(1), idfixture.Store(3), []string{"ReporterBuyerID", "ReporterStoreID"}},
		"負的買家檢舉人": {-1, idfixture.Store(0), []string{"ReporterBuyerID"}},
		"負的店家檢舉人": {idfixture.Buyer(0), -3, []string{"ReporterStoreID"}},
	} {
		in := input()
		in.ReporterBuyerID, in.ReporterStoreID = tt.buyer, tt.store
		_, err := Validate(context.Background(), in)
		var ae *apperr.Error
		if !errors.As(err, &ae) {
			t.Fatalf("%s：%v", name, err)
		}
		var got []string
		for _, v := range ae.FieldViolations() {
			got = append(got, v.Field)
		}
		if !slices.Equal(got, tt.want) {
			t.Errorf("%s：欄位 %v，要 %v", name, got, tt.want)
		}
	}
}

func TestValidateRejectsMalformedInput(t *testing.T) {
	for name, mutate := range map[string]func(*model.SubmitInput){
		"沒有檢舉人":   func(in *model.SubmitInput) { in.ReporterBuyerID = idfixture.Buyer(0) },
		"負的檢舉人":   func(in *model.SubmitInput) { in.ReporterBuyerID = -1 },
		"買家與店家同時": func(in *model.SubmitInput) { in.ReporterStoreID = idfixture.Store(3) },
		"店家檢舉評價": func(in *model.SubmitInput) {
			in.ReporterBuyerID, in.ReporterStoreID, in.Target.Kind = idfixture.Buyer(0), idfixture.Store(3), model.TargetReview
		},
		"店家檢舉社群留言": func(in *model.SubmitInput) {
			in.ReporterBuyerID, in.ReporterStoreID = idfixture.Buyer(0), idfixture.Store(3)
		},
		"店家檢舉評價回覆": func(in *model.SubmitInput) {
			in.ReporterBuyerID, in.ReporterStoreID, in.Target.Kind = idfixture.Buyer(0), idfixture.Store(3), model.TargetReviewReply
		},
		"負的店家檢舉人": func(in *model.SubmitInput) { in.ReporterBuyerID, in.ReporterStoreID = idfixture.Buyer(0), -3 },
		"對象形狀錯":   func(in *model.SubmitInput) { in.Target.BuyerID = idfixture.Buyer(5) },
		"說明太長":    func(in *model.SubmitInput) { in.Description = strings.Repeat("字", model.MaxDescriptionRunes+1) },
		"沒有對象種類":  func(in *model.SubmitInput) { in.Target.Kind = "" },
	} {
		in := input()
		mutate(&in)
		if _, err := Validate(context.Background(), in); apperr.KindOf(err) != apperr.KindInvalidInput {
			t.Errorf("%s：%v", name, err)
		}
	}
}

func TestValidateTrimsAndBoundsTheDescriptionByRunes(t *testing.T) {
	in := input()
	in.Description = "　 內容 \t"
	out, err := Validate(context.Background(), in)
	if err != nil || out.Description != "內容" {
		t.Fatalf("去頭尾空白：%q, %v", out.Description, err)
	}
	in.Description = strings.Repeat("字", model.MaxDescriptionRunes)
	if _, err := Validate(context.Background(), in); err != nil {
		t.Fatalf("剛好上限要通過（以字數計，不是 bytes）：%v", err)
	}
}

func TestValidateAcceptsAStoreReporterOnlyOnChatMessages(t *testing.T) {
	in := input()
	in.ReporterBuyerID, in.ReporterStoreID, in.Target.Kind = idfixture.Buyer(0), idfixture.Store(3), model.TargetChatMessage
	if _, err := Validate(context.Background(), in); err != nil {
		t.Fatalf("店家檢舉聊天訊息：%v", err)
	}
}

func TestReportImageUnavailableMapsToContentNotFound(t *testing.T) {
	for _, tt := range []struct {
		name     string
		mapError func(error) error
		imageErr error
	}{
		{name: "social", mapError: func(err error) error { return reportEvidenceError(context.Background(), err) }, imageErr: &social.EvidenceImageUnavailableError{ContentID: uuid.NewV7()}},
		{name: "buyer avatar", mapError: func(err error) error { return buyerEvidenceError(context.Background(), err) }, imageErr: &buyer.EvidenceImageUnavailableError{Err: apperr.DeveloperOnly(apperr.KindNotFound, "avatar unavailable")}},
	} {
		err := tt.mapError(tt.imageErr)
		if apperr.KindOf(err) != apperr.KindNotFound || !strings.Contains(errsentence.Of(err), "找不到要檢舉的內容") {
			t.Fatalf("%s image unavailability must use ReportContentNotFound: %v", tt.name, err)
		}
	}
}

func TestClosedBuyerMapsToReportBuyerNotFound(t *testing.T) {
	err := buyerEvidenceError(context.Background(), apperr.DeveloperOnly(apperr.KindNotFound, "closed"))
	if apperr.KindOf(err) != apperr.KindNotFound || !strings.Contains(errsentence.Of(err), "找不到要檢舉的買家") {
		t.Fatalf("closed target buyer must use ReportBuyerNotFound: %v", err)
	}
}

func TestRawNoRowsDoesNotBecomeAReportNotFound(t *testing.T) {
	if got := reportEvidenceError(context.Background(), pgx.ErrNoRows); !errors.Is(got, pgx.ErrNoRows) {
		t.Fatalf("owner errors must be typed before moderation maps them: %v", got)
	}
	if got := buyerEvidenceError(context.Background(), pgx.ErrNoRows); !errors.Is(got, pgx.ErrNoRows) {
		t.Fatalf("buyer evidence errors must be typed before moderation maps them: %v", got)
	}
}

func TestValidateTakesAnOrderNumberOnlyForProductsAndStores(t *testing.T) {
	in := input()
	in.OrderNo = "O1"
	_, err := Validate(context.Background(), in)
	var ae *apperr.Error
	if !errors.As(err, &ae) || ae.FieldViolations()[0].Field != "OrderNo" {
		t.Fatalf("err = %v", err)
	}
	in.Target, in.Description = model.Target{Kind: model.TargetStore, StoreID: idfixture.Store(9)}, "說明"
	if _, err := Validate(context.Background(), in); err != nil {
		t.Fatal(err)
	}
	in.OrderNo = strings.Repeat("1", model.MaxOrderNoRunes+1)
	if _, err := Validate(context.Background(), in); err == nil {
		t.Error("訂單編號超過上限不能通過")
	}
}

func TestValidateLimitsAttachmentsPerSubmission(t *testing.T) {
	in := input()
	in.EvidenceTokens = []string{"a", "b", "c", "d", "e"}
	if _, err := Validate(context.Background(), in); err != nil {
		t.Fatal(err)
	}
	in.EvidenceTokens = append(in.EvidenceTokens, "f")
	if _, err := Validate(context.Background(), in); err == nil {
		t.Error("一次超過 5 個附件不能通過")
	}
}
