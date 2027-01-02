package registry

import (
	"context"
	"encoding/json"
	"regexp"
	"strings"
	"testing"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/model"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

func TestGoldenRendering(t *testing.T) {
	cases := []struct {
		typ    string
		locale uitext.Locale
		params string
		want   Rendered
	}{
		{
			typ: "buyer_measure_issued", locale: uitext.ZhTW,
			params: `{"measure_id":"0190a000-0000-7000-8000-000000000001","kind":"ACCOUNT_SUSPENSION","category":"SPAM","other_active":false,"occurred_at":"2026-11-23T04:30:00Z"}`,
			want: Rendered{
				Title: "帳號已被停權", Body: "你的帳號已於 2026/11/23 12:30 因「垃圾訊息」被停權，直到解除為止，部分功能受到限制。",
				DeepLink:     "/account/enforcements/0190a000-0000-7000-8000-000000000001",
				Presentation: model.PresentationAccount, Locale: uitext.ZhTW,
			},
		},
		{
			typ: "buyer_measure_issued", locale: uitext.EN,
			params: `{"measure_id":"0190a000-0000-7000-8000-000000000001","kind":"ACCOUNT_SUSPENSION","category":"FRAUD","ends_at":"2026-11-24T16:05:00Z","other_active":false,"occurred_at":"2026-11-23T04:30:00Z"}`,
			want: Rendered{
				Title: "Your account has been suspended", Body: "Your account was suspended on 2026/11/23 12:30, until 2026/11/25 00:05, for the following reason: Fraud or transaction manipulation. Some features are restricted.",
				DeepLink:     "/en/account/enforcements/0190a000-0000-7000-8000-000000000001",
				Presentation: model.PresentationAccount, Locale: uitext.EN,
			},
		},
		{
			typ: "buyer_measure_issued", locale: uitext.Locale("ja"),
			params: `{"measure_id":"0190a000-0000-7000-8000-000000000001","kind":"WARNING","category":"HARASSMENT","other_active":true,"occurred_at":"2026-11-23T04:30:00Z"}`,
			want: Rendered{
				Title: "你收到一則警告", Body: "你於 2026/11/23 12:30 因「騷擾或霸凌」收到平台的警告。請留意社群規範。另有其他處分仍在生效中，不受這則通知影響。",
				DeepLink:     "/account/enforcements/0190a000-0000-7000-8000-000000000001",
				Presentation: model.PresentationAccount, Locale: uitext.ZhTW,
			},
		},
		{
			typ: "buyer_measure_issued", locale: uitext.ZhTW,
			params: `{"measure_id":"0190a000-0000-7000-8000-000000000001","kind":"WARNING","category":"SPAM","other_active":false,"appeal_deadline":"2027-05-26T04:30:00Z","occurred_at":"2026-11-23T04:30:00Z"}`,
			want: Rendered{
				Title: "你收到一則警告", Body: "你於 2026/11/23 12:30 因「垃圾訊息」收到平台的警告。請留意社群規範。如有異議，可在 2027/05/26 12:30 前提出一次申覆。",
				DeepLink:     "/account/enforcements/0190a000-0000-7000-8000-000000000001",
				Presentation: model.PresentationAccount, Locale: uitext.ZhTW,
			},
		},
		{
			typ: "buyer_measure_revised", locale: uitext.ZhTW,
			params: `{"measure_id":"0190a000-0000-7000-8000-000000000001","kind":"BUYER_RESTRICTION","revision":2,"ends_at":"2026-11-24T16:05:00Z","other_active":false,"occurred_at":"2026-11-23T04:30:00Z"}`,
			want: Rendered{
				Title: "買家功能限制的期限已變更", Body: "平台已於 2026/11/23 12:30 變更你的買家功能限制：到 2026/11/25 00:05 為止。",
				DeepLink:     "/account/enforcements/0190a000-0000-7000-8000-000000000001",
				Presentation: model.PresentationAccount, Locale: uitext.ZhTW,
			},
		},
		{
			typ: "buyer_measure_ended", locale: uitext.ZhTW,
			params: `{"measure_id":"0190a000-0000-7000-8000-000000000001","kind":"ACCOUNT_SUSPENSION","cause":"REVOKED","other_active":false,"occurred_at":"2026-11-23T04:30:00Z"}`,
			want: Rendered{
				Title: "停權已結束", Body: "平台已於 2026/11/23 12:30 解除一項帳號停權。",
				DeepLink:     "/account/enforcements/0190a000-0000-7000-8000-000000000001",
				Presentation: model.PresentationAccount, Locale: uitext.ZhTW,
			},
		},
		{
			typ: "buyer_measure_ended", locale: uitext.EN,
			params: `{"measure_id":"0190a000-0000-7000-8000-000000000001","kind":"BUYER_RESTRICTION","cause":"EXPIRED","other_active":true,"occurred_at":"2026-11-23T04:30:00Z"}`,
			want: Rendered{
				Title: "A restriction on your buying features has ended", Body: "A restriction on your buying features expired on 2026/11/23 12:30. Another action on your account is still in effect and is not changed by this notice.",
				DeepLink:     "/en/account/enforcements/0190a000-0000-7000-8000-000000000001",
				Presentation: model.PresentationAccount, Locale: uitext.EN,
			},
		},
		{
			typ: "enforcement_appeal_decided", locale: uitext.ZhTW,
			params: `{"enforcement_id":"0190a000-0000-7000-8000-000000000001","outcome":"ACCEPTED","occurred_at":"2026-11-23T04:30:00Z"}`,
			want: Rendered{
				Title: "申覆結果已出", Body: "平台已於 2026/11/23 12:30 裁定你的申覆成立，該處分已撤銷。",
				DeepLink:     "/account/enforcements/0190a000-0000-7000-8000-000000000001",
				Presentation: model.PresentationAccount, Locale: uitext.ZhTW,
			},
		},
		{
			typ: "enforcement_appeal_decided", locale: uitext.EN,
			params: `{"enforcement_id":"0190a000-0000-7000-8000-000000000001","outcome":"REJECTED","occurred_at":"2026-11-23T04:30:00Z"}`,
			want: Rendered{
				Title: "Your appeal has been decided", Body: "On 2026/11/23 12:30 the platform rejected your appeal. The enforcement action stays in place.",
				DeepLink:     "/en/account/enforcements/0190a000-0000-7000-8000-000000000001",
				Presentation: model.PresentationAccount, Locale: uitext.EN,
			},
		},
	}
	for _, c := range cases {
		e, ok := Lookup(c.typ)
		if !ok {
			t.Fatalf("沒有型別 %s", c.typ)
		}
		got, err := e.Render(c.locale, []byte(c.params))
		if err != nil {
			t.Errorf("%s/%s：%v", c.typ, c.locale, err)
			continue
		}
		if got.Title != c.want.Title || got.Body != c.want.Body || got.Locale != c.want.Locale || got.Presentation != c.want.Presentation ||
			got.DeepLink != c.want.DeepLink || got.ImageKey != "" || got.AggregationKey != "" || len(got.ActorAccounts) != 0 || got.StateHint != model.StateHintNone {
			t.Errorf("%s/%s 的輸出\n got  %+v\n want %+v", c.typ, c.locale, got, c.want)
		}
	}
}

func TestGoldenIdempotencyKeys(t *testing.T) {
	const id = "0190a000-0000-7000-8000-000000000001"
	for typ, c := range map[string]struct{ params, key string }{
		"buyer_measure_issued":  {`{"measure_id":"` + id + `"}`, id},
		"buyer_measure_revised": {`{"measure_id":"` + id + `","revision":3}`, id + "/3"},
		"buyer_measure_ended":   {`{"measure_id":"` + id + `","cause":"EXPIRED"}`, id + "/EXPIRED"},
	} {
		e, _ := Lookup(typ)
		got, err := e.IdempotencyKey([]byte(c.params))
		if err != nil || got != typ+":"+c.key {
			t.Errorf("%s 的冪等鍵 = %q（%v）", typ, got, err)
		}
	}
}

func TestBuyerRestrictionTextsSayWhatIsBlockedAndWhatStays(t *testing.T) {
	e, _ := Lookup("buyer_measure_issued")
	raw, err := json.Marshal(BuyerMeasureIssuedParams{AccountID: idfixture.Account(42), MeasureID: exampleBuyerMeasureID, Kind: BuyerMeasureRestriction, Category: policy.Spam, OccurredAt: exampleAt})
	if err != nil {
		t.Fatal(err)
	}
	got, err := e.Render(uitext.ZhTW, raw)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"不能下單", "寫評價", "聊天", "既有訂單的收貨、售後、付款與取消不受影響"} {
		if !strings.Contains(got.Body, want) {
			t.Errorf("內文缺少 %q：%s", want, got.Body)
		}
	}
}

func TestEveryRenderableValueHasEnglishText(t *testing.T) {
	han := regexp.MustCompile(`\p{Han}`)
	e, _ := Lookup("buyer_measure_issued")
	for _, c := range policy.Values() {
		raw, _ := json.Marshal(BuyerMeasureIssuedParams{MeasureID: exampleBuyerMeasureID, Kind: BuyerMeasureWarning, Category: c, OccurredAt: exampleAt})
		for _, l := range []uitext.Locale{uitext.ZhTW, uitext.EN} {
			got, err := e.Render(l, raw)
			if err != nil {
				t.Errorf("%s/%s：%v", c, l, err)
				continue
			}
			if got.Locale != l {
				t.Errorf("%s/%s 實際用了 %s", c, l, got.Locale)
			}
			if l == uitext.EN && (han.MatchString(got.Title) || han.MatchString(got.Body)) {
				t.Errorf("政策分類 %s 的 en 通知含中文：%q", c, got.Body)
			}
		}
		if l, err := categoryLabel(uitext.EN, c); err != nil || l.Lang() != uitext.EN {
			t.Errorf("categoryLabel(en, %s) = %+v（%v）", c, l, err)
		}
	}
	for label, entries := range wholeRegistries() {
		for _, e := range entries {
			if e.Spec().Broadcast {
				continue
			}
			raw, _, _ := e.ExampleParams()
			got, err := e.RenderLoaded(uitext.EN, raw, e.ExampleLoaded())
			if err != nil || got.Locale != uitext.EN || han.MatchString(got.Title+got.Body) {
				t.Errorf("%s：%s 的 en 範例：%+v（%v）", label, e.Spec().Name, got, err)
			}
		}
	}
}

func TestGoldenAnnouncementRendering(t *testing.T) {
	e, ok := Lookup("announcement")
	if !ok {
		t.Fatal("沒有型別 announcement")
	}
	raw := []byte(`{"announcement_id":"0190a000-0000-7000-8000-0000000000a1"}`)
	loaded := Loaded{Announcement: &AnnouncementText{Title: "Scheduled maintenance", Body: "Down on Sunday."}}
	for _, l := range []uitext.Locale{uitext.ZhTW, uitext.EN, uitext.Locale("ja")} {
		got, err := e.RenderLoaded(l, raw, loaded)
		if err != nil {
			t.Fatalf("%s：%v", l, err)
		}
		if got.Title != "Scheduled maintenance" || got.Body != "Down on Sunday." || got.Locale != uitext.EN ||
			got.Presentation != model.PresentationSystem || got.DeepLink != "" || got.AggregationKey != "" || len(got.ActorAccounts) != 0 {
			t.Errorf("%s 的輸出 %+v", l, got)
		}
	}
	if _, err := e.Render(uitext.EN, raw); err == nil {
		t.Error("沒有 Load 的結果就組字應該失敗，不該組出空文字")
	}
}

type announcementSource struct {
	texts map[ids.AnnouncementID]AnnouncementText
	codes map[ids.StoreID]int64
	calls int
	asked []ids.StoreID
}

func (s *announcementSource) StoreCodes(_ context.Context, storeIDs []ids.StoreID) (map[ids.StoreID]int64, error) {
	s.calls++
	s.asked = append(s.asked, storeIDs...)
	out := map[ids.StoreID]int64{}
	for _, id := range storeIDs {
		if c, ok := s.codes[id]; ok {
			out[id] = c
		}
	}
	return out, nil
}

func (s *announcementSource) Announcements(_ context.Context, idList []ids.AnnouncementID) (map[ids.AnnouncementID]AnnouncementText, error) {
	s.calls++
	out := map[ids.AnnouncementID]AnnouncementText{}
	for _, id := range idList {
		if t, ok := s.texts[id]; ok {
			out[id] = t
		}
	}
	return out, nil
}

func TestLoadResolvesTheAnnouncementsInOneCall(t *testing.T) {
	e, _ := Lookup("announcement")
	known := ids.MustParse[ids.AnnouncementID]("0190a000-0000-7000-8000-0000000000a1")
	missing := uuid.MustParse("0190a000-0000-7000-8000-0000000000a2")
	src := &announcementSource{texts: map[ids.AnnouncementID]AnnouncementText{known: {Title: "t", Body: "b"}}}
	raws := []json.RawMessage{
		[]byte(`{"announcement_id":"` + known.String() + `"}`),
		[]byte(`{"announcement_id":"` + missing.String() + `"}`),
		[]byte(`not json`),
	}
	ld, rowErrs, err := e.Load(context.Background(), src, raws)
	if err != nil || len(ld) != 3 || len(rowErrs) != 3 {
		t.Fatalf("Load = %+v %v（%v）", ld, rowErrs, err)
	}
	if src.calls != 1 {
		t.Errorf("Sources 被呼叫 %d 次，一批只該一次", src.calls)
	}
	if ld[0].Announcement == nil || ld[0].Announcement.Title != "t" || rowErrs[0] != nil {
		t.Errorf("第 0 筆 = %+v（%v）", ld[0], rowErrs[0])
	}
	if ld[1].Announcement != nil || rowErrs[1] != nil {
		t.Errorf("查不到的公告應是零值且不是列錯誤：%+v（%v）", ld[1], rowErrs[1])
	}
	if rowErrs[2] == nil {
		t.Error("壞掉的快照應是列錯誤")
	}
	plain, _ := Lookup("buyer_measure_ended")
	pl, pe, err := plain.Load(context.Background(), nil, []json.RawMessage{[]byte(`{}`)})
	if err != nil || len(pl) != 1 || pl[0] != (Loaded{}) || pe[0] != nil {
		t.Errorf("沒有 Load 的型別應回零值：%+v %v（%v）", pl, pe, err)
	}
}
