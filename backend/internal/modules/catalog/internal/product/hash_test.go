package product

import (
	"errors"
	"slices"
	"testing"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/catalog/internal/model"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

func baseInput() model.ProductInput {
	return model.ProductInput{
		Title: "山藥", CategoryID: ids.New[ids.CategoryID](uuid.NewV7), Hashtags: []string{"#a"},
		Gallery: []model.Image{{Token: "t1"}},
		Skus:    []model.SkuInput{{Currency: "TWD", Price: 100, StockQty: 3}},
	}
}

func TestLikePatternEscapesWildcards(t *testing.T) {
	t.Parallel()
	for in, want := range map[string]string{
		"":         "",
		"   ":      "",
		" 蘋果 ":     "%蘋果%",
		"100%":     `%100\%%`,
		"a_b":      `%a\_b%`,
		`back\\sl`: `%back\\\\sl%`,
	} {
		if got := likePattern(in); got != want {
			t.Errorf("likePattern(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestLowStockThresholdRange(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		v  int32
		ok bool
	}{{-1, false}, {0, true}, {9999, true}, {10000, false}} {
		in := baseInput()
		in.LowStockThreshold = &c.v
		_, err := prepare(in)
		if (err == nil) != c.ok {
			t.Errorf("threshold %d: err = %v, want ok=%v", c.v, err, c.ok)
		}
	}
}

func TestFilterHashtagsNormalizesAndDeduplicates(t *testing.T) {
	t.Parallel()
	got, err := filterHashtags([]string{"#tea", "tea", "Tea", "coffee"})
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"tea", "coffee"}; !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	if got, err := filterHashtags(nil); err != nil || len(got) != 0 {
		t.Fatalf("no filter: %v, %v", got, err)
	}
	if _, err := filterHashtags([]string{"bad tag!"}); !errors.Is(err, model.ErrInvalidInput) {
		t.Fatalf("an invalid name is a client error: %v", err)
	}
}
