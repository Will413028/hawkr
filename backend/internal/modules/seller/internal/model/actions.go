package model

import "github.com/Will413028/hawkr/backend/internal/platform/contentaction"

func (e MeasureCreated) Takedown() contentaction.Takedown {
	return contentaction.Takedown{
		MeasureID: e.MeasureID, DerivedFromMeasureID: e.DerivedFromMeasureID, StoreID: e.StoreID, AccountID: e.AccountID,
		PrimaryCategory: e.PrimaryCategory, OccurredAt: e.OccurredAt, EndsAt: e.EndsAt, Contents: e.Contents, EvidenceSnapshots: e.EvidenceSnapshots,
	}
}

func (e MeasureRevoked) Release() contentaction.Release {
	return contentaction.Release{MeasureID: e.MeasureID, Contents: e.Contents, EvidenceSnapshots: e.EvidenceSnapshots}
}

func (e MatchReviewOpened) Opening() contentaction.ReviewOpening {
	return contentaction.ReviewOpening{ReviewID: e.ReviewID, StoreID: e.StoreID, Content: e.Content, EvidenceSnapshots: e.EvidenceSnapshots}
}

func (e MatchReviewClosed) Closing() contentaction.ReviewClosing {
	return contentaction.ReviewClosing{
		ReviewID: e.ReviewID, StoreID: e.StoreID, Content: e.Content,
		ContentAllowed: e.Status == MatchReviewReleased || e.Status == MatchReviewVoided, EvidenceRef: e.EvidenceRef,
	}
}

func (e AuthorityOrderTargetsRecorded) Capture() contentaction.OrderCapture {
	return contentaction.OrderCapture{OrderID: e.OrderID, AccountID: e.AccountID, StoreID: e.StoreID, ProductIDs: e.ProductIDs, HoldUntil: e.HoldUntil}
}

func (e AuthorityOrderHoldExtended) Hold() contentaction.OrderHold {
	return contentaction.OrderHold{OrderID: e.OrderID, HoldUntil: e.HoldUntil, ProductIDs: e.ProductIDs}
}
