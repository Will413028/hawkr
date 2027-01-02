//go:build integration

package media_test

import (
	"bytes"
	stdimage "image"
	"image/color"
	"image/jpeg"
	"image/png"
	"testing"

	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

func fingerprintPNG(t *testing.T) []byte {
	t.Helper()
	img := stdimage.NewNRGBA(stdimage.Rect(0, 0, 32, 32))
	for y := range 32 {
		for x := range 32 {
			img.SetNRGBA(x, y, color.NRGBA{R: uint8(x * 7), G: uint8(y * 7), B: uint8((x + y) * 3), A: 255})
		}
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func fingerprintJPEG(t *testing.T) []byte {
	t.Helper()
	img := stdimage.NewRGBA(stdimage.Rect(0, 0, 32, 32))
	for y := range 32 {
		for x := range 32 {
			img.SetRGBA(x, y, color.RGBA{R: uint8(x * 7), G: uint8(y * 7), B: uint8((x + y) * 3), A: 255})
		}
	}
	var b bytes.Buffer
	if err := jpeg.Encode(&b, img, &jpeg.Options{Quality: 90}); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestPutPublicStoresFingerprintAndCopyPublicPreservesIt(t *testing.T) {
	f := setup(t)
	res, err := f.m.PutPublic(t.Context(), owner, bytes.NewReader(fingerprintPNG(t)))
	if err != nil {
		t.Fatal(err)
	}
	source, err := confirmInTx(f, owner, res.Token)
	if err != nil {
		t.Fatal(err)
	}
	got, err := f.m.ImageFingerprints(t.Context(), f.d.Conn(t.Context()), []ids.AssetID{source.ID})
	if err != nil {
		t.Fatal(err)
	}
	sourceFingerprint, ok := got[source.ID]
	if !ok || sourceFingerprint.Quality < 0 || sourceFingerprint.Quality > 100 {
		t.Fatalf("PutPublic 指紋 = %+v，存在 = %v", sourceFingerprint, ok)
	}
	copyRes, err := f.m.CopyPublic(t.Context(), owner, source.ID)
	if err != nil {
		t.Fatal(err)
	}
	copyAsset, err := confirmInTx(f, owner, copyRes.Token)
	if err != nil {
		t.Fatal(err)
	}
	got, err = f.m.ImageFingerprints(t.Context(), f.d.Conn(t.Context()), []ids.AssetID{copyAsset.ID})
	if err != nil {
		t.Fatal(err)
	}
	if copyFingerprint, ok := got[copyAsset.ID]; !ok || copyFingerprint != sourceFingerprint {
		t.Fatalf("CopyPublic 指紋 = %+v，來源 = %+v，存在 = %v", copyFingerprint, sourceFingerprint, ok)
	}
}

func TestPublicProcessStoresFingerprint(t *testing.T) {
	f := setup(t)
	realModule(f)
	img := fingerprintJPEG(t)
	res := processReal(t, f, int64(len(img)), md5b64(img), img)
	asset, err := confirmInTx(f, owner, res.Token)
	if err != nil {
		t.Fatal(err)
	}
	got, err := f.m.ImageFingerprints(t.Context(), f.d.Conn(t.Context()), []ids.AssetID{asset.ID})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := got[asset.ID]; !ok {
		t.Fatal("PublicProcess 建立的公開資產沒有指紋")
	}
}
