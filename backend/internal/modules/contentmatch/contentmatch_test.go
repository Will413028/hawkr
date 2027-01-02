package contentmatch

import (
	"math"
	"testing"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/pdq"
)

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
	candidate := Candidate{ID: ids.From[ids.BankEntryID](uuid.UUID{1}), Fingerprint: goodFingerprint.Hash, Quality: 80, Title: "same title"}
	badCandidate := Candidate{ID: ids.From[ids.BankEntryID](uuid.UUID{2}), Fingerprint: goodFingerprint.Hash, Quality: 49, Title: "same title"}
	if hit, ok := bestMatch(decidedByTitle(withinReview([]Candidate{candidate}, []ImageFingerprint{badFingerprint})), "same title"); ok {
		t.Fatalf("low quality fingerprint produced hit: %+v", hit)
	}
	if hit, ok := bestMatch(decidedByTitle(withinReview([]Candidate{badCandidate}, []ImageFingerprint{goodFingerprint})), "same title"); ok {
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
		{ID: ids.From[ids.BankEntryID](uuid.UUID{4}), Fingerprint: distance19, Quality: 80, Title: "ab"},
		{ID: ids.From[ids.BankEntryID](uuid.UUID{3}), Fingerprint: distance18, Quality: 80, Title: "abc"},
		{ID: ids.From[ids.BankEntryID](uuid.UUID{2}), Fingerprint: distance18, Quality: 80, Title: "ab"},
		{ID: ids.From[ids.BankEntryID](uuid.UUID{1}), Fingerprint: distance18, Quality: 80, Title: "ab"},
	}
	hit, ok := bestMatch(decidedByTitle(withinReview(candidates, []ImageFingerprint{{Hash: base, Quality: 80}})), "ab")
	if !ok {
		t.Fatal("bestMatch returned no hit")
	}
	if hit.Candidate.ID != ids.From[ids.BankEntryID](uuid.UUID{1}) || hit.PDQDistance != 18 || hit.TitleJaccard != 1 || hit.Confidence != MatchConfidenceLow {
		t.Fatalf("bestMatch = %+v, want lexicographically smallest ID among lowest distance and highest similarity", hit)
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
	low := Candidate{ID: ids.From[ids.BankEntryID](uuid.UUID{1}), Fingerprint: lowDistance, Quality: 80, Title: "ab"}
	high := Candidate{ID: ids.From[ids.BankEntryID](uuid.UUID{2}), Fingerprint: highDistance, Quality: 80, Title: "unrelated"}
	hit, ok := bestMatch(decidedByTitle(withinReview([]Candidate{low, high}, []ImageFingerprint{{Hash: zero, Quality: 80}})), "ab")
	if !ok || hit.Candidate.ID != high.ID || hit.Confidence != MatchConfidenceHigh {
		t.Fatalf("bestMatch = %+v, %t; want high confidence candidate", hit, ok)
	}
}

func TestSamplesCoveredByAReleaseAreExcludedAndOtherOnesStillMatch(t *testing.T) {
	var zero, near pdq.Hash
	near[0] = 0x01
	released := Candidate{ID: ids.From[ids.BankEntryID](uuid.UUID{2}), Fingerprint: zero, Quality: 80, Title: "ab"}
	uncovered := Candidate{ID: ids.From[ids.BankEntryID](uuid.UUID{1}), Fingerprint: near, Quality: 80, Title: "ab"}
	fingerprints := []ImageFingerprint{{AssetID: ids.From[ids.AssetID](uuid.UUID{9}), Hash: zero, Quality: 80}}

	hit, ok := bestMatch(decidedByTitle(withinReview(withoutReleased([]Candidate{released, uncovered}, []ids.BankEntryID{released.ID}), fingerprints)), "ab")
	if !ok || hit.Candidate.ID != uncovered.ID || hit.Confidence != MatchConfidenceHigh {
		t.Fatalf("bestMatch = %+v, %t; want the sample the release does not cover", hit, ok)
	}
	if hit, ok := bestMatch(decidedByTitle(withinReview(withoutReleased([]Candidate{released}, []ids.BankEntryID{released.ID}), fingerprints)), "ab"); ok {
		t.Fatalf("bestMatch = %+v; a released sample must not match", hit)
	}
}

func TestMatchHitNamesTheContentImageClosestToTheSample(t *testing.T) {
	var zero, near, nearer pdq.Hash
	near[0] = 0x07
	nearer[0] = 0x01
	hits := withinReview([]Candidate{{ID: ids.From[ids.BankEntryID](uuid.UUID{1}), Fingerprint: zero, Quality: 80}}, []ImageFingerprint{{AssetID: ids.From[ids.AssetID](uuid.UUID{8}), Hash: near, Quality: 80}, {AssetID: ids.From[ids.AssetID](uuid.UUID{9}), Hash: nearer, Quality: 80}})
	if len(hits) != 1 || hits[0].ContentAssetID != ids.From[ids.AssetID](uuid.UUID{9}) || hits[0].PDQDistance != 1 {
		t.Fatalf("hits = %+v; want the closest content image", hits)
	}
}

func TestTitleBreaksTiesBetweenEquallyCloseHighConfidenceSamples(t *testing.T) {
	var zero, near pdq.Hash
	near[0] = 0x01
	candidates := []Candidate{
		{ID: ids.From[ids.BankEntryID](uuid.UUID{1}), Fingerprint: zero, Quality: 80, Title: "無關文字"},
		{ID: ids.From[ids.BankEntryID](uuid.UUID{2}), Fingerprint: zero, Quality: 80, Title: "手作陶杯"},
		{ID: ids.From[ids.BankEntryID](uuid.UUID{3}), Fingerprint: near, Quality: 80, Title: "手作陶杯"},
	}
	contenders := decidedByTitle(withinReview(candidates, []ImageFingerprint{{Hash: zero, Quality: 80}}))
	if len(contenders) != 2 {
		t.Fatalf("contenders = %+v; want only the two closest samples", contenders)
	}
	hit, ok := bestMatch(contenders, "手作陶杯")
	if !ok || hit.Candidate.ID != ids.From[ids.BankEntryID](uuid.UUID{2}) || hit.TitleJaccard != 1 || hit.Confidence != MatchConfidenceHigh {
		t.Fatalf("bestMatch = %+v, %t; want the closest sample with the more similar title", hit, ok)
	}
}
