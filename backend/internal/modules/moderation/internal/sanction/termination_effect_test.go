package sanction

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

func TestTerminationEffectTimingAndText(t *testing.T) {
	now := time.Date(2026, 10, 1, 23, 30, 45, 0, time.UTC)
	for _, g := range TerminationGroundValues() {
		e := NewTerminationEffect(g, now)
		start := TerminationStart(g, now)
		if g == seller.GroundNotice {
			if e.EffectiveAt == nil || !e.EffectiveAt.Equal(start) || !start.Equal(now.Add(720*time.Hour)) {
				t.Errorf("%s：預告要排在 now 加 720 小時：%+v", g, e)
			}
			if got, want := e.Message().String(), "建立後 30 天生效（2026/11/01 07:30）。期間店家照常營業，賣家可提出申覆。"; got != want {
				t.Errorf("預告的說明句 = %q，期望 %q", got, want)
			}
			continue
		}
		if e.EffectiveAt != nil || !start.Equal(now) {
			t.Errorf("%s：其他事由立即生效：%+v", g, e)
		}
		want := "立即生效：店家暫停營業。"
		if g == seller.GroundMaterialBreach {
			want = "立即生效：店家暫停營業。必須引用至少一筆未撤銷、已存在 7 日以上的認定。"
		}
		if g == seller.GroundLinkedAccount {
			want = "立即生效：店家暫停營業。來源措施撤銷時，這筆會一併撤銷。賣家可對這筆單獨申覆。"
		}
		if got := e.Message().String(); got != want {
			t.Errorf("%s 的說明句 = %q，期望 %q", g, got, want)
		}
	}
	if m := NewTerminationEffect(seller.GroundNotice, now).Message(); m.Lang() != uitext.ZhTW {
		t.Errorf("staff 說明句只有 zh-TW：%+v", m)
	}
	got := NewTerminationEffects([]seller.TerminationGround{seller.GroundFraud, seller.GroundNotice}, now)
	if len(got) != 2 || got[0].Ground != seller.GroundFraud || got[1].Ground != seller.GroundNotice {
		t.Errorf("效果清單每個事由一筆、依事由的順序：%+v", got)
	}
}

func TestTerminationEffectMaterialBreachDaysFollowTheCure(t *testing.T) {
	days := int(seller.MaterialBreachCure / (24 * time.Hour))
	want := fmt.Sprintf("立即生效：店家暫停營業。必須引用至少一筆未撤銷、已存在 %d 日以上的認定。", days)
	if got := NewTerminationEffect(seller.GroundMaterialBreach, time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC)).Message().String(); got != want {
		t.Errorf("說明句 = %q，期望 %q", got, want)
	}
}

func TestTerminationEffectDaysSentenceFollowsCitedFindingMinAge(t *testing.T) {
	now := time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC)
	for _, g := range TerminationGroundValues() {
		if g == seller.GroundNotice || g == seller.GroundLinkedAccount {
			continue
		}
		got := NewTerminationEffect(g, now).Message().String()
		wantDays := fmt.Sprintf("已存在 %d 日以上", int(g.CitedFindingMinAge()/(24*time.Hour)))
		if (g.CitedFindingMinAge() > 0) != strings.Contains(got, wantDays) {
			t.Errorf("%s：說明句 %q 與 CitedFindingMinAge %s 不一致", g, got, g.CitedFindingMinAge())
		}
	}
}
