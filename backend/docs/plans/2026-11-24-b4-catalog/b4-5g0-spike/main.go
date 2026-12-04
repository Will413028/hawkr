//go:build ignore

package main

import (
	"bufio"
	"bytes"
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/Will413028/hawkr/backend/internal/platform/contentmatch/pdq"
	"github.com/Will413028/hawkr/backend/internal/platform/contentmatch/textsim"
)

const referenceTestdata = "internal/platform/contentmatch/pdq/testdata"

type imageSample struct {
	name    string
	path    string
	image   image.Image
	hash    pdq.Hash
	quality int
}

type pairDistance struct {
	left     string
	right    string
	distance int
	leftQ    int
	rightQ   int
}

type titlePair struct {
	kind  string
	label string
	left  string
	right string
}

type distanceStats struct {
	min    int
	median float64
	p95    int
	max    int
}

func main() {
	source := flag.String("source", "", "directory containing dih, labelme-subset, and pen-and-coaster.png")
	output := flag.String("out", "", "scratch directory for generated samples")
	flag.Parse()
	if *source == "" || *output == "" {
		fmt.Fprintln(os.Stderr, "both -source and -out are required")
		os.Exit(2)
	}
	if err := run(*source, *output); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(source, output string) error {
	if err := os.MkdirAll(output, 0o755); err != nil {
		return err
	}
	if err := printReferenceDistances(); err != nil {
		return err
	}
	bases, err := loadBaseSamples(source)
	if err != nil {
		return err
	}
	byTransform := make(map[string][]pairDistance)
	for _, base := range bases {
		fmt.Printf("QUALITY base/%s q=%d\n", base.name, base.quality)
		for _, transform := range []string{"resize50", "resize25", "jpeg40", "crop-center10", "crop-edge10", "watermark10", "brightness108"} {
			variant, quality, err := generateTransform(base, transform, output)
			if err != nil {
				return err
			}
			fmt.Printf("QUALITY %s q=%d\n", relativePath(output, variant.path), quality)
			byTransform[transform] = append(byTransform[transform], pairDistance{
				left:     base.name,
				right:    relativePath(output, variant.path),
				distance: pdq.Hamming(base.hash, variant.hash),
				leftQ:    base.quality,
				rightQ:   variant.quality,
			})
		}
	}
	fmt.Println("SAMPLE_SET bases=9 transforms-per-base=7 same-pairs=63 cross-base-pairs=36 studio-pairs=36 photo-pairs=36")
	fmt.Println("WATERMARK_GEOMETRY width=35% height=30% alpha=155-of-255 covered-area=10.5%")
	for _, transform := range []string{"resize50", "resize25", "jpeg40", "crop-center10", "crop-edge10", "watermark10", "brightness108"} {
		printPairSummary("SAME", transform, byTransform[transform])
	}

	baseCross := allCrossPairs(bases)
	printPairSummary("DIFFERENT", "cross-base", baseCross)
	studio, err := generateBackdropGroup(bases, gradientBackdrop(512, 512), "studio", output)
	if err != nil {
		return err
	}
	photoBase := findSample(bases, "q0746")
	photoBackdrop := cover(photoBase.image, 512, 512)
	photo, err := generateBackdropGroup(bases, photoBackdrop, "photo", output)
	if err != nil {
		return err
	}
	for _, sample := range studio {
		fmt.Printf("QUALITY %s q=%d\n", relativePath(output, sample.path), sample.quality)
	}
	for _, sample := range photo {
		fmt.Printf("QUALITY %s q=%d\n", relativePath(output, sample.path), sample.quality)
	}
	studioPairs := allCrossPairs(studio)
	photoPairs := allCrossPairs(photo)
	printPairSummary("DIFFERENT", "same-studio-backdrop", studioPairs)
	printPairSummary("DIFFERENT", "same-photo-backdrop", photoPairs)
	allSame := make([]pairDistance, 0, len(bases)*7)
	for _, transform := range []string{"resize50", "resize25", "jpeg40", "crop-center10", "crop-edge10", "watermark10", "brightness108"} {
		allSame = append(allSame, byTransform[transform]...)
	}
	allDifferent := append(append(baseCross, studioPairs...), photoPairs...)
	printThresholds(allSame, allDifferent)
	printTitleResults(titlePairs())
	return nil
}

func printReferenceDistances() error {
	file, err := os.Open(filepath.Join(referenceTestdata, "expected.txt"))
	if err != nil {
		return err
	}
	defer file.Close()
	var names []string
	var expectedImages []pdq.Hash
	var expectedDihedral map[string]pdq.Hash
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := scanner.Text()
		if strings.Contains(line, "orig=") {
			expectedDihedral = make(map[string]pdq.Hash, 8)
			for _, field := range strings.Split(line, ",") {
				pair := strings.SplitN(field, "=", 2)
				if len(pair) == 2 && pair[0] != "hash" && pair[0] != "quality" && pair[0] != "filename" {
					if hash, parseErr := pdq.ParseHash(pair[1]); parseErr == nil {
						expectedDihedral[pair[0]] = hash
					}
				}
			}
			continue
		}
		fields := strings.Split(line, ",")
		if len(fields) != 3 {
			return fmt.Errorf("invalid C++ expected line: %q", line)
		}
		expected, parseErr := pdq.ParseHash(fields[0])
		if parseErr != nil {
			return parseErr
		}
		name := filepath.Base(fields[2])
		names = append(names, name)
		expectedImages = append(expectedImages, expected)
		data, readErr := os.ReadFile(filepath.Join(referenceTestdata, name))
		if readErr != nil {
			return readErr
		}
		img, _, decodeErr := image.Decode(bytes.NewReader(data))
		if decodeErr != nil {
			return decodeErr
		}
		got, quality, hashErr := hashImage(img)
		if hashErr != nil {
			return hashErr
		}
		fmt.Printf("REFERENCE image=%s quality=%d cpp-hamming=%d\n", name, quality, pdq.Hamming(got, expected))
	}
	if err := scanner.Err(); err != nil {
		return err
	}
	if len(names) != 8 || len(expectedDihedral) != 8 {
		return fmt.Errorf("expected 8 C++ vectors and dihedral hashes, got %d and %d", len(names), len(expectedDihedral))
	}
	data, err := os.ReadFile(filepath.Join(referenceTestdata, names[0]))
	if err != nil {
		return err
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return err
	}
	got, quality, err := dihedralImage(img)
	if err != nil {
		return err
	}
	transforms := []struct {
		name  string
		index int
	}{
		{name: "orig", index: pdq.Original},
		{name: "rot90", index: pdq.Rotate90},
		{name: "rot180", index: pdq.Rotate180},
		{name: "rot270", index: pdq.Rotate270},
		{name: "flipx", index: pdq.FlipX},
		{name: "flipy", index: pdq.FlipY},
		{name: "flipp", index: pdq.FlipPlus1},
		{name: "flipm", index: pdq.FlipMinus1},
	}
	for _, transform := range transforms {
		fmt.Printf("REFERENCE dihedral=%s quality=%d rotated-file-hamming=%d cpp-dihedral-hamming=%d cpp-self-hamming=%d\n", transform.name, quality, pdq.Hamming(got[transform.index], expectedImages[transform.index]), pdq.Hamming(got[transform.index], expectedDihedral[transform.name]), pdq.Hamming(expectedDihedral[transform.name], expectedImages[transform.index]))
	}
	return nil
}

func loadBaseSamples(source string) ([]imageSample, error) {
	files := []string{filepath.Join(source, "dih", "bridge-1-original.jpg")}
	labelme := filepath.Join(source, "labelme-subset")
	entries, err := os.ReadDir(labelme)
	if err != nil {
		return nil, err
	}
	var labelmeFiles []string
	for _, entry := range entries {
		if !entry.IsDir() && strings.EqualFold(filepath.Ext(entry.Name()), ".jpg") {
			labelmeFiles = append(labelmeFiles, filepath.Join(labelme, entry.Name()))
		}
	}
	sort.Strings(labelmeFiles)
	if len(labelmeFiles) != 7 {
		return nil, fmt.Errorf("expected 7 labelme images, got %d", len(labelmeFiles))
	}
	files = append(files, labelmeFiles...)
	files = append(files, filepath.Join(source, "pen-and-coaster.png"))
	result := make([]imageSample, 0, len(files))
	for _, path := range files {
		img, err := decodeFile(path)
		if err != nil {
			return nil, err
		}
		img = flatten(img)
		hash, quality, err := hashImage(img)
		if err != nil {
			return nil, err
		}
		name := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
		result = append(result, imageSample{name: name, path: path, image: img, hash: hash, quality: quality})
	}
	return result, nil
}

func generateTransform(base imageSample, transform, output string) (imageSample, int, error) {
	var img image.Image
	quality := 0
	switch transform {
	case "resize50":
		img = resize(base.image, max(5, base.image.Bounds().Dx()/2), max(5, base.image.Bounds().Dy()/2))
	case "resize25":
		img = resize(base.image, max(5, base.image.Bounds().Dx()/4), max(5, base.image.Bounds().Dy()/4))
	case "jpeg40":
		quality = 40
		img = base.image
	case "crop-center10":
		img = crop(base.image, true)
	case "crop-edge10":
		img = crop(base.image, false)
	case "watermark10":
		img = watermark(base.image)
	case "brightness108":
		img = brighten(base.image, 1.08)
	default:
		return imageSample{}, 0, fmt.Errorf("unknown transform %q", transform)
	}
	extension := ".png"
	if quality > 0 {
		extension = ".jpg"
	}
	path := filepath.Join(output, "same", base.name+"__"+transform+extension)
	sample, err := writeSample(path, base.name+"/"+transform, img, quality)
	return sample, sample.quality, err
}

func generateBackdropGroup(bases []imageSample, background image.Image, group, output string) ([]imageSample, error) {
	result := make([]imageSample, 0, len(bases))
	for _, base := range bases {
		img, area := productOnBackdrop(background, base.image)
		path := filepath.Join(output, "different", group, base.name+".png")
		sample, err := writeSample(path, group+"/"+base.name, img, 0)
		if err != nil {
			return nil, err
		}
		fmt.Printf("PRODUCT group=%s name=%s footprint=%.1f%%\n", group, base.name, area*100)
		result = append(result, sample)
	}
	return result, nil
}

func writeSample(path, name string, img image.Image, jpegQuality int) (imageSample, error) {
	img = flatten(img)
	var buffer bytes.Buffer
	if jpegQuality > 0 {
		if err := jpeg.Encode(&buffer, img, &jpeg.Options{Quality: jpegQuality}); err != nil {
			return imageSample{}, err
		}
	} else if err := png.Encode(&buffer, img); err != nil {
		return imageSample{}, err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return imageSample{}, err
	}
	if err := os.WriteFile(path, buffer.Bytes(), 0o644); err != nil {
		return imageSample{}, err
	}
	decoded, err := decodeBytes(buffer.Bytes())
	if err != nil {
		return imageSample{}, err
	}
	decoded = flatten(decoded)
	hash, quality, err := hashImage(decoded)
	if err != nil {
		return imageSample{}, err
	}
	return imageSample{name: name, path: path, image: decoded, hash: hash, quality: quality}, nil
}

func decodeFile(path string) (image.Image, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return decodeBytes(data)
}

func decodeBytes(data []byte) (image.Image, error) {
	img, _, err := image.Decode(bytes.NewReader(data))
	return img, err
}

func flatten(source image.Image) *image.NRGBA {
	result := image.NewNRGBA(image.Rect(0, 0, source.Bounds().Dx(), source.Bounds().Dy()))
	draw.Draw(result, result.Bounds(), &image.Uniform{C: color.NRGBA{R: 255, G: 255, B: 255, A: 255}}, image.Point{}, draw.Src)
	draw.Draw(result, result.Bounds(), source, source.Bounds().Min, draw.Over)
	return result
}

func hashImage(source image.Image) (pdq.Hash, int, error) {
	return hashRGBPixels(flatten(source))
}

func dihedralImage(source image.Image) (pdq.Dihedral, int, error) {
	bounds := source.Bounds()
	img := flatten(source)
	pixels := rgbPixels(img)
	return pdq.DihedralRGB(pixels, bounds.Dx(), bounds.Dy(), bounds.Dx()*3)
}

func hashRGBPixels(source *image.NRGBA) (pdq.Hash, int, error) {
	width := source.Bounds().Dx()
	height := source.Bounds().Dy()
	return pdq.HashRGB(rgbPixels(source), width, height, width*3)
}

func rgbPixels(source *image.NRGBA) []byte {
	width := source.Bounds().Dx()
	height := source.Bounds().Dy()
	pixels := make([]byte, width*height*3)
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			i := y*source.Stride + x*4
			j := (y*width + x) * 3
			pixels[j], pixels[j+1], pixels[j+2] = source.Pix[i], source.Pix[i+1], source.Pix[i+2]
		}
	}
	return pixels
}

func resize(source image.Image, width, height int) *image.NRGBA {
	sourceBounds := source.Bounds()
	sourceWidth := sourceBounds.Dx()
	sourceHeight := sourceBounds.Dy()
	result := image.NewNRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		fy := (float64(y)+0.5)*float64(sourceHeight)/float64(height) - 0.5
		y0 := int(math.Floor(fy))
		y1 := y0 + 1
		wy := fy - float64(y0)
		if y0 < 0 {
			y0, y1, wy = 0, 0, 0
		} else if y1 >= sourceHeight {
			y0, y1, wy = sourceHeight-1, sourceHeight-1, 0
		}
		for x := 0; x < width; x++ {
			fx := (float64(x)+0.5)*float64(sourceWidth)/float64(width) - 0.5
			x0 := int(math.Floor(fx))
			x1 := x0 + 1
			wx := fx - float64(x0)
			if x0 < 0 {
				x0, x1, wx = 0, 0, 0
			} else if x1 >= sourceWidth {
				x0, x1, wx = sourceWidth-1, sourceWidth-1, 0
			}
			c00 := color.NRGBAModel.Convert(source.At(sourceBounds.Min.X+x0, sourceBounds.Min.Y+y0)).(color.NRGBA)
			c10 := color.NRGBAModel.Convert(source.At(sourceBounds.Min.X+x1, sourceBounds.Min.Y+y0)).(color.NRGBA)
			c01 := color.NRGBAModel.Convert(source.At(sourceBounds.Min.X+x0, sourceBounds.Min.Y+y1)).(color.NRGBA)
			c11 := color.NRGBAModel.Convert(source.At(sourceBounds.Min.X+x1, sourceBounds.Min.Y+y1)).(color.NRGBA)
			result.SetNRGBA(x, y, color.NRGBA{
				R: bilinear(c00.R, c10.R, c01.R, c11.R, wx, wy),
				G: bilinear(c00.G, c10.G, c01.G, c11.G, wx, wy),
				B: bilinear(c00.B, c10.B, c01.B, c11.B, wx, wy),
				A: bilinear(c00.A, c10.A, c01.A, c11.A, wx, wy),
			})
		}
	}
	return result
}

func bilinear(topLeft, topRight, bottomLeft, bottomRight uint8, x, y float64) uint8 {
	top := float64(topLeft)*(1-x) + float64(topRight)*x
	bottom := float64(bottomLeft)*(1-x) + float64(bottomRight)*x
	value := top*(1-y) + bottom*y
	return uint8(math.Max(0, math.Min(255, math.Round(value))))
}

func crop(source image.Image, center bool) *image.NRGBA {
	bounds := source.Bounds()
	width := max(5, bounds.Dx()*9/10)
	height := max(5, bounds.Dy()*9/10)
	x := 0
	y := 0
	if center {
		x = (bounds.Dx() - width) / 2
		y = (bounds.Dy() - height) / 2
	}
	result := image.NewNRGBA(image.Rect(0, 0, width, height))
	draw.Draw(result, result.Bounds(), source, image.Pt(bounds.Min.X+x, bounds.Min.Y+y), draw.Src)
	return result
}

func watermark(source image.Image) *image.NRGBA {
	result := toNRGBA(source)
	width := max(1, result.Bounds().Dx()*35/100)
	height := max(1, result.Bounds().Dy()*30/100)
	x0 := result.Bounds().Dx() - width
	y0 := result.Bounds().Dy() - height
	for y := y0; y < result.Bounds().Dy(); y++ {
		for x := x0; x < result.Bounds().Dx(); x++ {
			blend(result, x, y, color.NRGBA{R: 25, G: 35, B: 55, A: 155})
		}
	}
	scale := max(1, min(width/32, height/10))
	wordWidth := 5*scale*5 + scale*4
	wordHeight := 7 * scale
	drawWord(result, x0+(width-wordWidth)/2, y0+(height-wordHeight)/2, scale)
	return result
}

func drawWord(img *image.NRGBA, x, y, scale int) {
	glyphs := map[rune][7]uint8{
		'H': {0b10001, 0b10001, 0b10001, 0b11111, 0b10001, 0b10001, 0b10001},
		'A': {0b01110, 0b10001, 0b10001, 0b11111, 0b10001, 0b10001, 0b10001},
		'W': {0b10001, 0b10001, 0b10001, 0b10101, 0b10101, 0b10101, 0b01010},
		'K': {0b10001, 0b10010, 0b10100, 0b11000, 0b10100, 0b10010, 0b10001},
		'R': {0b11110, 0b10001, 0b10001, 0b11110, 0b10100, 0b10010, 0b10001},
	}
	for index, letter := range "HAWKR" {
		for row, mask := range glyphs[letter] {
			for col := 0; col < 5; col++ {
				if mask&(1<<(4-col)) == 0 {
					continue
				}
				for dy := 0; dy < scale; dy++ {
					for dx := 0; dx < scale; dx++ {
						px := x + index*6*scale + col*scale + dx
						py := y + row*scale + dy
						if image.Pt(px, py).In(img.Bounds()) {
							img.SetNRGBA(px, py, color.NRGBA{R: 255, G: 255, B: 255, A: 255})
						}
					}
				}
			}
		}
	}
}

func blend(img *image.NRGBA, x, y int, overlay color.NRGBA) {
	base := img.NRGBAAt(x, y)
	a := uint32(overlay.A)
	inverse := 255 - a
	img.SetNRGBA(x, y, color.NRGBA{
		R: uint8((uint32(overlay.R)*a + uint32(base.R)*inverse) / 255),
		G: uint8((uint32(overlay.G)*a + uint32(base.G)*inverse) / 255),
		B: uint8((uint32(overlay.B)*a + uint32(base.B)*inverse) / 255),
		A: 255,
	})
}

func brighten(source image.Image, factor float64) *image.NRGBA {
	result := toNRGBA(source)
	for y := 0; y < result.Bounds().Dy(); y++ {
		for x := 0; x < result.Bounds().Dx(); x++ {
			pixel := result.NRGBAAt(x, y)
			pixel.R = uint8(min(255, int(math.Round(float64(pixel.R)*factor))))
			pixel.G = uint8(min(255, int(math.Round(float64(pixel.G)*factor))))
			pixel.B = uint8(min(255, int(math.Round(float64(pixel.B)*factor))))
			result.SetNRGBA(x, y, pixel)
		}
	}
	return result
}

func toNRGBA(source image.Image) *image.NRGBA {
	bounds := source.Bounds()
	result := image.NewNRGBA(image.Rect(0, 0, bounds.Dx(), bounds.Dy()))
	draw.Draw(result, result.Bounds(), source, bounds.Min, draw.Src)
	return result
}

func gradientBackdrop(width, height int) *image.NRGBA {
	result := image.NewNRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			shade := uint8(242 - 30*y/height + 4*x/width)
			result.SetNRGBA(x, y, color.NRGBA{R: shade, G: minByte(247, shade+3), B: minByte(250, shade+7), A: 255})
		}
	}
	return result
}

func minByte(left, right uint8) uint8 {
	if left < right {
		return left
	}
	return right
}

func cover(source image.Image, width, height int) *image.NRGBA {
	bounds := source.Bounds()
	scale := math.Max(float64(width)/float64(bounds.Dx()), float64(height)/float64(bounds.Dy()))
	resized := resize(source, int(math.Ceil(float64(bounds.Dx())*scale)), int(math.Ceil(float64(bounds.Dy())*scale)))
	x := (resized.Bounds().Dx() - width) / 2
	y := (resized.Bounds().Dy() - height) / 2
	result := image.NewNRGBA(image.Rect(0, 0, width, height))
	draw.Draw(result, result.Bounds(), resized, image.Pt(x, y), draw.Src)
	return result
}

func productOnBackdrop(background image.Image, product image.Image) (*image.NRGBA, float64) {
	canvas := toNRGBA(background)
	bounds := product.Bounds()
	areaRatio := 0.5
	scale := math.Sqrt(float64(canvas.Bounds().Dx()*canvas.Bounds().Dy()) * areaRatio / float64(bounds.Dx()*bounds.Dy()))
	width := max(1, int(math.Round(float64(bounds.Dx())*scale)))
	height := max(1, int(math.Round(float64(bounds.Dy())*scale)))
	if width > canvas.Bounds().Dx() || height > canvas.Bounds().Dy() {
		fit := math.Min(float64(canvas.Bounds().Dx())/float64(width), float64(canvas.Bounds().Dy())/float64(height))
		width = int(math.Round(float64(width) * fit))
		height = int(math.Round(float64(height) * fit))
	}
	resized := resize(product, width, height)
	x := (canvas.Bounds().Dx() - width) / 2
	y := (canvas.Bounds().Dy() - height) / 2
	draw.Draw(canvas, image.Rect(x, y, x+width, y+height), resized, image.Point{}, draw.Over)
	area := float64(width*height) / float64(canvas.Bounds().Dx()*canvas.Bounds().Dy())
	return canvas, area
}

func findSample(samples []imageSample, name string) imageSample {
	for _, sample := range samples {
		if sample.name == name {
			return sample
		}
	}
	panic("sample not found: " + name)
}

func allCrossPairs(samples []imageSample) []pairDistance {
	result := make([]pairDistance, 0, len(samples)*(len(samples)-1)/2)
	for i := 0; i < len(samples); i++ {
		for j := i + 1; j < len(samples); j++ {
			result = append(result, pairDistance{
				left:     samples[i].name,
				right:    samples[j].name,
				distance: pdq.Hamming(samples[i].hash, samples[j].hash),
				leftQ:    samples[i].quality,
				rightQ:   samples[j].quality,
			})
		}
	}
	return result
}

func printPairSummary(category, name string, pairs []pairDistance) {
	eligible := eligiblePairs(pairs)
	distances := make([]int, 0, len(eligible))
	for _, pair := range eligible {
		distances = append(distances, pair.distance)
	}
	fmt.Printf("%s group=%s pairs=%d eligible=%d excluded-q<=49=%d", category, name, len(pairs), len(eligible), len(pairs)-len(eligible))
	if stats, ok := summarize(distances); ok {
		fmt.Printf(" distance[min/median/p95/max]=%d/%.1f/%d/%d", stats.min, stats.median, stats.p95, stats.max)
	}
	fmt.Println()
}

func eligiblePairs(pairs []pairDistance) []pairDistance {
	result := make([]pairDistance, 0, len(pairs))
	for _, pair := range pairs {
		if pair.leftQ > 49 && pair.rightQ > 49 {
			result = append(result, pair)
		}
	}
	return result
}

func summarize(values []int) (distanceStats, bool) {
	if len(values) == 0 {
		return distanceStats{}, false
	}
	ordered := append([]int(nil), values...)
	sort.Ints(ordered)
	median := float64(ordered[len(ordered)/2])
	if len(ordered)%2 == 0 {
		median = float64(ordered[len(ordered)/2-1]+ordered[len(ordered)/2]) / 2
	}
	p95index := int(math.Ceil(float64(len(ordered))*0.95)) - 1
	return distanceStats{min: ordered[0], median: median, p95: ordered[p95index], max: ordered[len(ordered)-1]}, true
}

func printThresholds(samePairs, differentPairs []pairDistance) {
	same := eligiblePairs(samePairs)
	different := eligiblePairs(differentPairs)
	sameDistances := pairValues(same)
	differentDistances := pairValues(different)
	sameStats, sameOK := summarize(sameDistances)
	differentStats, differentOK := summarize(differentDistances)
	fmt.Printf("THRESHOLD_INPUT same_pairs=%d same_eligible=%d different_pairs=%d different_eligible=%d\n", len(samePairs), len(same), len(differentPairs), len(different))
	if !sameOK || !differentOK {
		fmt.Println("THRESHOLDS high=none low=none reason=empty-eligible-set")
		fmt.Println("D50 different-content-pairs-at-or-below-high=not-applicable")
		return
	}
	autoSame, autoSameMiss := thresholdCounts(same, 17)
	autoDifferent, autoDifferentTN := thresholdCounts(different, 17)
	fmt.Printf("RULE auto-takedown image-distance<=17 same-hit=%d same-miss=%d different-fp=%d different-tn=%d\n", autoSame, autoSameMiss, autoDifferent, autoDifferentTN)
	reviewSame, reviewSameMiss := bandCounts(same, 18, 31)
	reviewDifferent, reviewDifferentTN := bandCounts(different, 18, 31)
	fmt.Printf("RULE review image-distance=18..31 image-only same-hit=%d same-outside=%d different-fp=%d different-outside=%d title-gate=Jaccard>=0.50 title-image-pair-combination=not-measurable\n", reviewSame, reviewSameMiss, reviewDifferent, reviewDifferentTN)
	fmt.Printf("D50 different-content-pairs-at-or-below-auto=%d names=%s\n", autoDifferent, pairNamesAtOrBelow(different, 17))
	fmt.Printf("DISTRIBUTION same[min/median/p95/max]=%d/%.1f/%d/%d different[min/median/p95/max]=%d/%.1f/%d/%d\n", sameStats.min, sameStats.median, sameStats.p95, sameStats.max, differentStats.min, differentStats.median, differentStats.p95, differentStats.max)
	printNearestDifferent(different, 10)
}

func pairValues(pairs []pairDistance) []int {
	result := make([]int, 0, len(pairs))
	for _, pair := range pairs {
		result = append(result, pair.distance)
	}
	return result
}

func thresholdCounts(pairs []pairDistance, threshold int) (int, int) {
	matched := 0
	missed := 0
	for _, pair := range pairs {
		if pair.distance <= threshold {
			matched++
		} else {
			missed++
		}
	}
	return matched, missed
}

func bandCounts(pairs []pairDistance, low, high int) (int, int) {
	matched := 0
	outside := 0
	for _, pair := range pairs {
		if pair.distance >= low && pair.distance <= high {
			matched++
		} else {
			outside++
		}
	}
	return matched, outside
}

func pairNamesAtOrBelow(pairs []pairDistance, threshold int) string {
	var names []string
	for _, pair := range pairs {
		if pair.distance <= threshold {
			names = append(names, fmt.Sprintf("%s/%s:%d", pair.left, pair.right, pair.distance))
		}
	}
	if len(names) == 0 {
		return "none"
	}
	return strings.Join(names, ";")
}

func printNearestDifferent(pairs []pairDistance, count int) {
	ordered := append([]pairDistance(nil), pairs...)
	sort.Slice(ordered, func(i, j int) bool {
		if ordered[i].distance == ordered[j].distance {
			if ordered[i].left == ordered[j].left {
				return ordered[i].right < ordered[j].right
			}
			return ordered[i].left < ordered[j].left
		}
		return ordered[i].distance < ordered[j].distance
	})
	if len(ordered) < count {
		count = len(ordered)
	}
	for i := 0; i < count; i++ {
		pair := ordered[i]
		fmt.Printf("NEAREST_DIFFERENT distance=%d pair=%s/%s qualities=%d,%d\n", pair.distance, pair.left, pair.right, pair.leftQ, pair.rightQ)
	}
}

func printTitleResults(pairs []titlePair) {
	var same []float64
	var different []float64
	for _, pair := range pairs {
		score := textsim.Similarity(pair.left, pair.right)
		fmt.Printf("TITLE kind=%s pair=%s score=%.3f\n", pair.kind, pair.label, score)
		if pair.kind == "same" {
			same = append(same, score)
		} else {
			different = append(different, score)
		}
	}
	sameStats := summarizeScores(same)
	differentStats := summarizeScores(different)
	threshold := 0.50
	tp, fn, fp, tn := titleCounts(pairs, threshold)
	fmt.Printf("TITLE_PAIRS same=%d different=%d total=%d\n", len(same), len(different), len(pairs))
	fmt.Printf("TITLE_DISTRIBUTION same[min/median/p95/max]=%.3f/%.3f/%.3f/%.3f different[min/median/p95/max]=%.3f/%.3f/%.3f/%.3f\n", sameStats[0], sameStats[1], sameStats[2], sameStats[3], differentStats[0], differentStats[1], differentStats[2], differentStats[3])
	balanced := (float64(tp)/float64(tp+fn) + float64(tn)/float64(tn+fp)) / 2
	fmt.Printf("TITLE_THRESHOLD review-score>=%.2f balanced-accuracy=%.3f same-detected=%d same-missed=%d different-fp=%d different-tn=%d\n", threshold, balanced, tp, fn, fp, tn)
}

func summarizeScores(values []float64) [4]float64 {
	ordered := append([]float64(nil), values...)
	sort.Float64s(ordered)
	median := ordered[len(ordered)/2]
	if len(ordered)%2 == 0 {
		median = (ordered[len(ordered)/2-1] + ordered[len(ordered)/2]) / 2
	}
	p95index := int(math.Ceil(float64(len(ordered))*0.95)) - 1
	return [4]float64{ordered[0], median, ordered[p95index], ordered[len(ordered)-1]}
}

func titleCounts(pairs []titlePair, threshold float64) (int, int, int, int) {
	tp := 0
	fn := 0
	fp := 0
	tn := 0
	for _, pair := range pairs {
		matched := textsim.Similarity(pair.left, pair.right) >= threshold
		if pair.kind == "same" && matched {
			tp++
		} else if pair.kind == "same" {
			fn++
		} else if matched {
			fp++
		} else {
			tn++
		}
	}
	return tp, fn, fp, tn
}

func relativePath(root, path string) string {
	relative, err := filepath.Rel(root, path)
	if err != nil {
		return filepath.Base(path)
	}
	return filepath.ToSlash(relative)
}

func titlePairs() []titlePair {
	return []titlePair{
		{kind: "same", label: "storage-box", left: "無印良品 PP收納盒 L", right: "收納盒PP L號 無印良品"},
		{kind: "same", label: "iphone-case", left: "Apple iPhone 16 Pro 256GB 黑色", right: "iPhone 16 Pro 黑色 256 GB Apple 原廠"},
		{kind: "same", label: "mouse", left: "Logitech MX Master 3S 無線滑鼠", right: "無線滑鼠 MX Master 3S Logitech 靜音"},
		{kind: "same", label: "tumbler", left: "Stanley Quencher H2.0 887ml 藍色", right: "887 mL 冰霸杯 Stanley Quencher H2.0"},
		{kind: "same", label: "vacuum", left: "Dyson V12 Detect Slim 吸塵器", right: "Dyson V12 Slim Detect 無線吸塵器 強效款"},
		{kind: "same", label: "lego-car", left: "LEGO 42151 Bugatti Bolide", right: "Bugatti Bolide 樂高 Technic 42151"},
		{kind: "same", label: "air-force", left: "Nike Air Force 1 白色 US9", right: "Air Force One 全白男鞋 9 號 Nike"},
		{kind: "same", label: "pillowcase", left: "MUJI 有機棉枕套 43x63cm 白", right: "無印良品 枕頭套 白色 43×63 有機棉"},
		{kind: "same", label: "canon-kit", left: "Canon EOS R50 RF-S18-45mm 套機", right: "EOS R50 相機 18-45mm Canon 入門套組"},
		{kind: "same", label: "billy", left: "IKEA BILLY 書櫃 白色 80x28x202cm", right: "BILLY 白書架 IKEA 80×28×202"},
		{kind: "same", label: "probiotic", left: "NOW Probiotic 10 益生菌 30包", right: "Probiotic-10 每日益生菌 30 packets NOW"},
		{kind: "same", label: "switch-red", left: "Nintendo Switch OLED 瑪利歐紅", right: "Switch OLED Mario Red 任天堂主機"},
		{kind: "same", label: "sonicare", left: "Philips Sonicare 2100 電動牙刷 HX3651", right: "飛利浦 HX3651 Sonicare 2100 電動牙刷"},
		{kind: "same", label: "hydroflask", left: "Hydro Flask 32oz Wide Mouth 保溫瓶", right: "寬口保溫水壺 32 oz Hydro Flask"},
		{kind: "same", label: "samsung-ssd", left: "Samsung T7 Shield 1TB 外接SSD 黑", right: "Portable SSD T7 Shield 1 TB Samsung"},
		{kind: "same", label: "kiehls-toner", left: "Kiehl's 金盞花植物精華化妝水 250ml", right: "契爾氏 Calendula Toner 250 mL 金盞花水"},
		{kind: "same", label: "airism-shirt", left: "Uniqlo AIRism 女裝圓領T恤 M 白", right: "AIRism 女款 T-shirt 白色 M Uniqlo"},
		{kind: "same", label: "zenbook", left: "ASUS Zenbook 14 OLED UX3405MA i7 16GB", right: "Zenbook OLED 14 UX3405MA 16GB RAM Core i7"},
		{kind: "same", label: "wildflower", left: "樂高花藝 10313 野花花束", right: "Wildflower Bouquet 10313 LEGO Botanical"},
		{kind: "same", label: "hario-v60", left: "Hario V60 陶瓷濾杯 02 白色", right: "V60 02 濾杯 陶瓷 白 HARIO 咖啡器具"},
		{kind: "different", label: "iphone-storage", left: "Apple iPhone 16 Pro 256GB 黑色", right: "Apple iPhone 16 Pro 512GB 黑色"},
		{kind: "different", label: "iphone-model", left: "Apple iPhone 16 Pro 256GB", right: "Apple iPhone 16 Pro Max 256GB"},
		{kind: "different", label: "iphone-capacity", left: "iPhone 16 Pro 128GB 原廠手機", right: "iPhone 16 Pro 256GB 原廠手機"},
		{kind: "different", label: "soy-milk", left: "無糖豆漿 936ml", right: "低脂鮮乳 936ml"},
		{kind: "different", label: "pudding-brand", left: "統一布丁 3入", right: "義美布丁 3入"},
		{kind: "different", label: "dried-fruit", left: "芒果乾 100g", right: "草莓乾 100g"},
		{kind: "different", label: "tea-flavor", left: "烏龍茶 600ml", right: "綠茶 600ml"},
		{kind: "different", label: "coffee-roast", left: "咖啡豆 中焙 1kg", right: "咖啡豆 深焙 1kg"},
		{kind: "different", label: "cookie-flavor", left: "巧克力餅乾 300g", right: "奶油餅乾 300g"},
		{kind: "different", label: "formula-stage", left: "嬰兒奶粉 1號 900g", right: "嬰兒奶粉 2號 900g"},
		{kind: "different", label: "detergent-scent", left: "洗衣精 薰衣草 2L", right: "洗衣精 檸檬 2L"},
		{kind: "different", label: "dishsoap-scent", left: "洗碗精 500ml 蘋果香", right: "洗碗精 500ml 檸檬香"},
		{kind: "different", label: "vacuum-model", left: "Dyson V12 Detect Slim 吸塵器", right: "Dyson V15 Detect Absolute 吸塵器"},
		{kind: "different", label: "switch-color", left: "Nintendo Switch OLED 白色主機", right: "Nintendo Switch OLED 瑪利歐紅主機"},
		{kind: "different", label: "lego-model", left: "LEGO Technic Ferrari SF-24 42207", right: "LEGO Technic McLaren P1 42172"},
		{kind: "different", label: "sneaker-model", left: "Nike Air Force 1 白 US9", right: "Nike Dunk Low 白 US9"},
		{kind: "different", label: "ssd-capacity", left: "Samsung T7 Shield 1TB 外接SSD", right: "Samsung T7 Shield 2TB 外接SSD"},
		{kind: "different", label: "filter-size", left: "Hario V60 02 白色陶瓷濾杯", right: "Hario V60 01 白色陶瓷濾杯"},
		{kind: "different", label: "phone-accessory", left: "iPhone 16 Pro 手機保護殼", right: "iPhone 16 Pro 螢幕保護貼"},
		{kind: "different", label: "earbuds-model", left: "Apple AirPods Pro 2 USB-C", right: "Apple AirPods 4 ANC"},
	}
}
