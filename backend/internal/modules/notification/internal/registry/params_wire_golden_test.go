package registry

import (
	"testing"

	"github.com/Will413028/hawkr/backend/internal/platform/goldentest"
)

func TestParamsWireGolden(t *testing.T) {
	var params []any
	for _, e := range All() {
		_, example, err := e.ExampleParams()
		if err != nil {
			t.Fatalf("%s：%v", e.Spec().Name, err)
		}
		params = append(params, example)
	}
	goldentest.Types(t, "params_wire.golden.json", params...)
}
