package moderation

import (
	"context"
	"testing"
	"time"
	"uuid"

	commonpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/common/v1"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"

	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/moderation/v1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation"
	"github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

type fakeEnforcements struct {
	page      moderation.EnforcementPage
	gotBuyer  ids.BuyerID
	gotAfter  *moderation.EnforcementCursor
	gotSubmit moderation.SubmitEnforcementAppeal
}

func (f *fakeEnforcements) Enforcements(_ context.Context, buyerID ids.BuyerID, after *moderation.EnforcementCursor, _ int32) (moderation.EnforcementPage, error) {
	f.gotBuyer, f.gotAfter = buyerID, after
	return f.page, nil
}

func (f *fakeEnforcements) Enforcement(_ context.Context, buyerID ids.BuyerID, _ ids.MeasureID) (moderation.Enforcement, error) {
	f.gotBuyer = buyerID
	return f.page.Items[0], nil
}

func (f *fakeEnforcements) SubmitEnforcementAppeal(_ context.Context, in moderation.SubmitEnforcementAppeal) (moderation.Enforcement, error) {
	f.gotSubmit = in
	return f.page.Items[0], nil
}

type fakeSocialHidden struct{ rows []social.ContentPreview }

func (f fakeSocialHidden) ContentPreviews(context.Context, []uuid.UUID) ([]social.ContentPreview, error) {
	return f.rows, nil
}

func TestMyEnforcementsCarryTheHiddenContentAndItsReason(t *testing.T) {
	at := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	comment, post, violation := uuid.NewV7(), uuid.NewV7(), ids.New[ids.MeasureID](uuid.NewV7)
	f := &fakeEnforcements{page: moderation.EnforcementPage{
		Items: []moderation.Enforcement{{
			ID: violation, Kind: moderation.EnforcementHiddenContent, Category: "SPAM", CreatedAt: at, State: moderation.EnforcementActive,
			CanAppeal: true, AppealDeadline: at.Add(time.Hour), Statement: "廣告", Content: &contentkind.ContentRef{Kind: contentkind.Comment, ID: comment},
		}},
		Next: &moderation.EnforcementCursor{CreatedAt: at, ID: violation},
	}}
	hidden := fakeSocialHidden{rows: []social.ContentPreview{{Target: social.Target{Kind: social.TargetComment, ID: comment}, PostID: &post, Body: "原文"}}}
	e := newEnvIdentities(t, &fakeReports{}, &fakeStores{}, identities{enforcements: f, hidden: HiddenOwners{Social: hidden}})

	got, err := e.client.ListMyEnforcements(t.Context(), signedIn(&pb.ListMyEnforcementsRequest{}))
	if err != nil {
		t.Fatal(err)
	}
	row := got.Msg.GetEnforcements()[0]
	c := row.GetHiddenContent()
	if row.GetId() != violation.String() || row.GetStatement() != "廣告" || !row.GetCanAppeal() || row.GetKind() != pb.EnforcementKind_ENFORCEMENT_KIND_HIDDEN_CONTENT ||
		c.GetKind() != commonpb.SubjectKind_SUBJECT_KIND_COMMENT || c.GetContentId() != comment.String() || c.GetBody() != "原文" || c.GetPostId() != post.String() || c.StoreId != nil {
		t.Fatalf("被隱藏的留言：%v", row)
	}
	if _, err := e.client.ListMyEnforcements(t.Context(), signedIn(&pb.ListMyEnforcementsRequest{PageToken: got.Msg.GetNextPageToken()})); err != nil || f.gotAfter == nil || f.gotAfter.ID != violation {
		t.Fatalf("游標：%v %+v", err, f.gotAfter)
	}

	requestID := uuid.New()
	if _, err := e.client.SubmitEnforcementAppeal(t.Context(), signedIn(&pb.SubmitEnforcementAppealRequest{EnforcementId: violation.String(), Reason: "誤判", RequestId: requestID.String()})); err != nil {
		t.Fatal(err)
	}
	if in := f.gotSubmit; in.AccountID != idfixture.Account(7) || in.BuyerID != f.gotBuyer || in.EnforcementID != violation || in.Reason != "誤判" || in.RequestID != requestID {
		t.Fatalf("送給模組的申覆：%+v", in)
	}
}

func TestEnforcementEnumsMatchTheContract(t *testing.T) {
	if got := rpc.EnumMismatches[pb.EnforcementKind](moderation.EnforcementKindValues()); len(got) != 0 {
		t.Errorf("EnforcementKind：%v", got)
	}
	if got := rpc.EnumMismatches[pb.EnforcementState](moderation.EnforcementStateValues()); len(got) != 0 {
		t.Errorf("EnforcementState：%v", got)
	}
}
