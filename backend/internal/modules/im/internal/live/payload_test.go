package live

import (
	"errors"
	"log/slog"
	"math"
	"strings"
	"testing"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

func TestEncodedPayloadFitsFarBelowTheNotifyLimit(t *testing.T) {
	t.Parallel()
	c := uuid.Max()
	for name, p := range map[string]Payload{
		"message": Message(c, idfixture.Buyer(math.MaxInt64), idfixture.Store(math.MaxInt64), math.MaxInt64),
		"visible": Visible(c, idfixture.Buyer(math.MaxInt64), idfixture.Store(math.MaxInt64), math.MaxInt64),
		"read":    Read(c, idfixture.Buyer(math.MaxInt64), idfixture.Store(math.MaxInt64), math.MaxInt64, SideStore),
		"batch":   ReadBatch(idfixture.Buyer(math.MaxInt64), ids.StoreID{}),
	} {
		if n := len(p.Encode()); n >= MaxPayloadBytes/10 {
			t.Errorf("%s：payload %d bytes，預期遠小於 %d", name, n, MaxPayloadBytes)
		}
	}
}

func TestPayloadRoundTrip(t *testing.T) {
	t.Parallel()
	c := uuid.NewV7()
	for _, want := range []Payload{Message(c, idfixture.Buyer(5), idfixture.Store(9), 17), Visible(c, idfixture.Buyer(5), idfixture.Store(9), 3), Read(c, idfixture.Buyer(5), idfixture.Store(9), 4, SideBuyer), ReadBatch(ids.BuyerID{}, idfixture.Store(9))} {
		got, conv, err := Decode(want.Encode())
		if err != nil {
			t.Fatalf("%+v：%v", want, err)
		}
		if got != want {
			t.Fatalf("round trip：%+v ≠ %+v", got, want)
		}
		if want.Kind != KindReadBatch && conv != c {
			t.Fatalf("對話 ID 不符：%v", conv)
		}
	}
}

func TestUnknownVersionBadJSONAndMissingFieldsAreDroppedAndCountedWithoutBreakingTheHub(t *testing.T) {
	t.Parallel()
	c := uuid.NewV7().String()
	b, s := idfixture.Buyer(1).String(), idfixture.Store(2).String()
	party := `"b":"` + b + `","s":"` + s + `"`
	for _, good := range []string{
		`{"v":1,"k":"m","c":"` + c + `",` + party + `,"q":3}`,
		`{"v":1,"k":"r","c":"` + c + `",` + party + `,"q":3,"d":"` + SideBuyer + `"}`,
		`{"v":1,"k":"u","b":"` + b + `"}`,
	} {
		if _, _, err := Decode(good); err != nil {
			t.Fatalf("%q 要能解開：%v", good, err)
		}
	}
	bad := []string{
		"",
		"not json",
		`{"v":2,"k":"m","c":"` + c + `",` + party + `,"q":3}`,
		`{"v":1,"k":"x","c":"` + c + `",` + party + `,"q":3}`,
		`{"v":1,"k":"m","c":"` + c + `",` + party + `}`,
		`{"v":1,"k":"m","c":"` + c + `","s":"` + s + `","q":3}`,
		`{"v":1,"k":"m","c":"` + c + `","b":"` + b + `","q":3}`,
		`{"v":1,"k":"m","c":"not-a-uuid",` + party + `,"q":3}`,
		`{"v":1,"k":"m",` + party + `,"q":3}`,
		`{"v":1,"k":"r","c":"` + c + `",` + party + `,"q":3}`,
		`{"v":1,"k":"r","c":"` + c + `",` + party + `,"q":3,"d":"X"}`,
		`{"v":1,"k":"u",` + party + `}`,
		`{"v":1,"k":"u"}`,
		`{"v":1,"k":"u","b":"` + uuid.Nil().String() + `"}`,
		`{"v":1,"k":"u","b":"not-a-uuid"}`,
	}
	for _, s := range bad {
		if _, _, err := Decode(s); !errors.Is(err, ErrPayload) {
			t.Errorf("%q 應回 ErrPayload，得到 %v", s, err)
		}
	}
	h := newTestHub(t, newFakeReader(), Config{Logger: slog.New(slog.DiscardHandler)})
	sub, err := h.Subscribe(t.Context(), buyerParty(idfixture.Buyer(5).UUID()), nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range bad {
		h.dispatch(s)
	}
	if got := h.Dropped(); got != int64(len(bad)) {
		t.Fatalf("丟棄數 %d，預期 %d", got, len(bad))
	}
	h.dispatch(Message(uuid.NewV7(), idfixture.Buyer(5), idfixture.Store(9), 1).Encode())
	sub.mu.Lock()
	n := len(sub.pending)
	sub.mu.Unlock()
	if n != 1 {
		t.Fatalf("丟棄之後 hub 還要能處理合法通知：pending %d", n)
	}
	if strings.Contains(Message(uuid.NewV7(), idfixture.Buyer(5), idfixture.Store(9), 1).Encode(), "content") {
		t.Fatal("payload 不帶內容")
	}
}
