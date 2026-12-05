package image_test

import (
	"bytes"
	"compress/zlib"
	"context"
	"encoding/binary"
	"errors"
	"hash/crc32"
	stdimage "image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"strings"
	"testing"

	"github.com/cshum/vipsgen/vips"

	"github.com/Will413028/hawkr/backend/internal/modules/media/internal/image"
	"github.com/Will413028/hawkr/backend/internal/platform/contentmatch/pdq"
)

const gpsMarker = "GPS-25.0330N-121.5654E-SERIAL-A1B2C3"

var testLimits = image.Limits{FramePixels: 1_000_000, AnimatedPixels: 1_500_000, MaxDimension: 65500}

func sanitize(d []byte) (image.Result, error) {
	return image.Sanitize(context.Background(), d, testLimits)
}

func solid(w, h int, c color.NRGBA) *stdimage.NRGBA {
	img := stdimage.NewNRGBA(stdimage.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.SetNRGBA(x, y, c)
		}
	}
	return img
}

func pngBytes(t *testing.T, img stdimage.Image) []byte {
	t.Helper()
	var b bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.BestSpeed}
	if err := enc.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func exifWithGPS(orientation uint16) []byte {
	marker := append([]byte(gpsMarker), 0)
	var tiff bytes.Buffer
	tiff.Write([]byte{'I', 'I', 42, 0, 8, 0, 0, 0})
	le := binary.LittleEndian
	entry := func(tag, typ uint16, count, value uint32) {
		var e [12]byte
		le.PutUint16(e[0:], tag)
		le.PutUint16(e[2:], typ)
		le.PutUint32(e[4:], count)
		le.PutUint32(e[8:], value)
		tiff.Write(e[:])
	}
	tiff.Write([]byte{2, 0})
	entry(0x0112, 3, 1, uint32(orientation))
	entry(0x8825, 4, 1, 38)
	tiff.Write([]byte{0, 0, 0, 0})
	tiff.Write([]byte{1, 0})
	entry(0x0001, 2, uint32(len(marker)), 56)
	tiff.Write([]byte{0, 0, 0, 0})
	tiff.Write(marker)
	return append([]byte("Exif\x00\x00"), tiff.Bytes()...)
}

func withAPP1(jpg, payload []byte) []byte {
	seg := []byte{0xFF, 0xE1, byte((len(payload) + 2) >> 8), byte(len(payload) + 2)}
	out := append([]byte{}, jpg[:2]...)
	out = append(out, seg...)
	out = append(out, payload...)
	return append(out, jpg[2:]...)
}

func load(t *testing.T, b []byte, f image.Format) *vips.Image {
	t.Helper()
	var img *vips.Image
	var err error
	switch f {
	case image.JPEG:
		img, err = vips.NewJpegloadBuffer(b, nil)
	case image.PNG:
		img, err = vips.NewPngloadBuffer(b, nil)
	case image.WebP:
		img, err = vips.NewWebploadBuffer(b, &vips.WebploadBufferOptions{N: -1})
	case image.GIF:
		img, err = vips.NewGifloadBuffer(b, &vips.GifloadBufferOptions{N: -1})
	}
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(img.Close)
	return img
}

func wantNoMetadata(t *testing.T, img *vips.Image, raw []byte) {
	t.Helper()
	if img.HasICCProfile() {
		t.Error("輸出仍有 ICC 描述檔")
	}
	for _, f := range img.GetFields() {
		l := strings.ToLower(f)
		for _, bad := range []string{"exif", "xmp", "icc", "iptc", "orientation", "gps", "comment"} {
			if strings.Contains(l, bad) {
				t.Errorf("輸出仍有 metadata 欄位 %q", f)
			}
		}
	}
	if bytes.Contains(raw, []byte(gpsMarker)) || bytes.Contains(raw, []byte("Exif\x00\x00")) || bytes.Contains(raw, []byte("XMP Data")) {
		t.Error("輸出位元組仍含 GPS 或 EXIF")
	}
}

func p3JPEG(t *testing.T, c color.NRGBA) []byte {
	t.Helper()
	img, err := vips.NewPngloadBuffer(pngBytes(t, solid(40, 20, c)), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer img.Close()
	if err := img.IccTransform("p3", nil); err != nil {
		t.Fatal(err)
	}
	out, err := img.JpegsaveBuffer(&vips.JpegsaveBufferOptions{Q: 100, Keep: vips.KeepIcc})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestSanitizeStripsAllMetadataAndAppliesOrientation(t *testing.T) {
	src := withAPP1(p3JPEG(t, color.NRGBA{200, 60, 60, 255}), exifWithGPS(6))
	if !bytes.Contains(src, []byte(gpsMarker)) {
		t.Fatal("fixture 必須含 GPS 字串")
	}
	srcImg := load(t, src, image.JPEG)
	if !srcImg.HasICCProfile() || srcImg.Orientation() != 6 {
		t.Fatalf("fixture 要有 ICC 與方向 6：icc=%v orientation=%d", srcImg.HasICCProfile(), srcImg.Orientation())
	}
	res, err := sanitize(src)
	if err != nil {
		t.Fatal(err)
	}
	if res.Format != image.JPEG {
		t.Fatalf("format = %s，預期 jpeg", res.Format)
	}
	out := load(t, res.Data, image.JPEG)
	wantNoMetadata(t, out, res.Data)
	if out.Width() != 20 || out.Height() != 40 {
		t.Fatalf("尺寸 %dx%d，預期方向 6 旋正後的 20x40", out.Width(), out.Height())
	}
}

func TestSanitizeConvertsWideGamutToSRGB(t *testing.T) {
	want := color.NRGBA{200, 60, 60, 255}
	src := p3JPEG(t, want)
	rawP3, err := jpeg.Decode(bytes.NewReader(src))
	if err != nil {
		t.Fatal(err)
	}
	r, g, b, _ := rawP3.At(5, 5).RGBA()
	if near(uint8(r>>8), want.R) && near(uint8(g>>8), want.G) && near(uint8(b>>8), want.B) {
		t.Fatal("fixture 的像素值不該已經等於 sRGB 值，否則測不出轉換")
	}
	res, err := sanitize(src)
	if err != nil {
		t.Fatal(err)
	}
	got, err := jpeg.Decode(bytes.NewReader(res.Data))
	if err != nil {
		t.Fatal(err)
	}
	r, g, b, _ = got.At(5, 5).RGBA()
	if !near(uint8(r>>8), want.R) || !near(uint8(g>>8), want.G) || !near(uint8(b>>8), want.B) {
		t.Fatalf("輸出像素 (%d,%d,%d)，預期接近 sRGB (%d,%d,%d)", r>>8, g>>8, b>>8, want.R, want.G, want.B)
	}
	if load(t, res.Data, image.JPEG).HasICCProfile() {
		t.Fatal("輸出不該帶描述檔")
	}
}

func near(a, b uint8) bool {
	d := int(a) - int(b)
	return d >= -6 && d <= 6
}

func TestSanitizePNGWithAlphaStaysPNG(t *testing.T) {
	src := pngBytes(t, solid(8, 8, color.NRGBA{10, 200, 30, 128}))
	res, err := sanitize(src)
	if err != nil {
		t.Fatal(err)
	}
	if res.Format != image.PNG {
		t.Fatalf("format = %s，預期 png", res.Format)
	}
	if !load(t, res.Data, image.PNG).HasAlpha() {
		t.Fatal("輸出丟了透明通道")
	}
}

func TestFakeImageIsRejected(t *testing.T) {
	for name, d := range map[string][]byte{
		"text":  []byte("<html>not an image</html>"),
		"empty": nil,
		"heic":  append([]byte{0, 0, 0, 0x18}, []byte("ftypheic\x00\x00\x00\x00mif1heic")...),
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := sanitize(d); !errors.Is(err, image.ErrUnrecognized) {
				t.Fatalf("err = %v，預期 ErrUnrecognized", err)
			}
		})
	}
}

func TestMalformedImageIsRejected(t *testing.T) {
	for name, d := range map[string][]byte{
		"jpeg": append([]byte{0xFF, 0xD8, 0xFF, 0xE0}, bytes.Repeat([]byte{7}, 64)...),
		"gif":  []byte("GIF89a\x01\x00"),
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := sanitize(d); !errors.Is(err, image.ErrMalformed) {
				t.Fatalf("err = %v，預期 ErrMalformed", err)
			}
		})
	}
}

func hugeHeaderPNG(w, h uint32) []byte {
	chunk := func(typ string, data []byte) []byte {
		var b bytes.Buffer
		_ = binary.Write(&b, binary.BigEndian, uint32(len(data)))
		b.WriteString(typ)
		b.Write(data)
		_ = binary.Write(&b, binary.BigEndian, crc32.ChecksumIEEE(append([]byte(typ), data...)))
		return b.Bytes()
	}
	ihdr := make([]byte, 13)
	binary.BigEndian.PutUint32(ihdr[0:], w)
	binary.BigEndian.PutUint32(ihdr[4:], h)
	ihdr[8], ihdr[9] = 8, 0
	out := []byte{0x89, 'P', 'N', 'G', 0x0D, 0x0A, 0x1A, 0x0A}
	out = append(out, chunk("IHDR", ihdr)...)
	out = append(out, chunk("IDAT", []byte{0x78, 0x9c, 0x03, 0x00, 0x00, 0x00, 0x00, 0x01})...)
	return append(out, chunk("IEND", nil)...)
}

func TestPixelCapIsRejectedFromTheHeader(t *testing.T) {
	_, err := sanitize(hugeHeaderPNG(1001, 1000))
	if !errors.Is(err, image.ErrTooLarge) {
		t.Fatalf("err = %v，預期 ErrTooLarge", err)
	}
}

func TestPixelCapAllowsTheLimitItself(t *testing.T) {
	_, err := sanitize(hugeHeaderPNG(1000, 1000))
	if errors.Is(err, image.ErrTooLarge) {
		t.Fatalf("剛好等於上限不該被擋：%v", err)
	}
}

func gifFrames(t *testing.T, w, h, n int) []byte {
	t.Helper()
	pal := color.Palette{color.Black, color.White, color.RGBA{255, 0, 0, 255}, color.RGBA{0, 0, 255, 255}}
	g := &gif.GIF{}
	for i := range n {
		f := stdimage.NewPaletted(stdimage.Rect(0, 0, w, h), pal)
		for y := range h {
			for x := range w {
				f.SetColorIndex(x, y, uint8((i+x/2)%len(pal)))
			}
		}
		g.Image = append(g.Image, f)
		g.Delay = append(g.Delay, 5)
	}
	var b bytes.Buffer
	if err := gif.EncodeAll(&b, g); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestAnimatedGIFKeepsFrameCount(t *testing.T) {
	res, err := sanitize(gifFrames(t, 16, 16, 4))
	if err != nil {
		t.Fatal(err)
	}
	if res.Format != image.GIF {
		t.Fatalf("format = %s，預期 gif", res.Format)
	}
	if got := load(t, res.Data, image.GIF).Pages(); got != 4 {
		t.Fatalf("影格數 = %d，預期 4", got)
	}
}

func TestSanitizeReturnsPDQFromWhiteFlattenedPixels(t *testing.T) {
	const size = 32
	transparent := stdimage.NewNRGBA(stdimage.Rect(0, 0, size, size))
	flattened := make([]byte, size*size*3)
	for y := range size {
		for x := range size {
			i := (y*size + x) * 3
			if x < size/2 {
				transparent.SetNRGBA(x, y, color.NRGBA{A: 255})
				continue
			}
			transparent.SetNRGBA(x, y, color.NRGBA{R: 255, A: 0})
			flattened[i] = 255
			flattened[i+1] = 255
			flattened[i+2] = 255
		}
	}
	wantHash, wantQuality, err := pdq.HashRGB(flattened, size, size, size*3)
	if err != nil {
		t.Fatal(err)
	}
	if wantHash == (pdq.Hash{}) || wantQuality == 0 {
		t.Fatalf("測試圖的 PDQ = %v/%d，預期非零", wantHash, wantQuality)
	}
	got, err := sanitize(pngBytes(t, transparent))
	if err != nil {
		t.Fatal(err)
	}
	if got.PDQHash == nil || got.PDQQuality == nil {
		t.Fatalf("指紋 = %v、品質 = %v，預期都有值", got.PDQHash, got.PDQQuality)
	}
	if *got.PDQHash != wantHash || *got.PDQQuality != wantQuality {
		t.Fatalf("透明白底指紋 = %v/%d，預期 = %v/%d", *got.PDQHash, *got.PDQQuality, wantHash, wantQuality)
	}
}

func TestSanitizeDownsamplesFingerprintTo512PixelLongEdge(t *testing.T) {
	const width, height = 1024, 768
	source := stdimage.NewRGBA(stdimage.Rect(0, 0, width, height))
	for y := range height {
		for x := range width {
			source.SetRGBA(x, y, color.RGBA{R: uint8((x*13 + y*7) % 256), G: uint8((x*3 + y*19) % 256), B: uint8((x*11 + y*5) % 256), A: 255})
		}
	}
	var encoded bytes.Buffer
	if err := jpeg.Encode(&encoded, source, &jpeg.Options{Quality: 100}); err != nil {
		t.Fatal(err)
	}
	reference, err := vips.NewJpegloadBuffer(encoded.Bytes(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer reference.Close()
	if err := reference.Colourspace(vips.InterpretationSrgb, nil); err != nil {
		t.Fatal(err)
	}
	if err := reference.Resize(0.5, nil); err != nil {
		t.Fatal(err)
	}
	wantPixels, err := reference.WriteToMemory()
	if err != nil {
		t.Fatal(err)
	}
	wantHash, wantQuality, err := pdq.HashRGB(wantPixels, 512, 384, 512*3)
	if err != nil {
		t.Fatal(err)
	}
	got, err := sanitize(encoded.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if got.PDQHash == nil || got.PDQQuality == nil || *got.PDQHash != wantHash || *got.PDQQuality != wantQuality {
		t.Fatalf("降採樣指紋 = %v/%v，預期 = %v/%d", got.PDQHash, got.PDQQuality, wantHash, wantQuality)
	}
}

func TestAnimatedPDQUsesTheFirstFrame(t *testing.T) {
	animated, err := sanitize(gifFrames(t, 32, 32, 4))
	if err != nil {
		t.Fatal(err)
	}
	first, err := sanitize(gifFrames(t, 32, 32, 1))
	if err != nil {
		t.Fatal(err)
	}
	if animated.PDQHash == nil || first.PDQHash == nil || *animated.PDQHash != *first.PDQHash {
		t.Fatalf("動圖指紋 = %v，第一格指紋 = %v", animated.PDQHash, first.PDQHash)
	}
}

func TestSanitizeLeavesPDQNullForImagesSmallerThanFivePixels(t *testing.T) {
	res, err := sanitize(pngBytes(t, solid(4, 4, color.NRGBA{R: 255, A: 255})))
	if err != nil {
		t.Fatal(err)
	}
	if res.PDQHash != nil || res.PDQQuality != nil {
		t.Fatalf("小圖指紋 = %v，品質 = %v，預期都為空", res.PDQHash, res.PDQQuality)
	}
}

func TestAnimatedWebPKeepsFrameCount(t *testing.T) {
	g := load(t, gifFrames(t, 16, 16, 3), image.GIF)
	src, err := g.WebpsaveBuffer(&vips.WebpsaveBufferOptions{Q: 90})
	if err != nil {
		t.Fatal(err)
	}
	if got := load(t, src, image.WebP).Pages(); got != 3 {
		t.Fatalf("fixture 影格數 = %d，預期 3", got)
	}
	res, err := sanitize(src)
	if err != nil {
		t.Fatal(err)
	}
	if res.Format != image.WebP {
		t.Fatalf("format = %s，預期 webp", res.Format)
	}
	if got := load(t, res.Data, image.WebP).Pages(); got != 3 {
		t.Fatalf("影格數 = %d，預期 3", got)
	}
}

func TestAnimatedFramePixelCapIsRejected(t *testing.T) {
	const w, h, n = 1000, 1000, 2
	if int64(w*h) > testLimits.FramePixels || int64(w*h)*n <= testLimits.AnimatedPixels {
		t.Fatal("fixture 與上限不符")
	}
	if _, err := sanitize(gifFrames(t, w, h, n)); !errors.Is(err, image.ErrTooLarge) {
		t.Fatalf("err = %v，預期 ErrTooLarge", err)
	}
}

func TestStaticOpaqueGIFBecomesJPEG(t *testing.T) {
	res, err := sanitize(gifFrames(t, 8, 8, 1))
	if err != nil {
		t.Fatal(err)
	}
	if res.Format != image.JPEG {
		t.Fatalf("format = %s，預期 jpeg（單格、無透明的 GIF 依靜態不透明處理）", res.Format)
	}
}

func TestContentTypes(t *testing.T) {
	for f, want := range map[image.Format]string{image.JPEG: "image/jpeg", image.PNG: "image/png", image.WebP: "image/webp", image.GIF: "image/gif"} {
		if f.ContentType() != want {
			t.Errorf("%s -> %q", f, f.ContentType())
		}
	}
}

func isPermanentImageErr(err error) bool {
	return errors.Is(err, image.ErrUnrecognized) || errors.Is(err, image.ErrMalformed) || errors.Is(err, image.ErrTooLarge) || errors.Is(err, image.ErrProcessing)
}

func TestNonInputFailuresAreNotInputErrors(t *testing.T) {
	src := pngBytes(t, solid(8, 8, color.NRGBA{10, 200, 30, 255}))
	boom := errors.New("boom")
	for _, stage := range []string{image.StageAutorot, image.StageColour, image.StageAlpha, image.StageFlatten, image.StageEncode} {
		t.Run(stage, func(t *testing.T) {
			in := src
			if stage == image.StageFlatten {
				in = opaqueRGBAPNG(t, 8, 8)
			}
			_, err := image.SanitizeFailing(context.Background(), in, testLimits, stage, boom)
			if err == nil || !errors.Is(err, boom) {
				t.Fatalf("err = %v，預期包著注入的錯誤", err)
			}
			if isPermanentImageErr(err) {
				t.Fatalf("%s 階段的失敗被分類成輸入錯誤（永久失敗）：%v", stage, err)
			}
		})
	}
}

func TestAnimatedEncodeFailureIsNotAnInputError(t *testing.T) {
	boom := errors.New("boom")
	_, err := image.SanitizeFailing(context.Background(), gifFrames(t, 16, 16, 3), testLimits, image.StageEncode, boom)
	if !errors.Is(err, boom) || isPermanentImageErr(err) {
		t.Fatalf("err = %v，預期一般錯誤", err)
	}
}

func TestTruncatedPixelDataIsMalformed(t *testing.T) {
	src := pngBytes(t, solid(64, 64, color.NRGBA{1, 2, 3, 255}))
	_, err := sanitize(src[:len(src)-40])
	if !errors.Is(err, image.ErrMalformed) {
		t.Fatalf("err = %v，預期 ErrMalformed", err)
	}
}

func TestCancelledContextReturnsContextErrorBeforeWork(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := image.Sanitize(ctx, pngBytes(t, solid(8, 8, color.NRGBA{1, 2, 3, 255})), testLimits)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v，預期 context.Canceled", err)
	}
	if isPermanentImageErr(err) {
		t.Fatalf("取消被分類成永久失敗：%v", err)
	}
}

func TestOpaqueAlphaChannelBecomesJPEG(t *testing.T) {
	res, err := sanitize(opaqueRGBAPNG(t, 8, 8))
	if err != nil {
		t.Fatal(err)
	}
	if res.Format != image.JPEG {
		t.Fatalf("format = %s，預期 jpeg（有 alpha 通道但全部不透明）", res.Format)
	}
	if load(t, res.Data, image.JPEG).HasAlpha() {
		t.Fatal("輸出仍有 alpha 通道")
	}
}

func TestPartlyTransparentPNGStaysPNG(t *testing.T) {
	img := solid(8, 8, color.NRGBA{10, 200, 30, 255})
	img.SetNRGBA(3, 3, color.NRGBA{10, 200, 30, 0})
	res, err := sanitize(pngBytes(t, img))
	if err != nil {
		t.Fatal(err)
	}
	if res.Format != image.PNG {
		t.Fatalf("format = %s，預期 png（有一個透明像素）", res.Format)
	}
}

func pngChunk(typ string, data []byte) []byte {
	var b bytes.Buffer
	_ = binary.Write(&b, binary.BigEndian, uint32(len(data)))
	b.WriteString(typ)
	b.Write(data)
	_ = binary.Write(&b, binary.BigEndian, crc32.ChecksumIEEE(append([]byte(typ), data...)))
	return b.Bytes()
}

func insertPNGChunks(src []byte, chunks ...[]byte) []byte {
	const ihdrEnd = 8 + 12 + 13
	out := append([]byte{}, src[:ihdrEnd]...)
	for _, c := range chunks {
		out = append(out, c...)
	}
	return append(out, src[ihdrEnd:]...)
}

func TestAPNGIsRejectedAsUnrecognized(t *testing.T) {
	src := pngBytes(t, solid(8, 8, color.NRGBA{1, 2, 3, 255}))
	actl := pngChunk("acTL", []byte{0, 0, 0, 2, 0, 0, 0, 0})
	_, err := sanitize(insertPNGChunks(src, actl))
	if !errors.Is(err, image.ErrUnrecognized) {
		t.Fatalf("err = %v，預期 ErrUnrecognized", err)
	}
	if _, err := sanitize(src); err != nil {
		t.Fatalf("一般 PNG 不該被擋：%v", err)
	}
}

func TestTransparentPNGOutputCarriesNoMetadata(t *testing.T) {
	img := solid(8, 8, color.NRGBA{10, 200, 30, 128})
	exif := exifWithGPS(1)[6:]
	xmp := append([]byte("XML:com.adobe.xmp\x00\x00\x00\x00\x00"), []byte("<x:xmpmeta>"+gpsMarker+"</x:xmpmeta>")...)
	src := insertPNGChunks(pngBytes(t, img), pngChunk("eXIf", exif), pngChunk("iTXt", xmp))
	if !bytes.Contains(src, []byte(gpsMarker)) {
		t.Fatal("fixture 沒有 GPS 標記")
	}
	res, err := sanitize(src)
	if err != nil {
		t.Fatal(err)
	}
	if res.Format != image.PNG {
		t.Fatalf("format = %s，預期 png", res.Format)
	}
	wantNoMetadata(t, load(t, res.Data, image.PNG), res.Data)
}

func withGIFExtensions(t *testing.T, g []byte) []byte {
	t.Helper()
	p := 13
	if g[10]&0x80 != 0 {
		p += 3 << ((g[10] & 7) + 1)
	}
	comment := append([]byte{0x21, 0xFE, byte(len(gpsMarker))}, []byte(gpsMarker)...)
	comment = append(comment, 0)
	xmp := append([]byte{0x21, 0xFF, 11}, []byte("XMP DataXMP")...)
	xmp = append(xmp, byte(len(gpsMarker)))
	xmp = append(xmp, []byte(gpsMarker)...)
	xmp = append(xmp, 0)
	out := append([]byte{}, g[:p]...)
	out = append(out, comment...)
	out = append(out, xmp...)
	return append(out, g[p:]...)
}

func TestAnimatedGIFOutputCarriesNoMetadata(t *testing.T) {
	src := withGIFExtensions(t, gifFrames(t, 16, 16, 3))
	res, err := sanitize(src)
	if err != nil {
		t.Fatal(err)
	}
	if res.Format != image.GIF || load(t, res.Data, image.GIF).Pages() != 3 {
		t.Fatalf("格式或影格數不對：%s", res.Format)
	}
	wantNoMetadata(t, load(t, res.Data, image.GIF), res.Data)
}

func withWebPMetadata(t *testing.T, w []byte) []byte {
	t.Helper()
	if string(w[12:16]) != "VP8X" {
		t.Fatal("fixture 不是 VP8X")
	}
	chunk := func(typ string, data []byte) []byte {
		out := append([]byte(typ), 0, 0, 0, 0)
		binary.LittleEndian.PutUint32(out[4:], uint32(len(data)))
		out = append(out, data...)
		if len(data)%2 == 1 {
			out = append(out, 0)
		}
		return out
	}
	out := append([]byte{}, w...)
	out[20] |= 0x08 | 0x04
	out = append(out, chunk("EXIF", exifWithGPS(1)[6:])...)
	out = append(out, chunk("XMP ", []byte("<x:xmpmeta>"+gpsMarker+"</x:xmpmeta>"))...)
	binary.LittleEndian.PutUint32(out[4:], uint32(len(out)-8))
	return out
}

func TestAnimatedWebPOutputCarriesNoMetadata(t *testing.T) {
	g := load(t, gifFrames(t, 16, 16, 3), image.GIF)
	plain, err := g.WebpsaveBuffer(&vips.WebpsaveBufferOptions{Q: 90})
	if err != nil {
		t.Fatal(err)
	}
	src := withWebPMetadata(t, plain)
	if !bytes.Contains(src, []byte(gpsMarker)) {
		t.Fatal("fixture 沒有 GPS 標記")
	}
	res, err := sanitize(src)
	if err != nil {
		t.Fatal(err)
	}
	if res.Format != image.WebP || load(t, res.Data, image.WebP).Pages() != 3 {
		t.Fatalf("格式或影格數不對：%s", res.Format)
	}
	wantNoMetadata(t, load(t, res.Data, image.WebP), res.Data)
}

// libvips 能解碼、但不在允許清單內的格式必須在辨認階段就被拒絕：回 ErrUnrecognized，且不是解碼失敗的 ErrMalformed。
func TestDecodableButDisallowedFormatIsUnrecognized(t *testing.T) {
	src := load(t, pngBytes(t, solid(8, 8, color.NRGBA{1, 2, 3, 255})), image.PNG)
	tiff, err := src.TiffsaveBuffer(nil)
	if err != nil {
		t.Fatal(err)
	}
	if back, err := vips.NewTiffloadBuffer(tiff, nil); err != nil {
		t.Fatalf("fixture 應能被 libvips 解碼：%v", err)
	} else {
		back.Close()
	}
	_, err = sanitize(tiff)
	if !errors.Is(err, image.ErrUnrecognized) || errors.Is(err, image.ErrMalformed) {
		t.Fatalf("err = %v，預期只有 ErrUnrecognized", err)
	}
}

func TestDimensionOverJPEGLimitIsRejectedFromTheHeader(t *testing.T) {
	_, err := sanitize(pngBytes(t, solid(70000, 10, color.NRGBA{1, 2, 3, 255})))
	if !errors.Is(err, image.ErrTooLarge) {
		t.Fatalf("err = %v，預期 ErrTooLarge", err)
	}
}

func TestHeightOverDimensionLimitIsRejectedFromTheHeader(t *testing.T) {
	_, err := sanitize(hugeHeaderPNG(10, 65501))
	if !errors.Is(err, image.ErrTooLarge) {
		t.Fatalf("err = %v，預期 ErrTooLarge", err)
	}
}

func TestWidthOverDimensionLimitIsRejectedFromTheHeaderWithoutPixelData(t *testing.T) {
	_, err := sanitize(hugeHeaderPNG(65501, 10))
	if !errors.Is(err, image.ErrTooLarge) {
		t.Fatalf("err = %v，預期 ErrTooLarge", err)
	}
}

func TestDimensionLimitAllowsTheLimitItself(t *testing.T) {
	for name, d := range map[string][]byte{"width": hugeHeaderPNG(65500, 10), "height": hugeHeaderPNG(10, 65500)} {
		if _, err := sanitize(d); errors.Is(err, image.ErrTooLarge) {
			t.Fatalf("%s：剛好等於單邊上限不該被擋：%v", name, err)
		}
	}
}

func TestNonPositiveLimitsAreRejected(t *testing.T) {
	png := pngBytes(t, solid(4, 4, color.NRGBA{1, 2, 3, 255}))
	for name, lim := range map[string]image.Limits{
		"zero":      {},
		"frame":     {FramePixels: 0, AnimatedPixels: 1, MaxDimension: 1},
		"animated":  {FramePixels: 1, AnimatedPixels: -1, MaxDimension: 1},
		"dimension": {FramePixels: 1, AnimatedPixels: 1, MaxDimension: 0},
	} {
		if _, err := image.Sanitize(context.Background(), png, lim); !errors.Is(err, image.ErrInvalidLimits) {
			t.Fatalf("%s：err = %v，預期 ErrInvalidLimits", name, err)
		}
	}
}

func TestAlphaOpaqueRejectsUnknownBandFormat(t *testing.T) {
	img, err := vips.NewPngloadBuffer(pngBytes(t, solid(4, 4, color.NRGBA{1, 2, 3, 255})), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer img.Close()
	if v, err := image.AlphaOpaque(img); err != nil || v != 255 {
		t.Fatalf("uchar: %v, %v", v, err)
	}
	if err := img.Cast(vips.BandFormatFloat, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := image.AlphaOpaque(img); !errors.Is(err, image.ErrProcessing) || errors.Is(err, image.ErrMalformed) {
		t.Fatalf("err = %v，預期永久的 ErrProcessing，且不是 ErrMalformed", err)
	}
}

func opaqueRGBAPNG(t *testing.T, w, h int) []byte {
	t.Helper()
	var raw bytes.Buffer
	for y := 0; y < h; y++ {
		raw.WriteByte(0)
		for x := 0; x < w; x++ {
			raw.Write([]byte{10, 200, 30, 255})
		}
	}
	var z bytes.Buffer
	zw := zlib.NewWriter(&z)
	if _, err := zw.Write(raw.Bytes()); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	out.Write([]byte{0x89, 'P', 'N', 'G', 0x0D, 0x0A, 0x1A, 0x0A})
	chunk := func(typ string, data []byte) {
		var n [4]byte
		binary.BigEndian.PutUint32(n[:], uint32(len(data)))
		out.Write(n[:])
		out.WriteString(typ)
		out.Write(data)
		var c [4]byte
		binary.BigEndian.PutUint32(c[:], crc32.ChecksumIEEE(append([]byte(typ), data...)))
		out.Write(c[:])
	}
	ihdr := make([]byte, 13)
	binary.BigEndian.PutUint32(ihdr[0:], uint32(w))
	binary.BigEndian.PutUint32(ihdr[4:], uint32(h))
	ihdr[8], ihdr[9] = 8, 6
	chunk("IHDR", ihdr)
	chunk("IDAT", z.Bytes())
	chunk("IEND", nil)
	return out.Bytes()
}

func TestAnimatedWebPSideOverEncoderLimitIsRejectedFromTheHeader(t *testing.T) {
	lim := image.Limits{FramePixels: 1 << 40, AnimatedPixels: 1 << 40, MaxDimension: 65500}
	for name, d := range map[string][2]int{"width": {16384, 8}, "height": {8, 16384}} {
		if err := image.CheckPixels(d[0], d[1], 2, image.WebP, lim); !errors.Is(err, image.ErrTooLarge) {
			t.Errorf("%s：err = %v，預期 ErrTooLarge", name, err)
		}
	}
	if err := image.CheckPixels(16383, 8, 2, image.WebP, lim); err != nil {
		t.Errorf("16383 邊界：err = %v，預期通過", err)
	}
	if err := image.CheckPixels(16384, 8, 1, image.WebP, lim); err != nil {
		t.Errorf("靜態 WebP 不受動態上限：err = %v", err)
	}
	if err := image.CheckPixels(16384, 8, 2, image.GIF, lim); err != nil {
		t.Errorf("動態 GIF 不受動態 WebP 上限：err = %v", err)
	}
}
