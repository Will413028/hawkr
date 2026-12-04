package pdq

import (
	"bufio"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

type referenceVector struct {
	name    string
	hash    Hash
	quality int
}

func referenceData(t *testing.T) ([]referenceVector, map[string]Hash) {
	t.Helper()

	f, err := os.Open(filepath.Join("testdata", "expected.txt"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := f.Close(); err != nil {
			t.Errorf("close expected vectors: %v", err)
		}
	})

	var vectors []referenceVector
	var dihedral map[string]Hash
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := scanner.Text()
		if strings.Contains(line, "orig=") {
			fields := strings.Split(line, ",")
			dihedral = make(map[string]Hash, 8)
			for _, field := range fields {
				pair := strings.SplitN(field, "=", 2)
				if len(pair) != 2 {
					continue
				}
				switch pair[0] {
				case "orig", "rot90", "rot180", "rot270", "flipx", "flipy", "flipp", "flipm":
					h, err := ParseHash(pair[1])
					if err != nil {
						t.Fatal(err)
					}
					dihedral[pair[0]] = h
				}
			}
			continue
		}
		fields := strings.Split(line, ",")
		if len(fields) != 3 {
			t.Fatalf("unexpected expected output line %q", line)
		}
		h, err := ParseHash(fields[0])
		if err != nil {
			t.Fatal(err)
		}
		quality, err := strconv.Atoi(fields[1])
		if err != nil {
			t.Fatal(err)
		}
		vectors = append(vectors, referenceVector{name: filepath.Base(fields[2]), hash: h, quality: quality})
	}
	if err := scanner.Err(); err != nil {
		t.Fatal(err)
	}
	if len(vectors) != 8 || len(dihedral) != 8 {
		t.Fatalf("expected 8 image vectors and 8 dihedral hashes, got %d and %d", len(vectors), len(dihedral))
	}
	return vectors, dihedral
}

func TestReferenceVectors(t *testing.T) {
	vectors, _ := referenceData(t)
	for _, vector := range vectors {
		t.Run(vector.name, func(t *testing.T) {
			data, err := os.ReadFile(filepath.Join("testdata", vector.name))
			if err != nil {
				t.Fatal(err)
			}
			got, quality, err := HashBytes(data)
			if err != nil {
				t.Fatal(err)
			}
			if quality < 80 {
				t.Fatalf("quality = %d, want >= 80", quality)
			}
			if distance := Hamming(got, vector.hash); distance > 10 {
				t.Fatalf("reference Hamming distance = %d, want <= 10", distance)
			}
		})
	}
}

func TestDihedralReference(t *testing.T) {
	vectors, expectedDihedral := referenceData(t)
	data, err := os.ReadFile(filepath.Join("testdata", vectors[0].name))
	if err != nil {
		t.Fatal(err)
	}
	got, quality, err := DihedralBytes(data)
	if err != nil {
		t.Fatal(err)
	}
	if quality < 80 {
		t.Fatalf("quality = %d, want >= 80", quality)
	}
	for _, transform := range []struct {
		name  string
		index int
	}{
		{name: "orig", index: Original},
		{name: "rot90", index: Rotate90},
		{name: "rot180", index: Rotate180},
		{name: "rot270", index: Rotate270},
		{name: "flipx", index: FlipX},
		{name: "flipy", index: FlipY},
		{name: "flipp", index: FlipPlus1},
		{name: "flipm", index: FlipMinus1},
	} {
		if distance := Hamming(got[transform.index], expectedDihedral[transform.name]); distance > 10 {
			t.Errorf("%s C++ dihedral Hamming distance = %d, want <= 10", transform.name, distance)
		}
	}
}

func TestHashStringRoundTrip(t *testing.T) {
	const expected = "d8f8f0cee0f4a84f0637022a078f67f0b36e2ed596621e1d33e6339c4e9c9b22"
	h, err := ParseHash(expected)
	if err != nil {
		t.Fatal(err)
	}
	if got := h.String(); got != expected {
		t.Fatalf("String() = %q, want %q", got, expected)
	}
	if distance := Hamming(h, h); distance != 0 {
		t.Fatalf("Hamming(hash, hash) = %d, want 0", distance)
	}
}

func TestRGBAndLumaBuffersMatchImageInput(t *testing.T) {
	const width = 80
	const height = 64
	const stride = width*3 + 7
	pixels := make([]byte, stride*height)
	luma := make([]float32, width*height)
	img := image.NewNRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			r := uint8((x*3 + y*5) % 256)
			g := uint8((x*7 + y*11) % 256)
			b := uint8((x*13 + y*17) % 256)
			i := y*stride + x*3
			pixels[i], pixels[i+1], pixels[i+2] = r, g, b
			img.SetNRGBA(x, y, color.NRGBA{R: r, G: g, B: b, A: 255})
			luma[y*width+x] = float32(r)*float32(0.299) + float32(g)*float32(0.587) + float32(b)*float32(0.114)
		}
	}
	rgbHash, rgbQuality, err := HashRGB(pixels, width, height, stride)
	if err != nil {
		t.Fatal(err)
	}
	lumaHash, lumaQuality, err := HashLuma(luma, width, height, width)
	if err != nil {
		t.Fatal(err)
	}
	imageHash, imageQuality, err := HashImage(img)
	if err != nil {
		t.Fatal(err)
	}
	if rgbHash != lumaHash || rgbHash != imageHash {
		t.Fatalf("RGB, luma, and image hashes differ: %s, %s, %s", rgbHash, lumaHash, imageHash)
	}
	if rgbQuality != lumaQuality || rgbQuality != imageQuality {
		t.Fatalf("RGB, luma, and image qualities differ: %d, %d, %d", rgbQuality, lumaQuality, imageQuality)
	}
}

func TestInvalidBufferLayout(t *testing.T) {
	if _, _, err := HashRGB(make([]byte, 12), 5, 5, 15); err == nil {
		t.Fatal("HashRGB accepted a short buffer")
	}
	if _, _, err := HashLuma(make([]float32, 24), 5, 5, 4); err == nil {
		t.Fatal("HashLuma accepted a short row stride")
	}
}
