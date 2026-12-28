package contentmatch

import (
	"math"
	"slices"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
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
	Hash    pdq.Hash
	Quality int16
}

type MatchHit struct {
	SamplesThrough int64
	Candidate      Candidate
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
	AccountID    int64
	Title        string
	Fingerprints []ImageFingerprint
}

type ContentHit struct {
	StoreID  int64
	Identity string
	Found    bool
	MatchHit
}

const minUsableQuality = 50

func usableFingerprints(fingerprints []ImageFingerprint) []ImageFingerprint {
	return slices.DeleteFunc(slices.Clone(fingerprints), func(f ImageFingerprint) bool { return f.Quality < minUsableQuality })
}

func withoutReleased(candidates []Candidate, releasedThrough int64) []Candidate {
	return slices.DeleteFunc(slices.Clone(candidates), func(c Candidate) bool { return c.SourceSeq <= releasedThrough })
}

func latestSource(candidates []Candidate) int64 {
	var latest int64
	for _, c := range candidates {
		latest = max(latest, c.SourceSeq)
	}
	return latest
}

func bestMatch(candidates []Candidate, fingerprints []ImageFingerprint, title string) (MatchHit, bool) {
	var best MatchHit
	found := false
	usable := usableFingerprints(fingerprints)
	for _, candidate := range candidates {
		if candidate.Quality < minUsableQuality {
			continue
		}
		distance := 257
		for _, fingerprint := range usable {
			distance = min(distance, pdq.Hamming(fingerprint.Hash, candidate.Fingerprint))
		}
		if distance < 0 || distance > maxReviewableDistance {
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
