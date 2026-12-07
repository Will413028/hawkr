package contentmatch

import (
	"math"
	"testing"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/contentmatch/pdq"
)

func TestValidContentKind(t *testing.T) {
	for _, kind := range []contentkind.Kind{contentkind.Product, contentkind.Post} {
		if !validContentKind(kind) {
			t.Errorf("%s is not valid", kind)
		}
	}
	for _, kind := range []contentkind.Kind{contentkind.Comment, contentkind.ChatMessage, ""} {
		if validContentKind(kind) {
			t.Errorf("%s is valid", kind)
		}
	}
}

func TestClassify(t *testing.T) {
	tests := []struct {
		name         string
		distance     int16
		titleJaccard float64
		want         MatchConfidence
	}{
		{name: "high inclusive boundary", distance: 17, titleJaccard: 0, want: MatchConfidenceHigh},
		{name: "low lower boundary", distance: 18, titleJaccard: 0.5, want: MatchConfidenceLow},
		{name: "low upper boundary", distance: 31, titleJaccard: 1, want: MatchConfidenceLow},
		{name: "low title below threshold", distance: 18, titleJaccard: 0.49, want: MatchConfidenceNone},
		{name: "distance above threshold", distance: 32, titleJaccard: 1, want: MatchConfidenceNone},
		{name: "negative distance", distance: -1, titleJaccard: 1, want: MatchConfidenceNone},
		{name: "distance above PDQ range", distance: 257, titleJaccard: 1, want: MatchConfidenceNone},
		{name: "NaN title", distance: 18, titleJaccard: math.NaN(), want: MatchConfidenceNone},
		{name: "negative title", distance: 18, titleJaccard: -0.1, want: MatchConfidenceNone},
		{name: "title above range", distance: 18, titleJaccard: 1.1, want: MatchConfidenceNone},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Classify(tt.distance, tt.titleJaccard); got != tt.want {
				t.Fatalf("Classify(%d, %v) = %q, want %q", tt.distance, tt.titleJaccard, got, tt.want)
			}
		})
	}
}

func TestBestMatchSkipsLowQuality(t *testing.T) {
	goodFingerprint := ImageFingerprint{Quality: 80}
	badFingerprint := ImageFingerprint{Quality: 49}
	candidate := Candidate{ID: uuid.UUID{1}, Fingerprint: goodFingerprint.Hash, Quality: 80, Title: "same title"}
	badCandidate := Candidate{ID: uuid.UUID{2}, Fingerprint: goodFingerprint.Hash, Quality: 49, Title: "same title"}
	if hit, ok := BestMatch([]Candidate{candidate}, []ImageFingerprint{badFingerprint}, "same title"); ok {
		t.Fatalf("low quality fingerprint produced hit: %+v", hit)
	}
	if hit, ok := BestMatch([]Candidate{badCandidate}, []ImageFingerprint{goodFingerprint}, "same title"); ok {
		t.Fatalf("low quality candidate produced hit: %+v", hit)
	}
}

func TestBestMatchTieBreakers(t *testing.T) {
	var base pdq.Hash
	var distance18 pdq.Hash
	distance18[0] = 0xff
	distance18[1] = 0xff
	distance18[2] = 0x03
	var distance19 pdq.Hash
	distance19[0] = 0xff
	distance19[1] = 0xff
	distance19[2] = 0x07

	candidates := []Candidate{
		{ID: uuid.UUID{4}, Fingerprint: distance19, Quality: 80, Title: "ab"},
		{ID: uuid.UUID{3}, Fingerprint: distance18, Quality: 80, Title: "abc"},
		{ID: uuid.UUID{2}, Fingerprint: distance18, Quality: 80, Title: "ab"},
		{ID: uuid.UUID{1}, Fingerprint: distance18, Quality: 80, Title: "ab"},
	}
	hit, ok := BestMatch(candidates, []ImageFingerprint{{Hash: base, Quality: 80}}, "ab")
	if !ok {
		t.Fatal("BestMatch returned no hit")
	}
	if hit.Candidate.ID != (uuid.UUID{1}) || hit.PDQDistance != 18 || hit.TitleJaccard != 1 || hit.Confidence != MatchConfidenceLow {
		t.Fatalf("BestMatch = %+v, want lexicographically smallest ID among lowest distance and highest similarity", hit)
	}
}

func TestBestMatchHighConfidenceOutranksLowConfidence(t *testing.T) {
	var zero pdq.Hash
	var highDistance pdq.Hash
	highDistance[0] = 0x01
	var lowDistance pdq.Hash
	lowDistance[0] = 0xff
	lowDistance[1] = 0xff
	lowDistance[2] = 0x03
	low := Candidate{ID: uuid.UUID{1}, Fingerprint: lowDistance, Quality: 80, Title: "ab"}
	high := Candidate{ID: uuid.UUID{2}, Fingerprint: highDistance, Quality: 80, Title: "unrelated"}
	hit, ok := BestMatch([]Candidate{low, high}, []ImageFingerprint{{Hash: zero, Quality: 80}}, "ab")
	if !ok || hit.Candidate.ID != high.ID || hit.Confidence != MatchConfidenceHigh {
		t.Fatalf("BestMatch = %+v, %t; want high confidence candidate", hit, ok)
	}
}
