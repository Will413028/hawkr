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

func TestSimilarityEmptyTitles(t *testing.T) {
	if got := Similarity("!!!　", ""); got != 0 {
		t.Fatalf("Similarity() for empty normalized titles = %v, want 0", got)
	}
	if got := Similarity("商品", ""); got != 0 {
		t.Fatalf("Similarity() with one empty normalized title = %v, want 0", got)
	}
}
