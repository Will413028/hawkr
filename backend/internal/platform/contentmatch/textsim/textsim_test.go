package textsim

import "testing"

func TestSimilarityNormalizesCompatibilityPunctuationAndCase(t *testing.T) {
	got := Similarity("ＡＢＣ 商品！", "abc商品")
	if got != 1 {
		t.Fatalf("Similarity() = %v, want 1", got)
	}
}

func TestSimilarityUsesCharacterBigramJaccard(t *testing.T) {
	got := Similarity("蘋果手機殼", "蘋果手機套")
	want := 3.0 / 5.0
	if got != want {
		t.Fatalf("Similarity() = %v, want %v", got, want)
	}
}

func TestSimilarityTitlesShorterThanTwoRunes(t *testing.T) {
	if got := Similarity("一", "一"); got != 1 {
		t.Fatalf("Similarity() for matching one-rune titles = %v, want 1", got)
	}
	if got := Similarity("一", "二"); got != 0 {
		t.Fatalf("Similarity() for different one-rune titles = %v, want 0", got)
	}
	if got := Similarity("商品", ""); got != 0 {
		t.Fatalf("Similarity() with one empty normalized title = %v, want 0", got)
	}
	if got := Similarity("!!!　", ""); got != 1 {
		t.Fatalf("Similarity() for matching empty normalized titles = %v, want 1", got)
	}
}

func TestNormalizeStripsUnicodeSymbolsAndEmoji(t *testing.T) {
	got := string(normalize("★限時★蘋果手機殼🔥"))
	if got != "限時蘋果手機殼" {
		t.Fatalf("normalize() = %q, want %q", got, "限時蘋果手機殼")
	}
}
