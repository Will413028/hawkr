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

type Text struct {
	short   string
	bigrams map[bigram]struct{}
}

func Prepare(value string) Text {
	runes := normalize(value)
	if len(runes) < 2 {
		return Text{short: string(runes)}
	}
	return Text{bigrams: makeBigrams(runes)}
}

func (t Text) Similarity(other Text) float64 {
	if len(t.bigrams) == 0 || len(other.bigrams) == 0 {
		if len(t.bigrams) == len(other.bigrams) && t.short == other.short {
			return 1
		}
		return 0
	}
	intersection := 0
	for item := range t.bigrams {
		if _, ok := other.bigrams[item]; ok {
			intersection++
		}
	}
	union := len(t.bigrams) + len(other.bigrams) - intersection
	return float64(intersection) / float64(union)
}

func Similarity(left, right string) float64 { return Prepare(left).Similarity(Prepare(right)) }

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
