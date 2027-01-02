package contentaction

import (
	"errors"
	"slices"
	"time"

	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/pdq"
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
)

type Takedown struct {
	MeasureID            ids.MeasureID
	DerivedFromMeasureID *ids.MeasureID
	StoreID              ids.StoreID
	BuyerID              ids.BuyerID
	AccountID            ids.AccountID
	PrimaryCategory      policy.Category
	OccurredAt           time.Time
	EndsAt               *time.Time
	Contents             []contentkind.ContentRef
	EvidenceSnapshots    map[contentkind.ContentRef]contentkind.EvidenceSnapshotRef
	SeenIdentities       map[contentkind.ContentRef]string
}

type Release struct {
	MeasureID         ids.MeasureID
	Contents          []contentkind.ContentRef
	EvidenceSnapshots map[contentkind.ContentRef]contentkind.EvidenceSnapshotRef
}

type ReviewOpening struct {
	ReviewID          ids.MatchReviewID
	StoreID           ids.StoreID
	Content           contentkind.ContentRef
	EvidenceSnapshots map[contentkind.ContentRef]contentkind.EvidenceSnapshotRef
}

type ReviewClosing struct {
	ReviewID       ids.MatchReviewID
	StoreID        ids.StoreID
	Content        contentkind.ContentRef
	ContentAllowed bool
	EvidenceRef    *contentkind.EvidenceSnapshotRef
}

type OrderCapture struct {
	AuthorityOrderID ids.AuthorityOrderID
	AccountID        ids.AccountID
	StoreID          *ids.StoreID
	ProductIDs       []ids.ProductID
	HoldUntil        time.Time
}

type OrderHold struct {
	AuthorityOrderID ids.AuthorityOrderID
	HoldUntil        time.Time
	ProductIDs       []ids.ProductID
}

var (
	ErrContentChanged        = errors.New("contentaction: the content changed since it was viewed")
	ErrImageChoiceRequired   = errors.New("contentaction: a choice of violating images is required")
	ErrImageChoiceNotAllowed = errors.New("contentaction: the content has no images to choose from")
	ErrImageNotInContent     = errors.New("contentaction: a chosen image does not belong to the content")
	ErrImageRepeated         = errors.New("contentaction: an image was chosen twice")
)

type ContentChangedError struct {
	Content contentkind.ContentRef
}

func (e *ContentChangedError) Error() string {
	return ErrContentChanged.Error() + ": " + string(e.Content.Kind) + " " + e.Content.ID.String()
}

func (e *ContentChangedError) Unwrap() error { return ErrContentChanged }

type ImageChoice struct {
	AssetIDs []ids.AssetID
}

func (c *ImageChoice) Select(available []ids.AssetID) (map[ids.AssetID]bool, error) {
	if len(available) == 0 {
		if c != nil {
			return nil, ErrImageChoiceNotAllowed
		}
		return nil, nil
	}
	if c == nil {
		return nil, ErrImageChoiceRequired
	}
	chosen := make(map[ids.AssetID]bool, len(c.AssetIDs))
	for _, id := range c.AssetIDs {
		if !slices.Contains(available, id) {
			return nil, ErrImageNotInContent
		}
		if chosen[id] {
			return nil, ErrImageRepeated
		}
		chosen[id] = true
	}
	return chosen, nil
}

type ContentImage struct {
	AssetID          ids.AssetID
	ObjectKey        string
	Alt              string
	RepostDetectable bool
	Fingerprint      pdq.Hash
}

type ImagePrint struct {
	AssetID       ids.AssetID
	SecureAssetID ids.AssetID
	Fingerprint   pdq.Hash
	Detectable    bool
}

type CurrentContent struct {
	StoreID  ids.StoreID
	Identity string
	Images   []ContentImage
}

type SampleRegistration struct {
	MeasureID            ids.MeasureID
	DerivedFromMeasureID *ids.MeasureID
	StoreID              ids.StoreID
	AccountID            ids.AccountID
	PrimaryCategory      policy.Category
	OccurredAt           time.Time
	EndsAt               *time.Time
	Content              contentkind.ContentRef
	Snapshot             contentkind.EvidenceSnapshotRef
	Choice               *ImageChoice
	Reconfirmed          bool
}

func (r SampleRegistration) RootMeasureID() ids.MeasureID {
	if r.DerivedFromMeasureID != nil {
		return *r.DerivedFromMeasureID
	}
	return r.MeasureID
}
