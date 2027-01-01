package ledger

import (
	"fmt"
	"reflect"
	"testing"

	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/goldentest"
)

func TestMeasureOfCarriesEveryColumn(t *testing.T) {
	t.Parallel()
	var row store.InsertMeasureRow
	goldentest.Fill(t, &row)
	in, out := reflect.ValueOf(row), reflect.ValueOf(measureOf(row))
	if in.NumField() != out.NumField() {
		t.Fatalf("欄位數 %d、%d", in.NumField(), out.NumField())
	}
	for i := range in.NumField() {
		name := in.Type().Field(i).Name
		got := out.FieldByName(name)
		if !got.IsValid() || got.IsZero() || printed(in.Field(i)) != printed(got) {
			t.Errorf("%s 沒有帶過去", name)
		}
	}
}

func printed(v reflect.Value) string {
	if v.Kind() == reflect.Pointer && !v.IsNil() {
		v = v.Elem()
	}
	return fmt.Sprint(v.Interface())
}
