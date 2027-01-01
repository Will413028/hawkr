package rfqhash

import (
	"testing"

	"github.com/Will413028/hawkr/backend/internal/platform/goldentest"
)

func TestPayloadHashGolden(t *testing.T) {
	var audience AudienceInput
	goldentest.Fill(t, &audience)
	audience.SchemaVersion = SchemaV3
	var sellerFacing SellerFacingInput
	goldentest.Fill(t, &sellerFacing)
	sellerFacing.SchemaVersion = SchemaV3
	got := map[string]any{}
	for name, hash := range map[string]func() (string, error){
		"audience":      func() (string, error) { return Audience(audience) },
		"seller_facing": func() (string, error) { return SellerFacing(sellerFacing) },
	} {
		sum, err := hash()
		if err != nil {
			t.Fatalf("%s：%v", name, err)
		}
		got[name] = sum
	}
	goldentest.Check(t, "payload_hash.golden.json", got)
}
