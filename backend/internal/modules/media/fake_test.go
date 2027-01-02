package media_test

import (
	"testing"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/media/mediatest"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/pdq"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

func TestFakeImageFingerprintsCopiesSourceFingerprint(t *testing.T) {
	fake := mediatest.NewFake()
	source := ids.New[ids.AssetID](uuid.New)
	var hash pdq.Hash
	hash[0] = 37
	want := media.ImageFingerprint{Hash: hash, Quality: 82}
	fake.Fingerprints[source] = want
	copyResult, err := fake.CopyPublic(t.Context(), media.Uploader{AccountID: idfixture.Account(1)}, source)
	if err != nil {
		t.Fatal(err)
	}
	got, err := fake.ImageFingerprints(t.Context(), nil, []ids.AssetID{mediatest.AssetFor(copyResult.Token)})
	if err != nil {
		t.Fatal(err)
	}
	if got[mediatest.AssetFor(copyResult.Token)] != want {
		t.Fatalf("複製後指紋 = %+v，預期 %+v", got, want)
	}
}
