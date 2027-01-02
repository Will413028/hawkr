package quote

import (
	"encoding/base64"
	"testing"

	"github.com/Will413028/hawkr/backend/internal/platform/goldentest"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

func TestTokenGolden(t *testing.T) {
	var decoded []string
	for _, token := range goldentest.Call(t, EncodeToken[ids.SellerResponseID]) {
		text, ok := token.(string)
		if !ok {
			t.Fatalf("token 是 %T，不是字串", token)
		}
		raw, err := base64.RawURLEncoding.DecodeString(text)
		if err != nil {
			t.Fatal(err)
		}
		decoded = append(decoded, string(raw))
	}
	goldentest.Check(t, "page_token.golden.json", map[string]any{"quote": decoded})
}
