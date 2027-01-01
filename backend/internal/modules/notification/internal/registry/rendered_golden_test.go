package registry

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

func TestEveryTypeHasFixedOutputInEveryLocale(t *testing.T) {
	type output struct{ Title, Body, DeepLink string }
	got := map[string]map[string]output{}
	for _, e := range All() {
		if e.Spec().Broadcast {
			continue
		}
		name := e.Spec().Name
		params, _, err := e.ExampleParams()
		if err != nil {
			t.Fatalf("%s：%v", name, err)
		}
		got[name] = map[string]output{}
		for _, l := range []uitext.Locale{uitext.ZhTW, uitext.EN} {
			r, err := e.RenderLoaded(l, params, e.ExampleLoaded())
			if err != nil {
				t.Fatalf("%s/%s：%v", name, l, err)
			}
			got[name][string(l)] = output{r.Title, r.Body, r.DeepLink}
		}
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(got); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join("testdata", "rendered.golden.json")
	if os.Getenv("UPDATE_GOLDEN") != "" {
		if err := os.WriteFile(path, buf.Bytes(), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var want map[string]map[string]output
	if err := json.Unmarshal(raw, &want); err != nil {
		t.Fatal(err)
	}
	for name, locales := range got {
		for l, g := range locales {
			if w, ok := want[name][l]; !ok {
				t.Errorf("%s/%s 沒有固定輸出（新增型別時 UPDATE_GOLDEN=1 重寫並檢查文字）", name, l)
			} else if w != g {
				t.Errorf("%s/%s\n got  %+v\n want %+v", name, l, g, w)
			}
		}
	}
	for name := range want {
		if _, ok := got[name]; !ok {
			t.Errorf("固定輸出有已經不存在的型別 %s", name)
		}
	}
}
