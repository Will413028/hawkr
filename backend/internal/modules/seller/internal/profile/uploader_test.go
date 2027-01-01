package profile

import (
	"testing"

	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/model"
	"github.com/Will413028/hawkr/backend/internal/platform/delegatedactor"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

func TestStorefrontImagesAreConfirmedUnderWhoeverUploadedThem(t *testing.T) {
	in := model.UpdateProfileInput{StoreID: idfixture.Store(5), UploaderID: idfixture.Account(7)}
	if got := uploaderFor(in, nil); got != (media.Uploader{AccountID: idfixture.Account(7)}) {
		t.Fatalf("owner uploader = %+v", got)
	}
	if got := uploaderFor(in, &delegatedactor.Actor{AdminID: idfixture.Admin(31), StoreID: idfixture.Store(5)}); got != (media.Uploader{AdminID: idfixture.Admin(31), Store: idfixture.Store(5)}) {
		t.Fatalf("delegate uploader = %+v", got)
	}
}
