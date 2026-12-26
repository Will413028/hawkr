package contentmatch

import (
	"math"

	"github.com/Will413028/hawkr/backend/internal/platform/contentmatch/pdq"
	"github.com/Will413028/hawkr/backend/internal/platform/contentmatch/textsim"
)

type MatchConfidence string

const (
	MatchConfidenceNone MatchConfidence = "NONE"
	MatchConfidenceLow  MatchConfidence = "LOW"
	MatchConfidenceHigh MatchConfidence = "HIGH"
)

type ImageFingerprint struct {
	Hash    pdq.Hash
	Quality int16
}

type MatchHit struct {
	Candidate    Candidate
	PDQDistance  int16
	TitleJaccard float64
	Confidence   MatchConfidence
}

func Classify(pdqDistance int16, titleJaccard float64) MatchConfidence {
	if pdqDistance < 0 || pdqDistance > 256 || math.IsNaN(titleJaccard) || titleJaccard < 0 || titleJaccard > 1 {
		return MatchConfidenceNone
	}
	if pdqDistance <= 17 {
		return MatchConfidenceHigh
	}
	if pdqDistance <= 31 && titleJaccard >= 0.50 {
		return MatchConfidenceLow
	}
	return MatchConfidenceNone
}

type ContentHit struct {
	StoreID  int64
	Identity string
	MatchHit
}

func BestMatch(candidates []Candidate, fingerprints []ImageFingerprint, title string) (MatchHit, bool) {
	var best MatchHit
	found := false
	for _, fingerprint := range fingerprints {
		if fingerprint.Quality <= 49 {
			continue
		}
		for _, candidate := range candidates {
			if candidate.Quality <= 49 {
				continue
			}
			distance := pdq.Hamming(fingerprint.Hash, candidate.Fingerprint)
			if distance < 0 || distance > 256 {
				continue
			}
			pdqDistance := int16(distance)
			similarity := textsim.Similarity(title, candidate.Title)
			confidence := Classify(pdqDistance, similarity)
			if confidence == MatchConfidenceNone {
				continue
			}
			hit := MatchHit{Candidate: candidate, PDQDistance: pdqDistance, TitleJaccard: similarity, Confidence: confidence}
			if !found || betterHit(hit, best) {
				best = hit
				found = true
			}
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
