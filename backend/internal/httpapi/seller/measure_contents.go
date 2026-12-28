package seller

import (
	"context"

	modsharedpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/moderation/v1alpha1"

	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/seller/v1alpha1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/internal/measurepb"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

func sellerMeasures(ctx context.Context, src measurepb.ContentSource, ms []moderation.Measure) ([]*pb.Measure, error) {
	l := uitext.LocaleFrom(ctx)
	out := make([]*pb.Measure, len(ms))
	for i, m := range ms {
		out[i] = toMeasure(l, m)
	}
	if err := measurepb.ApplyEvidence(ctx, src, ms, func(i int) []*modsharedpb.ContentRef { return out[i].Contents }, nil); err != nil {
		return nil, err
	}
	return out, nil
}

func sellerMeasure(ctx context.Context, src measurepb.ContentSource, m moderation.Measure) (*pb.Measure, error) {
	out, err := sellerMeasures(ctx, src, []moderation.Measure{m})
	if err != nil {
		return nil, err
	}
	return out[0], nil
}
