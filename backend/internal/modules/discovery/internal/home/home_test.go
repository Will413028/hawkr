package home

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/Will413028/hawkr/backend/internal/modules/discovery/internal/model"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

type fakeCollections struct {
	exists bool
	calls  int
}

func (f *fakeCollections) CollectionExists(context.Context, ids.CollectionID) (bool, error) {
	f.calls++
	return f.exists, nil
}

func TestNormalizeTrimsLocalizedTextAndAssignsPositions(t *testing.T) {
	f := &fakeCollections{}
	s := &Service{d: Deps{Collections: f}}
	blocks, err := s.normalize(context.Background(), []model.HomeBlockInput{
		{Kind: model.HomeBlockRecommendedSellers, TitleZhTW: " 店家 ", TitleEn: " shops ", IntroZhTW: " 介紹 ", IntroEn: " intro "},
		{Kind: model.HomeBlockPosts, TitleZhTW: "動態", TitleEn: "posts"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(blocks) != 2 || blocks[0].Position != 1 || blocks[0].TitleZhTW != "店家" || blocks[0].TitleEn != "shops" || blocks[0].IntroZhTW != "介紹" || blocks[0].IntroEn != "intro" || blocks[1].Position != 2 {
		t.Fatalf("normalized blocks = %+v", blocks)
	}
}

func TestNormalizeRejectsMoreThanTwentyBlocks(t *testing.T) {
	s := &Service{d: Deps{Collections: &fakeCollections{}}}
	input := make([]model.HomeBlockInput, model.MaxHomeBlocks+1)
	for i := range input {
		input[i] = model.HomeBlockInput{Kind: model.HomeBlockPosts, TitleZhTW: "動態", TitleEn: "posts"}
	}
	_, err := s.normalize(context.Background(), input)
	var bad *LayoutInputError
	ok := errors.As(err, &bad)
	if !ok || bad.Index != -1 || bad.Field != "blocks" {
		t.Fatalf("too many blocks error = %#v", err)
	}
}

func TestNormalizeReportsMissingCollectionAtItsBlockField(t *testing.T) {
	f := &fakeCollections{exists: false}
	s := &Service{d: Deps{Collections: f}}
	id := ids.MustParse[ids.CollectionID]("01a21100-0000-7000-8000-000000000101")
	input := []model.HomeBlockInput{
		{Kind: model.HomeBlockPosts, TitleZhTW: "動態", TitleEn: "posts"},
		{Kind: model.HomeBlockCollection, CollectionID: &id, TitleZhTW: "推薦", TitleEn: "picks"},
	}
	_, err := s.normalize(context.Background(), input)
	var bad *LayoutInputError
	ok := errors.As(err, &bad)
	if !ok || bad.Index != 1 || bad.Field != "collection_id" || f.calls != 1 {
		t.Fatalf("missing collection error = %#v, calls=%d", err, f.calls)
	}
}

func TestNormalizeRejectsBlankTitleAndOverlongIntro(t *testing.T) {
	s := &Service{d: Deps{Collections: &fakeCollections{}}}
	for _, tc := range []struct {
		input model.HomeBlockInput
		field string
	}{
		{input: model.HomeBlockInput{Kind: model.HomeBlockPosts, TitleZhTW: "　", TitleEn: "posts"}, field: "title_zh_tw"},
		{input: model.HomeBlockInput{Kind: model.HomeBlockPosts, TitleZhTW: "動態", TitleEn: "posts", IntroEn: strings.Repeat("x", model.MaxHomeBlockTextRunes+1)}, field: "intro_en"},
	} {
		_, err := s.normalize(context.Background(), []model.HomeBlockInput{tc.input})
		var bad *LayoutInputError
		ok := errors.As(err, &bad)
		if !ok || bad.Index != 0 || bad.Field != tc.field {
			t.Errorf("field %s error = %#v", tc.field, err)
		}
	}
}
