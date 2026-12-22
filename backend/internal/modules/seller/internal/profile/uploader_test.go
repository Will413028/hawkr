package profile

import (
	"testing"

	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/model"
	"github.com/Will413028/hawkr/backend/internal/platform/delegatedactor"
)

func TestStorefrontImagesAreConfirmedUnderWhoeverUploadedThem(t *testing.T) {
	in := model.UpdateProfileInput{StoreID: 5, UploaderID: 7}
	if got := uploaderFor(in, nil); got != (media.Uploader{ID: 7}) {
		t.Fatalf("owner uploader = %+v", got)
	}
	if got := uploaderFor(in, &delegatedactor.Actor{AdminID: 31, StoreID: 5}); got != (media.Uploader{ID: 31, Admin: true, Store: 5}) {
		t.Fatalf("delegate uploader = %+v", got)
	}
}
