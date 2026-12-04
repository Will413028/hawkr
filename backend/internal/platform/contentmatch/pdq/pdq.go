package pdq

import (
	"bytes"
	"encoding/hex"
	"errors"
	"image"
	"image/color"
	_ "image/jpeg"
	_ "image/png"
	"math"
	"math/bits"
)

type Hash [32]byte

type Dihedral [8]Hash

const (
	Original = iota
	Rotate90
	Rotate180
	Rotate270
	FlipX
	FlipY
	FlipPlus1
	FlipMinus1
)

var ErrInvalidImage = errors.New("pdq: invalid image dimensions or stride")

var ErrUnsupportedImage = errors.New("pdq: unsupported or malformed image")

var dctMatrix = func() [16][64]float32 {
	var matrix [16][64]float32
	for i := range matrix {
		for j := range matrix[i] {
			matrix[i][j] = float32(math.Sqrt(2.0/64.0) * math.Cos((math.Pi/2.0/64.0)*float64(i+1)*float64(2*j+1)))
		}
	}
	return matrix
}()

func (h Hash) String() string {
	return hex.EncodeToString(h[:])
}

func ParseHash(s string) (Hash, error) {
	var h Hash
	if len(s) != hex.EncodedLen(len(h)) {
		return h, errors.New("pdq: hash must contain 64 hexadecimal characters")
	}
	if _, err := hex.Decode(h[:], []byte(s)); err != nil {
		return Hash{}, errors.New("pdq: invalid hexadecimal hash")
	}
	return h, nil
}

func Hamming(a, b Hash) int {
	distance := 0
	for i := range a {
		distance += bits.OnesCount8(a[i] ^ b[i])
	}
	return distance
}

func HashRGB(pixels []byte, width, height, stride int) (Hash, int, error) {
	if !validLayout(width, height, stride, 3, len(pixels)) {
		return Hash{}, 0, ErrInvalidImage
	}
	luma := make([]float32, width*height)
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			i := y*stride + x*3
			red := float32(pixels[i]) * float32(0.299)
			green := float32(pixels[i+1]) * float32(0.587)
			blue := float32(pixels[i+2]) * float32(0.114)
			luma[y*width+x] = red + green + blue
		}
	}
	hash, quality, _ := hashLuma(luma, width, height)
	return hash, quality, nil
}

func HashLuma(pixels []float32, width, height, stride int) (Hash, int, error) {
	if !validLayout(width, height, stride, 1, len(pixels)) {
		return Hash{}, 0, ErrInvalidImage
	}
	luma := make([]float32, width*height)
	for y := 0; y < height; y++ {
		copy(luma[y*width:(y+1)*width], pixels[y*stride:y*stride+width])
	}
	hash, quality, _ := hashLuma(luma, width, height)
	return hash, quality, nil
}

func HashImage(img image.Image) (Hash, int, error) {
	luma, width, height, err := imageLuma(img)
	if err != nil {
		return Hash{}, 0, err
	}
	hash, quality, _ := hashLuma(luma, width, height)
	return hash, quality, nil
}

func HashBytes(data []byte) (Hash, int, error) {
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return Hash{}, 0, errors.Join(ErrUnsupportedImage, err)
	}
	return HashImage(img)
}

func DihedralBytes(data []byte) (Dihedral, int, error) {
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return Dihedral{}, 0, errors.Join(ErrUnsupportedImage, err)
	}
	return DihedralImage(img)
}

func DihedralRGB(pixels []byte, width, height, stride int) (Dihedral, int, error) {
	if !validLayout(width, height, stride, 3, len(pixels)) {
		return Dihedral{}, 0, ErrInvalidImage
	}
	luma := make([]float32, width*height)
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			i := y*stride + x*3
			red := float32(pixels[i]) * float32(0.299)
			green := float32(pixels[i+1]) * float32(0.587)
			blue := float32(pixels[i+2]) * float32(0.114)
			luma[y*width+x] = red + green + blue
		}
	}
	return dihedralLuma(luma, width, height)
}

func DihedralImage(img image.Image) (Dihedral, int, error) {
	luma, width, height, err := imageLuma(img)
	if err != nil {
		return Dihedral{}, 0, err
	}
	return dihedralLuma(luma, width, height)
}

func imageLuma(img image.Image) ([]float32, int, int, error) {
	if img == nil {
		return nil, 0, 0, ErrInvalidImage
	}
	bounds := img.Bounds()
	width := bounds.Dx()
	height := bounds.Dy()
	if !validLayout(width, height, width, 1, width*height) {
		return nil, 0, 0, ErrInvalidImage
	}
	luma := make([]float32, width*height)
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			pixel := color.NRGBAModel.Convert(img.At(bounds.Min.X+x, bounds.Min.Y+y)).(color.NRGBA)
			red := float32(pixel.R) * float32(0.299)
			green := float32(pixel.G) * float32(0.587)
			blue := float32(pixel.B) * float32(0.114)
			luma[y*width+x] = red + green + blue
		}
	}
	return luma, width, height, nil
}

func validLayout(width, height, stride, channels, length int) bool {
	maxInt := int(^uint(0) >> 1)
	if width < 5 || height < 5 || stride <= 0 || width > maxInt/channels || stride < width*channels {
		return false
	}
	rowSize := width * channels
	if height-1 > (maxInt-rowSize)/stride {
		return false
	}
	return length >= (height-1)*stride+rowSize
}

func hashLuma(luma []float32, width, height int) (Hash, int, [16][16]float32) {
	buffer := append([]float32(nil), luma...)
	scratch := make([]float32, len(buffer))
	windowAlongRows := (width + 127) / 128
	windowAlongCols := (height + 127) / 128
	for range 2 {
		boxAlongRows(buffer, scratch, height, width, windowAlongRows)
		boxAlongCols(scratch, buffer, height, width, windowAlongCols)
	}

	var downsampled [64 * 64]float32
	for y := 0; y < 64; y++ {
		inputY := int((float64(y) + 0.5) * float64(height) / 64.0)
		for x := 0; x < 64; x++ {
			inputX := int((float64(x) + 0.5) * float64(width) / 64.0)
			downsampled[y*64+x] = buffer[inputY*width+inputX]
		}
	}
	quality := imageQuality(&downsampled)
	dct := dct64To16(&downsampled)
	return hashDCT(dct), quality, dct
}

func dihedralLuma(luma []float32, width, height int) (Dihedral, int, error) {
	if width < 5 || height < 5 || len(luma) != width*height {
		return Dihedral{}, 0, ErrInvalidImage
	}
	_, quality, dct := hashLuma(luma, width, height)
	var hashes Dihedral
	for transform := range hashes {
		hashes[transform] = hashDCT(transformDCT(dct, transform))
	}
	return hashes, quality, nil
}

func boxAlongRows(input, output []float32, rows, cols, window int) {
	for y := 0; y < rows; y++ {
		box1D(input[y*cols:], output[y*cols:], cols, 1, window)
	}
}

func boxAlongCols(input, output []float32, rows, cols, window int) {
	for x := 0; x < cols; x++ {
		box1D(input[x:], output[x:], rows, cols, window)
	}
}

func box1D(input, output []float32, length, stride, window int) {
	halfWindow := (window + 2) / 2
	phase1 := halfWindow - 1
	phase2 := window - halfWindow + 1
	phase3 := length - window
	phase4 := halfWindow - 1
	left := 0
	right := 0
	out := 0
	currentWindow := 0
	sum := float32(0)
	for range phase1 {
		sum += input[right]
		currentWindow++
		right += stride
	}
	for range phase2 {
		sum += input[right]
		currentWindow++
		output[out] = sum / float32(currentWindow)
		right += stride
		out += stride
	}
	for range phase3 {
		sum += input[right]
		sum -= input[left]
		output[out] = sum / float32(currentWindow)
		left += stride
		right += stride
		out += stride
	}
	for range phase4 {
		sum -= input[left]
		currentWindow--
		output[out] = sum / float32(currentWindow)
		left += stride
		out += stride
	}
}

func dct64To16(input *[64 * 64]float32) [16][16]float32 {
	var intermediate [16][64]float32
	var output [16][16]float32
	for i := 0; i < 16; i++ {
		for j := 0; j < 64; j++ {
			sum := float32(0)
			for k := 0; k < 64; k++ {
				sum += dctMatrix[i][k] * input[k*64+j]
			}
			intermediate[i][j] = sum
		}
	}
	for i := 0; i < 16; i++ {
		for j := 0; j < 16; j++ {
			sum := float32(0)
			for k := 0; k < 64; k++ {
				sum += intermediate[i][k] * dctMatrix[j][k]
			}
			output[i][j] = sum
		}
	}
	return output
}

func imageQuality(pixels *[64 * 64]float32) int {
	gradientSum := 0
	for y := 0; y < 63; y++ {
		for x := 0; x < 64; x++ {
			delta := int(((pixels[y*64+x] - pixels[(y+1)*64+x]) * 100) / 255)
			if delta < 0 {
				delta = -delta
			}
			gradientSum += delta
		}
	}
	for y := 0; y < 64; y++ {
		for x := 0; x < 63; x++ {
			delta := int(((pixels[y*64+x] - pixels[y*64+x+1]) * 100) / 255)
			if delta < 0 {
				delta = -delta
			}
			gradientSum += delta
		}
	}
	quality := gradientSum / 90
	if quality > 100 {
		return 100
	}
	return quality
}

func hashDCT(dct [16][16]float32) Hash {
	values := make([]float32, 0, 256)
	for i := range dct {
		values = append(values, dct[i][:]...)
	}
	median := torbenMedian(values)
	var hash Hash
	for i := range dct {
		for j := range dct[i] {
			if dct[i][j] > median {
				setHashBit(&hash, i*16+j)
			}
		}
	}
	return hash
}

func torbenMedian(values []float32) float32 {
	minimum := values[0]
	maximum := values[0]
	for _, value := range values[1:] {
		if value < minimum {
			minimum = value
		}
		if value > maximum {
			maximum = value
		}
	}
	less := 0
	equal := 0
	maxLess := minimum
	minGreater := maximum
	guess := minimum
	for {
		guess = (minimum + maximum) / 2
		less = 0
		greater := 0
		equal = 0
		maxLess = minimum
		minGreater = maximum
		for _, value := range values {
			if value < guess {
				less++
				if value > maxLess {
					maxLess = value
				}
			} else if value > guess {
				greater++
				if value < minGreater {
					minGreater = value
				}
			} else {
				equal++
			}
		}
		if less <= (len(values)+1)/2 && greater <= (len(values)+1)/2 {
			break
		}
		if less > greater {
			maximum = maxLess
		} else {
			minimum = minGreater
		}
	}
	if less >= (len(values)+1)/2 {
		return maxLess
	}
	if less+equal >= (len(values)+1)/2 {
		return guess
	}
	return minGreater
}

func setHashBit(hash *Hash, bit int) {
	wordFromLeft := 15 - bit/16
	wordBit := bit % 16
	byteIndex := wordFromLeft * 2
	if wordBit < 8 {
		byteIndex++
	} else {
		wordBit -= 8
	}
	hash[byteIndex] |= 1 << wordBit
}

func transformDCT(input [16][16]float32, transform int) [16][16]float32 {
	var output [16][16]float32
	for i := 0; i < 16; i++ {
		for j := 0; j < 16; j++ {
			value := input[i][j]
			switch transform {
			case Rotate90:
				if j&1 == 0 {
					value = -value
				}
				output[j][i] = value
			case Rotate180:
				if (i+j)&1 == 1 {
					value = -value
				}
				output[i][j] = value
			case Rotate270:
				if i&1 == 0 {
					value = -value
				}
				output[j][i] = value
			case FlipX:
				if i&1 == 0 {
					value = -value
				}
				output[i][j] = value
			case FlipY:
				if j&1 == 0 {
					value = -value
				}
				output[i][j] = value
			case FlipPlus1:
				output[j][i] = value
			case FlipMinus1:
				if (i+j)&1 == 1 {
					value = -value
				}
				output[j][i] = value
			default:
				output[i][j] = value
			}
		}
	}
	return output
}
