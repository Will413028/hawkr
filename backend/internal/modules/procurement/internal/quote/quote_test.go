package quote

import (
	"testing"
	"time"

	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

var now = time.Date(2026, 11, 23, 3, 0, 0, 0, time.UTC)

func ptr[T any](v T) *T { return &v }

func TestVersionStatus(t *testing.T) {
	future, past := now.Add(time.Hour), now.Add(-time.Hour)
	for name, c := range map[string]struct {
		version, latest int32
		withdrawn       *int32
		validUntil      time.Time
		want            string
	}{
		"目前版、有效":     {2, 2, nil, future, model.ResponseActive},
		"目前版、過期":     {2, 2, nil, past, model.ResponseExpired},
		"剛好到期那一刻還有效": {2, 2, nil, now, model.ResponseActive},
		"被取代":        {1, 2, nil, future, model.ResponseSuperseded},
		"目前版已撤回":     {2, 2, ptr(int32(2)), future, model.ResponseWithdrawn},
		"撤回的是別的版本":   {2, 2, ptr(int32(1)), future, model.ResponseActive},
		"已撤回優先於被取代":  {1, 2, ptr(int32(1)), future, model.ResponseWithdrawn},
		"被取代優先於過期":   {1, 2, nil, past, model.ResponseSuperseded},
		"撤回優先於過期":    {2, 2, ptr(int32(2)), past, model.ResponseWithdrawn},
	} {
		if got := VersionStatus(c.version, c.latest, c.withdrawn, c.validUntil, now); got != c.want {
			t.Errorf("%s：%s，要 %s", name, got, c.want)
		}
	}
}

func TestAcceptability(t *testing.T) {
	for name, c := range map[string]struct {
		standing                 Standing
		withdrawn, changed, live bool
		want                     string
	}{
		"進行中":          {Stands, false, false, false, model.AcceptabilityAcceptable},
		"賣家婉拒":         {Declined, false, false, false, model.AcceptabilityIneligible},
		"這張需求已有成交":     {Stands, false, false, true, model.AcceptabilityIneligible},
		"需求已變更":        {Stands, false, true, false, model.AcceptabilityRequestChanged},
		"已有成交優先於需求已變更": {Stands, false, true, true, model.AcceptabilityIneligible},
		"婉拒優先於需求已變更":   {Declined, false, true, false, model.AcceptabilityIneligible},
		"撤回":           {Replaced, true, true, true, model.AcceptabilityWithdrawn},
		"被取代":          {Replaced, false, true, false, model.AcceptabilitySuperseded},
		"過期":           {Expired, false, true, false, model.AcceptabilityExpired},
	} {
		if got := Acceptability(c.standing, c.withdrawn, c.changed, c.live); got != c.want {
			t.Errorf("%s：%s，要 %s", name, got, c.want)
		}
	}
}

func version(goods int64, offered int32) store.ProcurementSellerResponseVersion {
	return store.ProcurementSellerResponseVersion{ID: ids.New[ids.SellerResponseVersionID](uuid.NewV7), OfferedQuantity: offered, GoodsAmount: goods}
}

func TestOutsideRange(t *testing.T) {
	for name, c := range map[string]struct {
		v    store.ProcurementSellerResponseVersion
		want bool
	}{
		"下界剛好":      {version(300, 3), false},
		"上界剛好":      {version(600, 3), false},
		"低於下界":      {version(299, 3), true},
		"高於上界":      {version(601, 3), true},
		"除不盡、區間內":   {version(302, 3), false},
		"除不盡、低於下界":  {version(299, 3), true},
		"除不盡、高於上界":  {version(1601, 8), true},
		"除不盡、剛好不超過": {version(1599, 8), false},
		"數量是零不比較":   {version(1, 0), false},
	} {
		if got := OutsideRange(100, 200, c.v); got != c.want {
			t.Errorf("%s：%v，要 %v", name, got, c.want)
		}
	}
	if !OutsideRange(1<<62, 1<<62, version(1, 8)) {
		t.Error("下界乘數量超過 int64 時貨款一定低於它")
	}
}

func TestPayloadHashIsTheRecomputedContentHash(t *testing.T) {
	v := store.ProcurementSellerResponseVersion{
		ID: ids.New[ids.SellerResponseVersionID](uuid.NewV7), SellerResponseID: ids.New[ids.SellerResponseID](uuid.NewV7), Version: 1, ResponseType: "MANUAL_QUOTE", SpecNote: "規格如圖",
		OfferedQuantity: 3, Currency: "TWD", GoodsAmount: 900, ShippingAmount: 100, TotalAmount: 1000,
		ValidUntil: now, SubmittedAt: now, ClientRequestID: uuid.NewV7(),
	}
	q := QuoteOf(v)
	a, err := PayloadHash(q)
	if err != nil || len(a) != 64 {
		t.Fatalf("%q %v", a, err)
	}
	v.ID, v.Version, v.SubmittedAt, v.ClientRequestID = ids.New[ids.SellerResponseVersionID](uuid.NewV7), 9, now.Add(time.Hour), uuid.NewV7()
	q2 := QuoteOf(v)
	if b, _ := PayloadHash(q2); a != b {
		t.Error("ID、版本號、送出時間與冪等鍵不該影響 hash")
	}
	v.GoodsAmount++
	v.TotalAmount++
	q3 := QuoteOf(v)
	if c, _ := PayloadHash(q3); a == c {
		t.Error("金額改了 hash 要變")
	}
	v.GoodsAmount--
	v.TotalAmount--
	v.SpecNote = "規格不同"
	q4 := QuoteOf(v)
	if q4.SpecNote != "規格不同" {
		t.Errorf("QuoteOf 沒帶 spec_note：%q", q4.SpecNote)
	}
	if d, _ := PayloadHash(q4); a == d {
		t.Error("spec_note 改了 hash 要變")
	}
}

func TestPageTokenIsBoundToItsList(t *testing.T) {
	id := ids.New[ids.SellerResponseID](uuid.NewV7)
	at := time.Date(2026, 11, 23, 3, 0, 0, 0, time.UTC)
	if _, ok := DecodeToken[ids.SellerResponseID](TokenSellerPublications, EncodeToken(TokenSellerResponses, at, id)); ok {
		t.Error("買家列表的 token 不能給賣家列表用")
	}
	if _, ok := DecodeToken[ids.SellerResponseID](TokenSellerResponses, EncodeToken(TokenSellerPublications, at, id)); ok {
		t.Error("賣家列表的 token 不能給買家列表用")
	}
	if _, ok := DecodeToken[ids.SellerResponseID](TokenSellerPublications, EncodeToken(TokenSellerPublications, at, id)); !ok {
		t.Error("自己發的 token 要收")
	}
}

func TestPageTokenRoundTripsAndRejectsGarbage(t *testing.T) {
	id := ids.New[ids.SellerResponseID](uuid.NewV7)
	at := time.Date(2026, 11, 23, 3, 0, 0, 123456000, time.UTC)
	got, ok := DecodeToken[ids.SellerResponseID](TokenSellerResponses, EncodeToken(TokenSellerResponses, at, id))
	if !ok || got.ID != id || time.UnixMicro(got.CreatedAt).UTC() != at {
		t.Fatalf("%+v %v", got, ok)
	}
	for _, raw := range []string{"x", "!!!", "e30", "eyJpIjoiMDAwMDAwMDAtMDAwMC0wMDAwLTAwMDAtMDAwMDAwMDAwMDAwIiwicyI6MX0", EncodeToken(TokenSellerResponses, time.Date(-5000, 1, 1, 0, 0, 0, 0, time.UTC), id), EncodeToken(TokenSellerPublications, at, id)} {
		if _, ok := DecodeToken[ids.SellerResponseID](TokenSellerResponses, raw); ok {
			t.Errorf("%q 不是有效的 token", raw)
		}
	}
}

func TestStandingOf(t *testing.T) {
	at := time.Date(2026, 11, 23, 3, 0, 0, 0, time.UTC)
	one, closed := int32(1), at
	latest := store.ProcurementSellerResponse{LatestVersion: 2}
	for name, c := range map[string]struct {
		resp       store.ProcurementSellerResponse
		version    int32
		validUntil time.Time
		want       Standing
	}{
		"有效":       {latest, 2, at.Add(time.Hour), Stands},
		"有效期等於現在":  {latest, 2, at, Stands},
		"剛過期":      {latest, 2, at.Add(-time.Microsecond), Expired},
		"被新版取代":    {latest, 1, at.Add(time.Hour), Replaced},
		"目前版本已撤回":  {store.ProcurementSellerResponse{LatestVersion: 1, WithdrawnVersion: &one}, 1, at.Add(time.Hour), Replaced},
		"撤回的是舊版":   {store.ProcurementSellerResponse{LatestVersion: 2, WithdrawnVersion: &one}, 2, at.Add(time.Hour), Stands},
		"賣家婉拒":     {store.ProcurementSellerResponse{LatestVersion: 2, WriteClosedAt: &closed}, 2, at.Add(time.Hour), Declined},
		"婉拒排在過期前":  {store.ProcurementSellerResponse{LatestVersion: 2, WriteClosedAt: &closed}, 2, at.Add(-time.Hour), Declined},
		"改版排在婉拒前面": {store.ProcurementSellerResponse{LatestVersion: 2, WriteClosedAt: &closed}, 1, at.Add(-time.Hour), Replaced},
	} {
		if got := StandingOf(c.resp, c.version, c.validUntil, at); got != c.want {
			t.Errorf("%s：%d，要 %d", name, got, c.want)
		}
	}
}
