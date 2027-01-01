package report

import (
	"testing"

	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/model"
	"github.com/Will413028/hawkr/backend/internal/platform/goldentest"
)

func TestReportRequestHashGolden(t *testing.T) {
	got := map[string]any{}
	for _, kind := range []model.TargetKind{model.TargetBuyer, model.TargetStore, model.TargetPost} {
		var in model.SubmitInput
		goldentest.Fill(t, &in)
		in.Target.Kind = kind
		got[string(kind)] = goldentest.Hex(requestHash(in))
		got["zero "+string(kind)] = goldentest.Hex(requestHash(model.SubmitInput{Target: model.Target{Kind: kind}}))
	}
	goldentest.Check(t, "request_hash.golden.json", got)
}
