package upload

import (
	"testing"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/media/internal/model"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

func TestCopyPublic_RejectsAnInvalidUploaderBeforeTouchingAnything(t *testing.T) {
	for _, id := range []ids.AccountID{ids.AccountID{}} {
		_, err := (&Service{}).CopyPublic(t.Context(), model.Uploader{AccountID: id}, ids.New[ids.AssetID](uuid.NewV7))
		if apperr.KindOf(err) != apperr.KindInvalidInput {
			t.Errorf("uploader %s：err = %v，預期 invalid_input", id, err)
		}
	}
}
