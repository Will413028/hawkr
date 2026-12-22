package extract

import (
	"context"
	"encoding/json"
	"log/slog"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/slots"
	"github.com/Will413028/hawkr/backend/internal/platform/config"
	"github.com/Will413028/hawkr/backend/internal/platform/llm"
)

type evalCase struct {
	Message            string   `json:"message"`
	Item               string   `json:"item"`
	SpecContains       []string `json:"specContains"`
	Quantity           int64    `json:"quantity"`
	FractionalQuantity bool     `json:"fractionalQuantity"`
	Unit               string   `json:"unit"`
	UnitUnlisted       bool     `json:"unitUnlisted"`
}

func evalNow() time.Time { return time.Date(2026, 8, 1, 0, 0, 0, 0, time.UTC) }

func evalCases(t *testing.T) []evalCase {
	t.Helper()
	raw, err := os.ReadFile("testdata/general_goods_cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []evalCase
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatal(err)
	}
	return cases
}

func TestGeneralGoodsCaseSetIsWellFormed(t *testing.T) {
	cases := evalCases(t)
	if len(cases) < 10 {
		t.Fatalf("案例 %d 筆", len(cases))
	}
	for _, c := range cases {
		if c.Message == "" || c.Item == "" || c.FractionalQuantity == (c.Quantity != 0) {
			t.Errorf("案例不完整：%+v", c)
		}
		if c.Unit != "" && !c.UnitUnlisted {
			if _, rejected := (slots.Set{}).Apply(slots.Patch{Unit: &c.Unit}, evalNow()); len(rejected) != 0 {
				t.Errorf("%q 的單位 %q 不在清單內", c.Message, c.Unit)
			}
		}
	}
}

func TestGeneralGoodsExtractionAgainstTheRealModel(t *testing.T) {
	if os.Getenv("HAWKR_EXTRACT_EVAL") == "" {
		t.Skip("設 HAWKR_EXTRACT_EVAL=1 才呼叫真模型")
	}
	m := llm.New(llm.Procurement, llm.ReadConfig(config.NewEnv()), slog.Default())
	if !m.Enabled() {
		t.Fatalf("模型未啟用：%s", m.Status())
	}
	shape, err := ShapeFor(m.Provider())
	if err != nil {
		t.Fatal(err)
	}
	e := New(m.LLM(), m.Name(), shape)
	for _, c := range evalCases(t) {
		p, err := e.Extract(context.Background(), c.Message, slots.Set{})
		if err != nil {
			t.Errorf("%q：%v", c.Message, err)
			continue
		}
		var item, spec, unit string
		var quantity int64
		if p.Item != nil {
			item = *p.Item
		}
		if p.Spec != nil {
			spec = *p.Spec
		}
		if p.Unit != nil {
			unit = *p.Unit
		}
		if p.Quantity != nil {
			quantity = *p.Quantity
		}
		if item != c.Item {
			t.Errorf("%q：item = %q，要 %q", c.Message, item, c.Item)
		}
		for _, want := range c.SpecContains {
			if !strings.Contains(spec, want) {
				t.Errorf("%q：spec = %q，要含 %q", c.Message, spec, want)
			}
		}
		if quantity != c.Quantity || p.FractionalQuantity != c.FractionalQuantity {
			t.Errorf("%q：quantity = %d、fractional = %v", c.Message, quantity, p.FractionalQuantity)
		}
		if !strings.EqualFold(unit, c.Unit) {
			t.Errorf("%q：unit = %q，要 %q", c.Message, unit, c.Unit)
		}
	}
}
