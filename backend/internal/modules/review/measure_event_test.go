package review

import (
	"context"
	"testing"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
)

func TestMeasureCreatedRejectsNilEvidenceSnapshots(t *testing.T) {
	if err := (&Module{}).OnMeasureCreated(context.Background(), seller.MeasureCreated{
		Kind:     seller.MeasureContentTakedown,
		Contents: []contentkind.ContentRef{{Kind: contentkind.ReviewReply, ID: uuid.NewV7()}},
	}); err == nil {
		t.Fatal("nil EvidenceSnapshots must return an error")
	}
}
