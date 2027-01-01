package rpc_test

import (
	"testing"

	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

func TestEntityParsersAcceptAndRefuseWhatTheUUIDParsersDo(t *testing.T) {
	t.Parallel()
	for name, raw := range map[string]string{
		"有效":    "0192a000-0000-7000-8000-000000000001",
		"大寫":    "0192A000-0000-7000-8000-000000000001",
		"零值":    "00000000-0000-0000-0000-000000000000",
		"不是 ID": "1",
		"空字串":   "",
	} {
		for parser, parse := range map[string]struct {
			typed func() (ids.SkuID, error)
			plain func() (string, error)
		}{
			"ParseEntityUUID": {
				func() (ids.SkuID, error) { return rpc.ParseEntityUUID[ids.SkuID]("sku_id", raw) },
				func() (string, error) { id, err := rpc.ParseUUID("sku_id", raw); return id.String(), err },
			},
			"ParseEntityID": {
				func() (ids.SkuID, error) { return rpc.ParseEntityID[ids.SkuID]("sku_id", raw) },
				func() (string, error) { id, err := rpc.ParseID("sku_id", raw); return id.String(), err },
			},
		} {
			got, err := parse.typed()
			want, wantErr := parse.plain()
			if (err == nil) != (wantErr == nil) || (err != nil && err.Error() != wantErr.Error()) {
				t.Errorf("%s %s：錯誤 %v，預期 %v", parser, name, err, wantErr)
			}
			if err == nil && got.String() != want {
				t.Errorf("%s %s：%s，預期 %s", parser, name, got, want)
			}
		}
	}
}
