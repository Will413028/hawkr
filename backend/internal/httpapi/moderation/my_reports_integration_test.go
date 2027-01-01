//go:build integration

package moderation_test

import (
	"uuid"

	"slices"
	"testing"
	"time"

	"connectrpc.com/connect"

	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/moderation/v1"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
)

func TestListMyReportsPagesOnlyTheCallersReports(t *testing.T) {
	s := startAdminStack(t)
	ctx := t.Context()
	profile, err := s.buyers.Profile(ctx, s.customerAccount)
	if err != nil {
		t.Fatal(err)
	}
	me, other := profile.BuyerID, s.newBuyer(t)

	base := time.Now().UTC().Truncate(time.Microsecond).Add(-time.Hour)
	var want []string
	report := func(reporter, target ids.BuyerID) string {
		r, err := s.moderation.SubmitReport(ctx, moderation.SubmitInput{RequestID: new(uuid.New()), ReporterBuyerID: reporter, Target: moderation.Target{Kind: moderation.TargetBuyer, BuyerID: target}, Category: policy.Spam})
		if err != nil {
			t.Fatal(err)
		}
		return r.Report.ID.String()
	}
	for i := range 8 {
		*s.now = base.Add(-time.Duration(i+1) * time.Minute)
		want = append(want, report(me, s.newBuyer(t)))
	}
	report(other, me)

	for _, size := range []int32{1, 3, 5, 8, 20} {
		var got []string
		token := ""
		for range 20 {
			resp, err := s.app.ListMyReports(ctx, connect.NewRequest(&pb.ListMyReportsRequest{PageSize: size, PageToken: token}))
			if err != nil {
				t.Fatal(err)
			}
			for _, it := range resp.Msg.GetReports() {
				got = append(got, it.GetId())
			}
			if token = resp.Msg.GetNextPageToken(); token == "" {
				break
			}
		}
		if !slices.Equal(got, want) {
			t.Fatalf("size=%d：%v，預期 %v（新到舊、不重複、不遺漏、只有自己的）", size, got, want)
		}
	}
}
