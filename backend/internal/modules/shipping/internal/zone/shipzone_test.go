package zone

import (
	"uuid"

	"errors"
	"testing"

	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/postaladdr"
	"github.com/Will413028/hawkr/backend/internal/platform/twaddr"
)

func notServedProfile() Profile {
	return Profile{Zones: []Zone{
		{ID: oid(1), Name: "本島", Members: []Member{{RegionCode: "TW"}}},
		{ID: oid(2), Name: "離島", Members: []Member{{RegionCode: "TW", AdministrativeArea: "10016"}, {RegionCode: "TW", AdministrativeArea: "10014", Locality: "10014160"}}},
		{ID: oid(3), Name: "日本", Members: []Member{{RegionCode: "JP"}}},
	}}
}

func TestResolvePicksTheZoneOfTheAddress(t *testing.T) {
	p := Profile{Zones: []Zone{
		{ID: oid(1), Name: "澎湖與蘭嶼", Members: []Member{{RegionCode: "TW", AdministrativeArea: "10016"}, {RegionCode: "TW", AdministrativeArea: "10014", Locality: "10014160"}}},
		{ID: oid(2), Name: "日本", Members: []Member{{RegionCode: "JP"}}},
		{ID: oid(3), Name: "台灣其他", Members: []Member{{RegionCode: "TW", AdministrativeArea: "63000"}}},
	}}
	for _, c := range []struct {
		name string
		dest postaladdr.Address
		want int
	}{
		{"縣市成員命中澎湖縣", postaladdr.Address{RegionCode: "TW", AdministrativeArea: "10016", Locality: "10016010"}, 1},
		{"鄉鎮成員命中蘭嶼", postaladdr.Address{RegionCode: "TW", AdministrativeArea: "10014", Locality: "10014160"}, 1},
		{"國家成員命中日本", postaladdr.Address{RegionCode: "JP"}, 2},
		{"另一個縣市成員", postaladdr.Address{RegionCode: "TW", AdministrativeArea: "63000", Locality: "63000010"}, 3},
	} {
		t.Run(c.name, func(t *testing.T) {
			got, err := Resolve(p, c.dest)
			if err != nil {
				t.Fatal(err)
			}
			if got.ID != oid(c.want) {
				t.Fatalf("zone = %s，預期 %d", got.ID, c.want)
			}
		})
	}
}

func TestResolveUsesTheLocalityLevelOfAMember(t *testing.T) {
	p := Profile{Zones: []Zone{
		{ID: oid(1), Name: "蘭嶼", Members: []Member{{RegionCode: "TW", AdministrativeArea: "10014", Locality: "10014160"}}},
		{ID: oid(2), Name: "其他", IsRestOfWorld: true},
	}}
	got, err := Resolve(p, postaladdr.Address{RegionCode: "TW", AdministrativeArea: "10014", Locality: "10014160"})
	if err != nil || got.ID != oid(1) {
		t.Fatalf("蘭嶼：%+v %v", got, err)
	}
	got, err = Resolve(p, postaladdr.Address{RegionCode: "TW", AdministrativeArea: "10014", Locality: "10014010"})
	if err != nil || got.ID != oid(2) {
		t.Fatalf("同縣市的其他鄉鎮要落到其他地區：%+v %v", got, err)
	}
}

func TestResolveFallsBackToRestOfWorldOnlyWhenNothingMatches(t *testing.T) {
	p := Profile{Zones: []Zone{
		{ID: oid(1), Name: "其他", IsRestOfWorld: true},
		{ID: oid(2), Name: "台灣", Members: []Member{{RegionCode: "TW"}}},
	}}
	got, err := Resolve(p, postaladdr.Address{RegionCode: "TW"})
	if err != nil || got.ID != oid(2) {
		t.Fatalf("有成員命中時不能用其他地區：%+v %v", got, err)
	}
	got, err = Resolve(p, postaladdr.Address{RegionCode: "US"})
	if err != nil || got.ID != oid(1) {
		t.Fatalf("未命中要用其他地區：%+v %v", got, err)
	}
}

func TestResolveRefusesADestinationNoZoneServes(t *testing.T) {
	_, err := Resolve(notServedProfile(), postaladdr.Address{RegionCode: "US"})
	var e *apperr.Error
	if err == nil || !asApperr(err, &e) || e.Reason != apperr.ReasonDestinationNotServed {
		t.Fatalf("err = %v", err)
	}
}

func asApperr(err error, target **apperr.Error) bool {
	return errors.As(err, target)
}

func TestOverlapIsHierarchical(t *testing.T) {
	tw := Member{RegionCode: "TW"}
	penghu := Member{RegionCode: "TW", AdministrativeArea: "10016"}
	lanyu := Member{RegionCode: "TW", AdministrativeArea: "10014", Locality: "10014160"}
	taitung := Member{RegionCode: "TW", AdministrativeArea: "10014"}
	for _, c := range []struct {
		name string
		a, b Member
		want bool
	}{
		{"國家包含縣市", tw, penghu, true},
		{"縣市包含鄉鎮", taitung, lanyu, true},
		{"不同縣市", penghu, taitung, false},
		{"不同國家", tw, Member{RegionCode: "JP"}, false},
		{"同一個成員", lanyu, lanyu, true},
		{"同縣市不同鄉鎮", lanyu, Member{RegionCode: "TW", AdministrativeArea: "10014", Locality: "10014110"}, false},
	} {
		if got := Overlap(c.a, c.b); got != c.want || Overlap(c.b, c.a) != c.want {
			t.Errorf("%s：Overlap = %v，預期 %v", c.name, got, c.want)
		}
	}
}

func TestOffshoreIslandTemplateCodesExistInTwaddr(t *testing.T) {
	ts := Templates()
	if len(ts) != 1 || ts[0].Key != TemplateTaiwanOffshoreIslands {
		t.Fatalf("templates = %+v", ts)
	}
	counties := map[string]bool{}
	for _, m := range ts[0].Members {
		if m.RegionCode != "TW" {
			t.Fatalf("成員國別：%+v", m)
		}
		county, ok := twaddr.CountyByCode(m.AdministrativeArea)
		if !ok {
			t.Fatalf("縣市代碼不在 twaddr：%+v", m)
		}
		counties[county.Name] = true
		if m.Locality != "" {
			town, ok := twaddr.TownByCode(m.Locality)
			if !ok || town.CountyCode != m.AdministrativeArea {
				t.Fatalf("鄉鎮代碼不在 twaddr 或不屬於縣市：%+v", m)
			}
		}
	}
	for _, want := range []string{"澎湖縣", "金門縣", "連江縣"} {
		if !counties[want] {
			t.Errorf("範本缺 %s", want)
		}
	}
	towns := map[string]bool{}
	for _, m := range ts[0].Members {
		if m.Locality != "" {
			town, _ := twaddr.TownByCode(m.Locality)
			towns[town.Name] = true
		}
	}
	for _, want := range []string{"綠島鄉", "蘭嶼鄉", "琉球鄉"} {
		if !towns[want] {
			t.Errorf("範本缺 %s", want)
		}
	}
}

func TestTemplatesReturnsACopy(t *testing.T) {
	a := Templates()
	a[0].Members[0].RegionCode = "XX"
	if Templates()[0].Members[0].RegionCode != "TW" {
		t.Fatal("範本資料被呼叫端改到")
	}
}

func oid(n int) uuid.UUID { return uuid.UUID{6: 0x70, 8: 0x80, 15: byte(n)} }
