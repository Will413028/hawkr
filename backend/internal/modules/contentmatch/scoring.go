package contentmatch

import (
	"math"
	"slices"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/pdq"
	"github.com/Will413028/hawkr/backend/internal/platform/textsim"
)

type MatchConfidence string

const (
	maxHighDistance       = 17
	maxReviewableDistance = 31
)

const (
	MatchConfidenceNone MatchConfidence = "NONE"
	MatchConfidenceLow  MatchConfidence = "LOW"
	MatchConfidenceHigh MatchConfidence = "HIGH"
)

type ImageFingerprint struct {
	AssetID ids.AssetID
	Hash    pdq.Hash
	Quality int16
}

type MatchHit struct {
	Candidate      Candidate
	ContentAssetID ids.AssetID
	PDQDistance    int16
	TitleJaccard   float64
	Confidence     MatchConfidence
}

func Classify(pdqDistance int16, titleJaccard float64) MatchConfidence {
	if pdqDistance < 0 || pdqDistance > 256 || math.IsNaN(titleJaccard) || titleJaccard < 0 || titleJaccard > 1 {
		return MatchConfidenceNone
	}
	if pdqDistance <= maxHighDistance {
		return MatchConfidenceHigh
	}
	if pdqDistance <= maxReviewableDistance && titleJaccard >= 0.50 {
		return MatchConfidenceLow
	}
	return MatchConfidenceNone
}

type Content struct {
	Kind         contentkind.Kind
	ID           uuid.UUID
	Identity     string
	AccountID    ids.AccountID
	Title        string
	Fingerprints []ImageFingerprint
}

type ContentHit struct {
	StoreID  ids.StoreID
	Identity string
	Found    bool
	MatchHit
}

func usableFingerprints(fingerprints []ImageFingerprint) []ImageFingerprint {
	return slices.DeleteFunc(slices.Clone(fingerprints), func(f ImageFingerprint) bool { return f.Quality < pdq.MinUsableQuality })
}

func SameImage(a, b pdq.Hash) bool { return pdq.Hamming(a, b) <= maxHighDistance }

func withoutReleased(candidates []Candidate, released []ids.BankEntryID) []Candidate {
	covered := make(map[ids.BankEntryID]bool, len(released))
	for _, id := range released {
		covered[id] = true
	}
	return slices.DeleteFunc(slices.Clone(candidates), func(c Candidate) bool { return covered[c.ID] })
}

func withinReview(candidates []Candidate, fingerprints []ImageFingerprint) []MatchHit {
	usable := usableFingerprints(fingerprints)
	var near []MatchHit
	for _, candidate := range candidates {
		if candidate.Quality < pdq.MinUsableQuality {
			continue
		}
		distance, asset := maxReviewableDistance+1, ids.AssetID{}
		for _, fingerprint := range usable {
			if d := pdq.Hamming(fingerprint.Hash, candidate.Fingerprint); d < distance {
				distance, asset = d, fingerprint.AssetID
			}
		}
		if distance <= maxReviewableDistance {
			near = append(near, MatchHit{Candidate: candidate, ContentAssetID: asset, PDQDistance: int16(distance)})
		}
	}
	return near
}

func closest(near []MatchHit) int16 {
	distance := int16(maxReviewableDistance + 1)
	for _, hit := range near {
		distance = min(distance, hit.PDQDistance)
	}
	return distance
}

func decidedByTitle(near []MatchHit) []MatchHit {
	distance := closest(near)
	if distance > maxHighDistance {
		return near
	}
	return slices.DeleteFunc(slices.Clone(near), func(hit MatchHit) bool { return hit.PDQDistance != distance })
}

func bestMatch(contenders []MatchHit, title string) (MatchHit, bool) {
	var best MatchHit
	found := false
	content := textsim.Prepare(title)
	similarities := map[string]float64{}
	for _, hit := range contenders {
		similarity, ok := similarities[hit.Candidate.Title]
		if !ok {
			similarity = content.Similarity(textsim.Prepare(hit.Candidate.Title))
			similarities[hit.Candidate.Title] = similarity
		}
		hit.TitleJaccard, hit.Confidence = similarity, Classify(hit.PDQDistance, similarity)
		if hit.Confidence == MatchConfidenceNone {
			continue
		}
		if !found || betterHit(hit, best) {
			best, found = hit, true
		}
	}
	return best, found
}

func betterHit(candidate, current MatchHit) bool {
	if candidate.Confidence != current.Confidence {
		return candidate.Confidence == MatchConfidenceHigh
	}
	if candidate.PDQDistance != current.PDQDistance {
		return candidate.PDQDistance < current.PDQDistance
	}
	if candidate.TitleJaccard != current.TitleJaccard {
		return candidate.TitleJaccard > current.TitleJaccard
	}
	return candidate.Candidate.ID.String() < current.Candidate.ID.String()
}
