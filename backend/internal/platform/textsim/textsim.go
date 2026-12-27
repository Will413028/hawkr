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
	leftRunes := normalize(left)
	rightRunes := normalize(right)
	if len(leftRunes) < 2 || len(rightRunes) < 2 {
		if string(leftRunes) == string(rightRunes) {
			return 1
		}
		return 0
	}
	leftBigrams := makeBigrams(leftRunes)
	rightBigrams := makeBigrams(rightRunes)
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
		if !unicode.IsPunct(character) && !unicode.IsSpace(character) && !unicode.IsSymbol(character) {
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
