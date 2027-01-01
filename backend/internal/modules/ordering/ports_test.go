package ordering

import (
	"log/slog"
	"reflect"
	"slices"
	"testing"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/cart"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/coupon"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/payment"
	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/shipping"
	"github.com/Will413028/hawkr/backend/internal/platform/bizcalendar"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
)

func nilPointerInside(f reflect.Value) bool {
	return f.Kind() == reflect.Interface && f.Elem().Kind() == reflect.Pointer && f.Elem().IsNil()
}

func setPorts(p ports) []string {
	var set []string
	v := reflect.ValueOf(p)
	for i := range v.NumField() {
		f := v.Field(i)
		if (f.Kind() == reflect.Interface || f.Kind() == reflect.Func) && !f.IsNil() && !nilPointerInside(f) {
			set = append(set, v.Type().Field(i).Name)
		}
	}
	slices.Sort(set)
	return set
}

func TestPortsOfSetsOnlyThePortsOfTheGivenModules(t *testing.T) {
	t.Parallel()
	cases := map[string]struct {
		deps Deps
		want []string
	}{
		"none":     {Deps{Logger: slog.New(slog.DiscardHandler), Preservation: &preservation.Module{}}, nil},
		"Jobs":     {Deps{Logger: slog.New(slog.DiscardHandler), Preservation: &preservation.Module{}, Jobs: &jobs.Client{}}, []string{"Jobs"}},
		"Calendar": {Deps{Logger: slog.New(slog.DiscardHandler), Preservation: &preservation.Module{}, Calendar: &bizcalendar.Store{}}, []string{"Calendar"}},
		"Buyers":   {Deps{Logger: slog.New(slog.DiscardHandler), Preservation: &preservation.Module{}, Buyers: &buyer.Module{}}, []string{"Buyers"}},
		"Stores":   {Deps{Logger: slog.New(slog.DiscardHandler), Preservation: &preservation.Module{}, Stores: &seller.Module{}}, []string{"Stores"}},
		"Shipping": {Deps{Logger: slog.New(slog.DiscardHandler), Preservation: &preservation.Module{}, Shipping: &shipping.Module{}}, []string{"Shipping"}},
		"Catalog":  {Deps{Logger: slog.New(slog.DiscardHandler), Preservation: &preservation.Module{}, Catalog: &catalog.Module{}}, []string{"Catalog"}},
		"Cart":     {Deps{Logger: slog.New(slog.DiscardHandler), Preservation: &preservation.Module{}, Cart: &cart.Module{}}, []string{"Cart"}},
		"Coupon":   {Deps{Logger: slog.New(slog.DiscardHandler), Preservation: &preservation.Module{}, Coupon: &coupon.Module{}}, []string{"Coupon"}},
		"Payments": {Deps{Logger: slog.New(slog.DiscardHandler), Preservation: &preservation.Module{}, Payments: &payment.Module{}}, []string{"Payments"}},
		"Media":    {Deps{Logger: slog.New(slog.DiscardHandler), Preservation: &preservation.Module{}, Media: &media.Module{}}, []string{"Media"}},
	}
	for name, c := range cases {
		if got := setPorts(portsOf(c.deps)); !slices.Equal(got, c.want) {
			t.Errorf("%s：有值的 port = %v，預期 %v", name, got, c.want)
		}
	}
}
