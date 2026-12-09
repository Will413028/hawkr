//go:build integration

package discovery

import (
	"context"
	"testing"
)

func TestHomeLayoutSeedHasNineBlocksInBriefOrder(t *testing.T) {
	t.Parallel()
	d := setup(t)
	rows, err := d.Pool().Query(context.Background(), `
SELECT position, kind, collection_id::text, title ->> 'zh-TW', title ->> 'en', intro ->> 'zh-TW', intro ->> 'en'
FROM discovery.home_blocks
ORDER BY position`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	type block struct {
		position     int32
		kind         string
		collectionID *string
		titleZhTW    string
		titleEn      string
		introZhTW    string
		introEn      string
	}
	var got []block
	for rows.Next() {
		var b block
		if err := rows.Scan(&b.position, &b.kind, &b.collectionID, &b.titleZhTW, &b.titleEn, &b.introZhTW, &b.introEn); err != nil {
			t.Fatal(err)
		}
		got = append(got, b)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	wantKinds := []string{"COLLECTION", "COLLECTION", "COLLECTION", "RECOMMENDED_SELLERS", "COLLECTION", "COLLECTION", "COLLECTION", "COLLECTION", "POSTS"}
	wantCollectionIDs := []string{"01a21100-0000-7000-8000-000000000001", "01a21100-0000-7000-8000-000000000002", "01a21100-0000-7000-8000-000000000003", "", "01a21100-0000-7000-8000-000000000004", "01a21100-0000-7000-8000-000000000005", "01a21100-0000-7000-8000-000000000006", "01a21100-0000-7000-8000-000000000007", ""}
	wantTitlesZhTW := []string{"編輯推薦", "新上架", "限時優惠", "推薦店家", "穿搭選品", "3C 新品", "居家好物", "運動戶外", "店家動態"}
	wantTitlesEn := []string{"Editor's picks", "New arrivals", "On sale", "Featured shops", "Fashion", "Tech", "Home & kitchen", "Sports & outdoors", "From the shops"}
	wantIntrosZhTW := []string{"這週我們挑的好物", "剛上架的商品", "有折扣的商品，售完為止", "值得逛逛的店家", "上衣、鞋包一次逛", "手機、耳機與周邊", "讓家裡更好住", "動起來需要的裝備", "店家的最新消息"}
	wantIntrosEn := []string{"Handpicked this week", "Just landed", "Discounted while stocks last", "Shops worth a visit", "Tops, shoes and bags", "Phones, audio and accessories", "For a better home", "Gear to get moving", "Latest from sellers"}
	if len(got) != 9 {
		t.Fatalf("home block count = %d, want 9: %+v", len(got), got)
	}
	for i, b := range got {
		if b.position != int32(i+1) || b.kind != wantKinds[i] || b.titleZhTW != wantTitlesZhTW[i] || b.titleEn != wantTitlesEn[i] || b.introZhTW != wantIntrosZhTW[i] || b.introEn != wantIntrosEn[i] {
			t.Errorf("block %d = %+v", i+1, b)
		}
		if wantCollectionIDs[i] == "" && b.collectionID != nil || wantCollectionIDs[i] != "" && (b.collectionID == nil || *b.collectionID != wantCollectionIDs[i]) {
			t.Errorf("block %d collection_id = %v, want %q", i+1, b.collectionID, wantCollectionIDs[i])
		}
		if wantKinds[i] == "COLLECTION" && b.collectionID == nil {
			t.Errorf("block %d has no collection_id", i+1)
		}
		if wantKinds[i] != "COLLECTION" && b.collectionID != nil {
			t.Errorf("block %d unexpectedly has collection_id %s", i+1, *b.collectionID)
		}
	}
}
