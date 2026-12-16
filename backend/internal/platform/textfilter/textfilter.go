package textfilter

import "strings"

var Words = []string{
	"白痴", "智障", "垃圾人", "去死", "賤人", "婊子", "王八蛋",
	"約砲", "一夜情", "援交", "色情片",
	"境外匯款", "保證獲利", "私訊下單免上架",
	"砍你", "找人打你",
}

func CheckAgainst(text string, words []string) (bool, []string) {
	lower := strings.ToLower(text)
	var hits []string
	for _, w := range words {
		if w != "" && strings.Contains(lower, strings.ToLower(w)) {
			hits = append(hits, w)
		}
	}
	return len(hits) > 0, hits
}

func Check(text string) (bool, []string) { return CheckAgainst(text, Words) }
