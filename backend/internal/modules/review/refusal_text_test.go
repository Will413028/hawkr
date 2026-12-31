package review_test

import (
	"encoding/json"
	"os"
	"testing"
)

func catalogSentence(t *testing.T, file, key string) string {
	t.Helper()
	raw, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	var find func(map[string]any) (string, bool)
	find = func(m map[string]any) (string, bool) {
		for k, v := range m {
			child, ok := v.(map[string]any)
			if !ok {
				continue
			}
			if message, ok := child["message"].(string); ok && k == key {
				return message, true
			}
			if found, ok := find(child); ok {
				return found, true
			}
		}
		return "", false
	}
	found, ok := find(doc)
	if !ok {
		t.Fatalf("%s 沒有 %s", file, key)
	}
	return found
}

func TestAnUnreadableReviewIsDescribedLikeAMissingOne(t *testing.T) {
	for _, locale := range []string{"en", "zh-TW"} {
		missing := catalogSentence(t, "internal/text/"+locale+".json", "review.not_found")
		unreadable := catalogSentence(t, "../../httpapi/internal/text/"+locale+".json", "review_not_found")
		if missing != unreadable {
			t.Errorf("%s：不存在是 %q，看不到是 %q", locale, missing, unreadable)
		}
	}
}
