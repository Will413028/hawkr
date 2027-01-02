//go:build integration

package moderation

import (
	"context"
	"fmt"
	"testing"
	"time"
)

func (f *fixture) pubReviewItems(t *testing.T, at time.Time) []reviewRow {
	t.Helper()
	ctx := context.Background()
	rows, err := f.db.Conn(ctx).Query(ctx, `SELECT kind, item_id, report_id, case_id, inquiry_id, authority_order_id, target_position, account_id,
		measure_id, request_id, kyc_application_id, match_review_id, store_id, store_name, start_at, due_at
		FROM seller.pub_review_items($1::timestamptz)
		UNION ALL SELECT kind, item_id, report_id, case_id, inquiry_id, authority_order_id, target_position, account_id,
		measure_id, request_id, NULL::uuid, match_review_id, store_id, NULL::text, start_at, due_at
		FROM moderation.pub_review_items($1::timestamptz)`, at)
	must(t, err)
	defer rows.Close()
	var out []reviewRow
	for rows.Next() {
		var r reviewRow
		must(t, rows.Scan(&r.Kind, &r.ItemID, &r.ReportID, &r.CaseID, &r.InquiryID, &r.AuthorityOrderID, &r.Position, &r.AccountID,
			&r.MeasureID, &r.RequestID, &r.KYCID, &r.MatchReviewID, &r.StoreID, &r.StoreName, &r.Start, &r.Due))
		out = append(out, r)
	}
	must(t, rows.Err())
	return append(out, f.sharedBankRows(t, at)...)
}

func ptrStr[T any](p *T) string {
	if p == nil {
		return "NULL"
	}
	return fmt.Sprint(*p)
}

func rowKey(r reviewRow) string {
	ts := func(t *time.Time) string {
		if t == nil {
			return "NULL"
		}
		return t.UTC().Format(time.RFC3339Nano)
	}
	return fmt.Sprintf("%s|%s|%s|%s|%s|%s|%s|%s|%s|%s|%s|%s|%s|%s|%s|%s", r.Kind, r.ItemID, ptrStr(r.ReportID), ptrStr(r.CaseID), ptrStr(r.InquiryID),
		ptrStr(r.AuthorityOrderID), ptrStr(r.Position), ptrStr(r.AccountID), ptrStr(r.MeasureID), ptrStr(r.RequestID), ptrStr(r.KYCID), ptrStr(r.MatchReviewID),
		ptrStr(r.StoreID), ptrStr(r.StoreName), ts(r.Start), ts(r.Due))
}

func TestPubReviewItemsIsTheUnionOfTheReviewFunctions(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	w := newReviewWorld(t, f)
	for _, tt := range []struct {
		name string
		at   time.Time
	}{{"建完的那一刻", w.at}, {"一週後", w.at.Add(7 * 24 * time.Hour)}} {
		f.now = tt.at
		goSets := f.goReviewSets(t)
		pub := f.pubReviewItems(t, tt.at)

		pubSets := map[string]map[string]string{}
		for _, k := range reviewKinds {
			pubSets[k.kind] = map[string]string{}
		}
		for _, r := range pub {
			set, ok := pubSets[r.Kind]
			if !ok {
				t.Errorf("%s：pub_review_items 有不在 reviewKinds 裡的種類 %q（%s）", tt.name, r.Kind, r.ItemID)
				continue
			}
			if _, dup := set[r.ItemID]; dup {
				t.Errorf("%s：%s %s 在 pub_review_items 重複", tt.name, r.Kind, r.ItemID)
			}
			set[r.ItemID] = rowKey(r)
		}

		total := 0
		for _, k := range reviewKinds {
			fnRows := f.reviewSet(t, k.fn, tt.at)
			total += len(fnRows)
			if len(pubSets[k.kind]) != len(goSets[k.kind]) {
				t.Errorf("%s／%s：pub_review_items %d 個，判定式 %d 個", tt.name, k.kind, len(pubSets[k.kind]), len(goSets[k.kind]))
			}
			for id := range pubSets[k.kind] {
				if !goSets[k.kind][id] {
					t.Errorf("%s／%s：%s 在 pub_review_items 裡，判定式說不是", tt.name, k.kind, id)
				}
			}
			for id := range goSets[k.kind] {
				if _, ok := pubSets[k.kind][id]; !ok {
					t.Errorf("%s／%s：%s 判定式說是，pub_review_items 裡沒有", tt.name, k.kind, id)
				}
			}
			for id, got := range pubSets[k.kind] {
				fr, ok := fnRows[id]
				if !ok {
					t.Errorf("%s／%s：%s 在 pub_review_items 裡，%s 沒有", tt.name, k.kind, id, k.fn)
					continue
				}
				if want := rowKey(fr); got != want {
					t.Errorf("%s／%s：%s 的列與 %s 不同\n  pub: %s\n  fn:  %s", tt.name, k.kind, id, k.fn, got, want)
				}
			}
			if tt.name == "一週後" && len(pubSets[k.kind]) == 0 {
				t.Errorf("%s／%s：資料集裡沒有成員，比對是空轉", tt.name, k.kind)
			}
		}
		if len(pub) != total {
			t.Errorf("%s：pub_review_items %d 列，%d 支函式合計 %d 列", tt.name, len(pub), len(reviewKinds), total)
		}
		for _, r := range pub {
			if r.Start == nil || r.Due == nil || r.Due.Before(*r.Start) {
				t.Errorf("%s：%s %s 的開始 %s、期限 %s", tt.name, r.Kind, r.ItemID, fmtTime(r.Start), fmtTime(r.Due))
			}
		}
	}
}
