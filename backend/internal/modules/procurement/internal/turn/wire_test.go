package turn

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/resolver"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/slots"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

func goldenIDs() turnIDs {
	return turnIDs{
		request: ids.MustParse[ids.ProcurementRequestID]("0192a000-0000-7000-8000-000000000001"), conversation: ids.MustParse[ids.ProcurementConversationID]("0192a000-0000-7000-8000-000000000002"),
		revision: ids.MustParse[ids.RequestRevisionID]("0192a000-0000-7000-8000-000000000003"), turn: ids.MustParse[ids.TurnID]("0192a000-0000-7000-8000-000000000004"), run: ids.MustParse[ids.AgentRunID]("0192a000-0000-7000-8000-000000000005"),
	}
}

func checkGolden(t *testing.T, name string, got []byte) {
	t.Helper()
	var pretty bytes.Buffer
	if err := json.Indent(&pretty, got, "", "  "); err != nil {
		t.Fatal(err)
	}
	pretty.WriteByte('\n')
	path := filepath.Join("testdata", name)
	if os.Getenv("UPDATE_GOLDEN") != "" {
		if err := os.WriteFile(path, pretty.Bytes(), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(want, pretty.Bytes()) {
		t.Errorf("%s 與產生器的輸出不同（刻意改線格式時 UPDATE_GOLDEN=1 重寫）：\n%s", name, pretty.String())
	}
}

func TestWireGolden(t *testing.T) {
	rs := &fakeResolver{res: resolver.Resolution{Matches: []resolver.Match{match(18, "帆布袋", "葉菜 > 帆布袋")}}}
	d := decideOK(t, rs, priorState{requestOf: statusClarifying}, slots.Patch{
		Item: sp("帆布袋"), Unit: sp("box"), Destination: dest("63000020"), Quantity: ip(50), BudgetPerUnit: ip(30), DeliveryDate: sp("2026-12-01"),
	})
	ev, err := turnResultEvent(d, goldenIDs(), now, ids.AgentInterruptID{})
	if err != nil {
		t.Fatal(err)
	}
	checkGolden(t, "turn_result.golden.json", ev)

	rs = &fakeResolver{res: resolver.Resolution{Matches: []resolver.Match{match(1, "蘋果", "水果 > 蘋果"), match(2, "蘋果", "加工品 > 蘋果")}}}
	d = decideOK(t, rs, priorState{requestOf: statusClarifying}, slots.Patch{Item: sp("蘋果"), Quantity: ip(5), DeliveryDate: sp("2020-01-01")})
	ev, err = turnResultEvent(d, goldenIDs(), now, ids.MustParse[ids.AgentInterruptID]("0192a000-0000-7000-8000-000000000006"))
	if err != nil {
		t.Fatal(err)
	}
	checkGolden(t, "turn_result_interrupt.golden.json", ev)
	payload, err := json.Marshal(d.interrupt)
	if err != nil {
		t.Fatal(err)
	}
	checkGolden(t, "interrupt_payload.golden.json", payload)

	group := buildPayload(buildCard("蘋果", spread(6, "水果", "加工品")), uitext.ZhTW)
	payload, err = json.Marshal(group)
	if err != nil {
		t.Fatal(err)
	}
	checkGolden(t, "interrupt_payload_group.golden.json", payload)

	payload, err = json.Marshal(buildPayload(describeCard("蘋果"), uitext.ZhTW))
	if err != nil {
		t.Fatal(err)
	}
	checkGolden(t, "interrupt_payload_describe.golden.json", payload)
}
