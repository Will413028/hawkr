package moderation

import (
	"context"
	"math"
	"slices"
	"time"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/types/known/timestamppb"

	adminpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/moderation/v1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/internal/evidencepb"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

func correctionInput(field string, msg *adminpb.LiftCorrection) (moderation.CorrectionInput, error) {
	out := moderation.CorrectionInput{Reason: rpc.EnumFromProto[moderation.CorrectionReason](msg.GetReason())}
	for i, value := range msg.GetSeenSampleIds() {
		id, err := rpc.ParseEntityUUID[ids.BankEntryID](apperr.IndexedField(field+".seen_sample_ids", i), value)
		if err != nil {
			return out, err
		}
		out.SeenSampleIDs = append(out.SeenSampleIDs, id)
	}
	return out, nil
}

func (h *Admin) ListSameImageSamples(ctx context.Context, req *connect.Request[adminpb.ListSameImageSamplesRequest]) (*connect.Response[adminpb.ListSameImageSamplesResponse], error) {
	var subject moderation.SameImageSubject
	var err error
	switch value := req.Msg.GetSubject().(type) {
	case *adminpb.ListSameImageSamplesRequest_MeasureId:
		subject.MeasureID, err = rpc.ParseEntityUUID[ids.MeasureID]("measure_id", value.MeasureId)
	case *adminpb.ListSameImageSamplesRequest_MatchReviewId:
		subject.ReviewID, err = rpc.ParseEntityUUID[ids.MatchReviewID]("match_review_id", value.MatchReviewId)
	}
	if err != nil {
		return nil, err
	}
	samples, err := h.sanctions.SameImageSamples(ctx, subject)
	if err != nil {
		return nil, err
	}
	out := &adminpb.ListSameImageSamplesResponse{}
	for _, sample := range samples {
		item := &adminpb.SameImageSample{
			Id: sample.SampleID.String(), SourceMeasureId: sample.SourceMeasureID.String(),
			StoreId: sample.StoreID.String(), StoreName: sample.StoreName,
			SourceMeasureNeedsReview: sample.SourceNeedsManualReview,
		}
		if !sample.SecureAssetID.IsZero() {
			item.Image = evidencepb.Image(sample.Snapshot.SnapshotID, sample.OriginalAssetID, sample.SecureAssetID, "", true)
		}
		out.Samples = append(out.Samples, item)
	}
	return connect.NewResponse(out), nil
}

func clampCount(n int64) int32 {
	return int32(max(0, min(n, math.MaxInt32))) //nolint:gosec
}

func correctionPB(c moderation.SampleCorrection) *adminpb.SampleCorrection {
	out := &adminpb.SampleCorrection{
		Id: c.ID.String(), Entry: rpc.EnumToProto[adminpb.CorrectionEntry](c.Entry), Reason: rpc.EnumToProto[adminpb.LiftReason](c.Reason),
		DisabledSampleCount: clampCount(int64(len(c.DisabledSampleIDs))), CreatedByAdminId: c.AdminID.String(), CreateTime: timestamppb.New(c.CreatedAt),
		CanReactivate: c.CanReactivate(), ReactivatableSampleCount: clampCount(int64(c.ReactivatableSamples)),
	}
	if c.ReactivatedAt != nil {
		out.ReactivateTime = timestamppb.New(*c.ReactivatedAt)
	}
	if c.ReactivatedByAdminID != nil {
		out.ReactivatedByAdminId = c.ReactivatedByAdminID.String()
	}
	return out
}

func (h *Admin) ReactivateSamples(ctx context.Context, req *connect.Request[adminpb.ReactivateSamplesRequest]) (*connect.Response[adminpb.ReactivateSamplesResponse], error) {
	adminID, err := rpc.RequireAdmin(ctx)
	if err != nil {
		return nil, err
	}
	id, err := rpc.ParseEntityUUID[ids.MatchCorrectionID]("correction_id", req.Msg.GetCorrectionId())
	if err != nil {
		return nil, err
	}
	correction, err := h.sanctions.ReactivateSamples(ctx, moderation.ReactivateSamplesInput{Action: req.Spec().Procedure, CorrectionID: id, AdminID: adminID})
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&adminpb.ReactivateSamplesResponse{SampleCorrection: correctionPB(correction)}), nil
}

func (h *Admin) GetSampleCorrectionStats(ctx context.Context, req *connect.Request[adminpb.GetSampleCorrectionStatsRequest]) (*connect.Response[adminpb.GetSampleCorrectionStatsResponse], error) {
	var from, to time.Time
	if req.Msg.GetStartTime() != nil {
		from = req.Msg.GetStartTime().AsTime()
	}
	if req.Msg.GetEndTime() != nil {
		to = req.Msg.GetEndTime().AsTime()
	}
	stats, err := h.sanctions.CorrectionStats(ctx, from, to)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&adminpb.GetSampleCorrectionStatsResponse{
		LiftedContentMatchCount: clampCount(stats.LiftedMeasures), WrongSampleCount: clampCount(stats.WrongSample),
		ImageChoiceCount: clampCount(stats.ImageChoices), NoViolatingImageCount: clampCount(stats.WithoutViolatingImages),
	}), nil
}

func (h *Admin) markCaseSnapshots(ctx context.Context, d moderation.CaseDetail, snapshots []*adminpb.ReportedContentSnapshot) error {
	content := contentkind.ContentRef{Kind: contentkind.Kind(d.Case.Target.Kind), ID: d.Case.Target.ContentID}
	for _, ref := range d.Snapshots {
		for _, snapshot := range snapshots {
			if snapshot.GetId() != ref.SnapshotID.String() {
				continue
			}
			var images []*adminpb.EvidenceImage
			if post := snapshot.GetSocial(); post != nil {
				images = post.GetImages()
			}
			if product := snapshot.GetProduct(); product != nil {
				images = slices.Concat(product.GetGallery(), product.GetDescriptionImages())
			}
			evidence := contentkind.EvidenceSnapshotRef{OwnerKind: contentkind.EvidenceOwnerKind(ref.OwnerKind), SnapshotID: ref.SnapshotID}
			if err := h.markSnapshotCleared(ctx, evidence, content, d.Case.SubjectStoreID, images); err != nil {
				return err
			}
		}
	}
	return nil
}

func markCleared(images []*adminpb.EvidenceImage, cleared map[ids.AssetID]time.Time) {
	for _, image := range images {
		id, err := ids.Parse[ids.AssetID](image.GetOriginalAssetId())
		if at, ok := cleared[id]; err == nil && ok {
			image.PreviousClearanceTime = timestamppb.New(at)
		}
	}
}

func (h *Admin) markSnapshotCleared(ctx context.Context, snapshot contentkind.EvidenceSnapshotRef, content contentkind.ContentRef, storeID ids.StoreID, images []*adminpb.EvidenceImage) error {
	if (content.Kind != contentkind.Product && content.Kind != contentkind.Post) || storeID.IsZero() || len(images) == 0 {
		return nil
	}
	cleared, err := h.sanctions.ClearedSnapshotImages(ctx, snapshot, content, storeID)
	if err != nil {
		return err
	}
	markCleared(images, cleared)
	return nil
}
