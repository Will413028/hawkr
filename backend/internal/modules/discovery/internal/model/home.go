package model

import (
	"errors"

	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

type HomeBlockKind string

const (
	HomeBlockCollection         HomeBlockKind = "COLLECTION"
	HomeBlockRecommendedSellers HomeBlockKind = "RECOMMENDED_SELLERS"
	HomeBlockPosts              HomeBlockKind = "POSTS"
	MaxHomeBlocks                             = 20
	MaxHomeBlockTextRunes                     = 100
)

func (k HomeBlockKind) Valid() bool {
	return k == HomeBlockCollection || k == HomeBlockRecommendedSellers || k == HomeBlockPosts
}

var (
	ErrHomeLayoutVersionConflict = errors.New("discovery: home layout version conflict")
)

type HomeBlockInput struct {
	Kind         HomeBlockKind
	CollectionID *ids.CollectionID
	TitleZhTW    string
	TitleEn      string
	IntroZhTW    string
	IntroEn      string
}

type HomeBlock struct {
	Position     int32
	Kind         HomeBlockKind
	CollectionID *ids.CollectionID
	TitleZhTW    string
	TitleEn      string
	IntroZhTW    string
	IntroEn      string
}

type HomeLayout struct {
	Version int64
	Blocks  []HomeBlock
}
