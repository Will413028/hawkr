package textsim

import (
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

type bigram struct {
	first  rune
	second rune
}

func Similarity(left, right string) float64 {
	leftBigrams := makeBigrams(normalize(left))
	rightBigrams := makeBigrams(normalize(right))
	if len(leftBigrams) == 0 || len(rightBigrams) == 0 {
		return 0
	}
	intersection := 0
	for item := range leftBigrams {
		if _, ok := rightBigrams[item]; ok {
			intersection++
		}
	}
	union := len(leftBigrams) + len(rightBigrams) - intersection
	return float64(intersection) / float64(union)
}

func normalize(value string) []rune {
	value = norm.NFKC.String(value)
	value = strings.ToLower(value)
	value = norm.NFKC.String(value)
	result := make([]rune, 0, len(value))
	for _, character := range value {
		if !unicode.IsPunct(character) && !unicode.IsSpace(character) {
			result = append(result, character)
		}
	}
	return result
}

func makeBigrams(value []rune) map[bigram]struct{} {
	result := make(map[bigram]struct{}, max(len(value)-1, 0))
	for i := 0; i+1 < len(value); i++ {
		result[bigram{first: value[i], second: value[i+1]}] = struct{}{}
	}
	return result
}
