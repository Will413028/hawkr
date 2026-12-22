//go:build integration

package turn_test

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"uuid"

	adkmodel "google.golang.org/adk/v2/model"

	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/slots"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/turn"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

var secrets = []string{"收件人", "0912345678", "秘密路", "隱藏大道", "暗巷", "秘密樓層", `"110"`, `"407"`}

type shipRow struct {
	name, phone, postal, line1, line2 *string
}

func (f *fixture) shipRow(id uuid.UUID) shipRow {
	f.t.Helper()
	var r shipRow
	if err := f.d.Pool().QueryRow(context.Background(), `SELECT receiver_name, receiver_phone, postal_code, address_line1, address_line2
		FROM procurement.request_ship_tos WHERE id = $1`, id).Scan(&r.name, &r.phone, &r.postal, &r.line1, &r.line2); err != nil {
		f.t.Fatal(err)
	}
	return r
}

func (f *fixture) shipToCount() int {
	return f.count(`SELECT count(*) FROM procurement.request_ship_tos WHERE request_id = $1`, f.request)
}

func (f *fixture) mustAnswerAddress(addressID int64) store.ProcurementRequestRevision {
	f.t.Helper()
	if _, err := f.answerAddress(f.active().ID, addressID, uuid.NewV7()); err != nil {
		f.t.Fatal(err)
	}
	return f.active()
}

func requireDestination(t *testing.T, got, want store.ProcurementRequestRevision) {
	t.Helper()
	if want.ShipToID == nil || got.ShipToID == nil || *got.ShipToID != *want.ShipToID ||
		got.RegionCode == nil || *got.RegionCode != *want.RegionCode ||
		got.AdministrativeArea == nil || *got.AdministrativeArea != *want.AdministrativeArea ||
		got.Locality == nil || *got.Locality != *want.Locality {
		t.Fatalf("收件地址沒有沿用：got = %+v want = %+v", got, want)
	}
}

func TestAnsweringTheAddressSnapshotsTheDetailsAndKeepsThemOutOfTheTurn(t *testing.T) {
	f := newFixture(t)
	f.seed("臺北市", "REQUIREMENT_READY")
	rev := f.mustAnswerAddress(addrTaichung)
	if rev.RegionCode == nil || *rev.RegionCode != "TW" || *rev.AdministrativeArea != "66000" || *rev.Locality != "66000060" || rev.ShipToID == nil {
		t.Fatalf("修訂的粗粒度欄位：%+v", rev)
	}
	r := f.shipRow(*rev.ShipToID)
	if r.name == nil || *r.name != "收件人乙" || *r.phone != "0912345678" || *r.postal != "407" || *r.line1 != "隱藏大道2號" || r.line2 == nil || *r.line2 != "秘密樓層7F" {
		t.Fatalf("快照列：%+v", r)
	}
	var written string
	if err := f.d.Pool().QueryRow(context.Background(), `SELECT buyer_message || assistant_reply || turn_result::text || recorded_this_turn::text
		FROM procurement.turns WHERE request_id = $1`, f.request).Scan(&written); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(written, "臺中市西屯區") {
		t.Errorf("輪次要用縣市與行政區的名稱：%s", written)
	}
	for _, s := range secrets {
		if strings.Contains(written, s) {
			t.Errorf("輪次含有收件明細 %q：%s", s, written)
		}
	}
}

func TestSomeoneElsesAddressAndAMissingOneAreTheSameNotFoundAndWriteNothing(t *testing.T) {
	f := newFixture(t)
	rev := f.seed("臺北市", "REQUIREMENT_READY")
	_, other := f.answerAddress(rev, addrOfSomeoneElse, uuid.NewV7())
	wantErr(t, other, apperr.KindNotFound, "")
	_, missing := f.answerAddress(rev, 999, uuid.NewV7())
	wantErr(t, missing, apperr.KindNotFound, "")
	if other.Error() != missing.Error() {
		t.Errorf("兩種情況要回同一個錯誤：%v／%v", other, missing)
	}
	if f.turnCount() != 0 || len(f.revisions()) != 1 || f.shipToCount() != 1 {
		t.Fatal("被拒絕的回答不得寫入")
	}
}

func TestIdenticalAddressContentReusesTheSnapshotAndDifferentContentAddsOne(t *testing.T) {
	f := newFixture(t)
	f.seed("", "CLARIFYING")
	first := f.mustAnswerAddress(addrTaipei)
	other := f.mustAnswerAddress(addrTaipeiOtherLane)
	if *other.ShipToID == *first.ShipToID {
		t.Fatal("門牌不同要是新的快照列")
	}
	back := f.mustAnswerAddress(addrTaipeiTwin)
	if *back.ShipToID != *first.ShipToID || f.shipToCount() != 2 {
		t.Fatalf("內容相同要沿用同一列：%v %v count=%d", *first.ShipToID, *back.ShipToID, f.shipToCount())
	}
	if _, err := f.d.Pool().Exec(context.Background(), `UPDATE procurement.request_ship_tos SET receiver_name = NULL, receiver_phone = NULL,
		postal_code = NULL, address_line1 = NULL, address_line2 = NULL, erased_at = $2 WHERE id = $1`, *first.ShipToID, now); err != nil {
		t.Fatal(err)
	}
	fresh := f.mustAnswerAddress(addrTaipei)
	if *fresh.ShipToID == *first.ShipToID || f.shipToCount() != 3 {
		t.Fatalf("已清除的列不得沿用：count=%d", f.shipToCount())
	}
}

func TestResendingWithAnotherAddressIsRefused(t *testing.T) {
	f := newFixture(t)
	rev := f.seed("", "CLARIFYING")
	cid := uuid.NewV7()
	first, err := f.answerAddress(rev, addrTaipei, cid)
	if err != nil {
		t.Fatal(err)
	}
	again, err := f.answerAddress(rev, addrTaipei, cid)
	if err != nil || !bytes.Equal(first, again) {
		t.Fatalf("同一個地址重送要回放：%v", err)
	}
	for _, addressID := range []int64{addrTaipeiOtherLane, addrTaipeiTwin, addrTaichung} {
		_, err := f.answerAddress(rev, addressID, cid)
		_, fields := wantErr(t, err, apperr.KindInvalidInput, "")
		if len(fields) != 1 || fields[0] != "client_request_id" {
			t.Fatalf("地址 %d：欄位 %v", addressID, fields)
		}
	}
	if f.turnCount() != 1 {
		t.Fatal("重送不得再寫入")
	}
}

func TestEveryDirectAndRunTurnKeepsTheAddress(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	f.seed("", "CLARIFYING")
	want := f.mustAnswerAddress(addrTaichung)

	if _, err := f.answer(want.ID, turn.AnswerSlotInput{Slot: slots.Packaging, FreeText: "箱"}, uuid.NewV7()); err != nil {
		t.Fatal(err)
	}
	requireDestination(t, f.active(), want)

	id := f.submit("改二十件", uitext.ZhTW)
	l := &scripted{steps: []func(context.Context) (*adkmodel.LLMResponse, error){say(`{"quantity":20,"unit":"KG"}`)}}
	if err := f.runWith(ctx, id, f.executor(llmExtractor(l))); err != nil {
		t.Fatal(err)
	}
	requireDestination(t, f.active(), want)

	if _, err := f.rewind(f.active().ID, "PACKAGING", uuid.NewV7()); err != nil {
		t.Fatal(err)
	}
	if f.active().Packaging != nil {
		t.Fatalf("包裝要倒回：%+v", f.active())
	}
	requireDestination(t, f.active(), want)
}

func TestRewindRestoresTheAddressAndTreatsAnErasedOneAsUnfilled(t *testing.T) {
	f := newFixture(t)
	f.seed("", "CLARIFYING")
	first := f.mustAnswerAddress(addrTaipei)
	second := f.mustAnswerAddress(addrTaichung)
	if _, err := f.rewind(second.ID, "DELIVERY_ADDRESS", uuid.NewV7()); err != nil {
		t.Fatal(err)
	}
	requireDestination(t, f.active(), first)

	third := f.mustAnswerAddress(addrKaohsiung)
	if _, err := f.d.Pool().Exec(context.Background(), `UPDATE procurement.request_ship_tos SET receiver_name = NULL, receiver_phone = NULL,
		postal_code = NULL, address_line1 = NULL, address_line2 = NULL, erased_at = $2 WHERE id = $1`, *first.ShipToID, now); err != nil {
		t.Fatal(err)
	}
	raw, err := f.rewind(third.ID, "DELIVERY_ADDRESS", uuid.NewV7())
	if err != nil {
		t.Fatal(err)
	}
	a := f.active()
	if a.ShipToID != nil || a.RegionCode != nil || a.AdministrativeArea != nil || a.Locality != nil {
		t.Fatalf("目標版本的明細已清除，四欄要視為未填：%+v", a)
	}
	if v := view(t, raw); v.Question == nil || v.Question.SlotKey != "SLOT_KEY_DELIVERY_ADDRESS" {
		t.Fatalf("要重新問地址：%s", raw)
	}
}
