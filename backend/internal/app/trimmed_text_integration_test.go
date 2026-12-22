//go:build integration

package app

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Will413028/hawkr/backend/internal/arch"
	"github.com/Will413028/hawkr/backend/internal/platform/migrate"
	"github.com/Will413028/hawkr/backend/internal/platform/trimtext"
)

type trimmedColumn struct {
	table, column, constraint string
	extra                     map[string]any
}

const hideTarget = "00000000-0000-7000-8000-000000000001"

var sellerEpoch = time.Date(2026, 10, 29, 0, 0, 0, 0, time.UTC)

var orderingOrderTrimExtra = map[string]any{
	"source_kind":              "CATALOG",
	"checkout_id":              hideTarget,
	"shipping_option_handle":   "1",
	"shipping_option_name":     "宅配",
	"shipping_option_combined": false,
}

var trimmedColumns = []trimmedColumn{
	{table: "bizcalendar.days", column: "note", constraint: "days_note_check"},
	{table: "identity.admin_role_events", column: "reason", constraint: "admin_role_events_reason_check"},
	{table: "identity.account_suspensions", column: "reason_text", constraint: "account_suspensions_reason_text_check"},
	{table: "identity.account_suspensions", column: "source_ref", constraint: "account_suspensions_source_ref_check"},
	{table: "identity.account_suspensions", column: "release_reason", constraint: "account_suspensions_release_reason_check",
		extra: map[string]any{"released_at": sellerEpoch, "suspended_at": sellerEpoch}},
	{table: "accountdeletion.request_attempts", column: "reason", constraint: "request_attempts_reason_check",
		extra: map[string]any{"requester": "ADMIN", "operator_admin_id": 1}},
	{table: "catalog.products", column: "title", constraint: "products_title_check"},
	{table: "catalog.product_option_axes", column: "name", constraint: "option_axes_name_check"},
	{table: "catalog.product_option_values", column: "value", constraint: "option_values_value_check"},
	{table: "seller.stores", column: "store_name", constraint: "stores_store_name_check"},
	{table: "seller.stores", column: "contact_name", constraint: "stores_contact_name_check", extra: map[string]any{"store_name": "店"}},
	{table: "seller.measures", column: "statement_to_seller", constraint: "measures_statement_check",
		extra: map[string]any{"automated_detection": false, "automated_decision": "NOT", "created_by_admin_id": int64(1)}},
	{table: "seller.measure_revisions", column: "statement_to_seller", constraint: "measure_revisions_statement_check", extra: map[string]any{"admin_id": int64(1)}},
	{table: "seller.measure_requests", column: "reason", constraint: "measure_requests_reason_check"},
	{table: "seller.measure_requests", column: "decision_reason", constraint: "measure_requests_decision_reason_text_check",
		extra: map[string]any{"state": "ACCEPTED", "decided_by_admin_id": int64(1), "decided_at": sellerEpoch, "submitted_at": sellerEpoch}},
	{table: "seller.authority_orders", column: "revoke_reason", constraint: "authority_orders_revoke_reason_text_check",
		extra: map[string]any{"revoked_at": sellerEpoch, "registered_at": sellerEpoch, "revoked_by_admin_id": int64(1)}},
	{table: "seller.cases", column: "decision_note", constraint: "cases_decision_note_text_check",
		extra: map[string]any{"closed_at": sellerEpoch, "opened_at": sellerEpoch, "closed_by_admin_id": int64(1), "close_reason": "DECIDED", "decision": "ACTION_TAKEN"}},
	{table: "seller.prospects", column: "display_name", constraint: "prospects_display_name_check"},
	{table: "seller.prospect_contacts", column: "value", constraint: "prospect_contacts_value_check"},
	{table: "social.hides", column: "reason_text", constraint: "hides_reason_text_check", extra: map[string]any{"comment_id": hideTarget}},
	{table: "social.hides", column: "source_ref", constraint: "hides_source_ref_check", extra: map[string]any{"comment_id": hideTarget}},
	{table: "social.hides", column: "restore_reason", constraint: "hides_restore_reason_check",
		extra: map[string]any{"comment_id": hideTarget, "restored_at": time.Date(2026, 10, 23, 0, 0, 0, 0, time.UTC), "restored_by": int64(1)}},
	{table: "notification.announcements", column: "title", constraint: "announcements_title_check"},
	{table: "notification.announcements", column: "body", constraint: "announcements_body_check"},
	{table: "social.sanctions", column: "reason_text", constraint: "sanctions_reason_text_check"},
	{table: "social.sanctions", column: "source_ref", constraint: "sanctions_source_ref_check"},
	{table: "review.reviews", column: "content", constraint: "reviews_content_check"},
	{table: "review.reviews", column: "reply_content", constraint: "reviews_reply_content_check", extra: map[string]any{"replied_at": sellerEpoch}},
	{table: "review.hides", column: "reason_text", constraint: "hides_reason_text_check"},
	{table: "review.hides", column: "source_ref", constraint: "hides_source_ref_check"},
	{table: "review.hides", column: "restore_reason", constraint: "hides_restore_reason_check",
		extra: map[string]any{"restored_at": time.Date(2026, 10, 23, 0, 0, 0, 0, time.UTC), "restored_by": int64(1)}},
	{table: "crm.tags", column: "name", constraint: "tags_name_check"},
	{table: "coupon.coupon_campaigns", column: "title", constraint: "campaigns_title_check",
		extra: map[string]any{"discount_type": "CASH", "discount_amount": int64(100), "issuer_type": "ADMIN", "issuer_admin_id": int64(1), "target_type": "ALL"}},
	{table: "coupon.coupon_redemption_logs", column: "reason", constraint: "redemption_logs_reason_check"},
	{table: "imageai.styles", column: "name", constraint: "styles_name_check"},
	{table: "imageai.styles", column: "label", constraint: "styles_label_check"},
	{table: "imageai.styles", column: "prompt", constraint: "styles_prompt_check"},
	{table: "imageai.quotas", column: "memo", constraint: "quotas_memo_check"},
	{table: "im.messages", column: "content", constraint: "messages_content_check"},
	{table: "im.hides", column: "reason_text", constraint: "hides_reason_text_check"},
	{table: "im.hides", column: "source_ref", constraint: "hides_source_ref_check"},
	{table: "im.hides", column: "restore_reason", constraint: "hides_restore_reason_check",
		extra: map[string]any{"restored_at": time.Date(2026, 10, 23, 0, 0, 0, 0, time.UTC), "restored_by": int64(1)}},
	{table: "moderation.reports", column: "description", constraint: "reports_description_check", extra: map[string]any{"reporter_buyer_id": int64(1)}},
	{table: "moderation.cases", column: "reverse_reason", constraint: "cases_reverse_reason_check",
		extra: map[string]any{"reversed_at": sellerEpoch.Add(time.Hour), "reversed_by_admin_id": int64(1), "closed_at": sellerEpoch, "opened_at": sellerEpoch,
			"decision": "VIOLATION", "decision_category": "SPAM", "decision_action": "HIDE", "decided_by_admin_id": int64(1)}},
	{table: "social.post_schedules", column: "scheduled_by_ref", constraint: "post_schedules_by_ref_check"},
	{table: "social.posts", column: "body", constraint: "posts_body_check"},
	{table: "social.comments", column: "body", constraint: "comments_body_check"},
	{table: "social.forum_entries", column: "body", constraint: "forum_entries_body_check"},
	{table: "procurement.request_revisions", column: "item", constraint: "request_revisions_item_check"},
	{table: "procurement.request_revisions", column: "item_resolution_label", constraint: "request_revisions_resolution_label_check", extra: map[string]any{"item_resolution_kind": "BUYER_DESCRIBED"}},
	{table: "procurement.request_revisions", column: "unit", constraint: "request_revisions_unit_check"},
	{table: "procurement.request_revisions", column: "packaging", constraint: "request_revisions_packaging_check"},
	{table: "procurement.request_ship_tos", column: "receiver_name", constraint: "request_ship_tos_receiver_name_check", extra: map[string]any{"receiver_phone": "0912345678", "postal_code": "110", "address_line1": "路"}},
	{table: "procurement.request_ship_tos", column: "receiver_phone", constraint: "request_ship_tos_receiver_phone_check", extra: map[string]any{"receiver_name": "名", "postal_code": "110", "address_line1": "路"}},
	{table: "procurement.conversations", column: "title", constraint: "conversations_title_check"},
	{table: "procurement.conversations", column: "last_message_preview", constraint: "conversations_preview_check"},
	{table: "procurement.turns", column: "buyer_message", constraint: "turns_buyer_message_check"},
	{table: "procurement.turns", column: "assistant_reply", constraint: "turns_assistant_reply_check"},
	{table: "procurement.rfq_publication_approvals", column: "buyer_note", constraint: "rfq_publication_approvals_note_check"},
	{table: "procurement.seller_response_versions", column: "spec_note", constraint: "seller_response_versions_spec_note_check"},
	{table: "procurement.seller_response_versions", column: "unit_basis_unit", constraint: "seller_response_versions_unit_basis_unit_check"},
	{table: "procurement.seller_response_versions", column: "offered_quantity_unit", constraint: "seller_response_versions_offered_unit_check"},
	{table: "procurement.seller_response_versions", column: "conversion_basis", constraint: "seller_response_versions_conversion_basis_check"},
	{table: "procurement.seller_response_versions", column: "terms_note", constraint: "seller_response_versions_terms_check"},
	{table: "procurement.seller_response_versions", column: "deviation_disclosure", constraint: "seller_response_versions_deviation_check"},
	{table: "procurement.seller_responses", column: "withdrawn_reason_code", constraint: "seller_responses_withdrawn_reason_code_check",
		extra: map[string]any{"withdrawn_version": int32(1), "withdrawn_at": sellerEpoch}},
	{table: "procurement.seller_responses", column: "write_closed_reason_code", constraint: "seller_responses_write_closed_reason_code_check",
		extra: map[string]any{"write_closed_reason": "DECLINED", "write_closed_at": sellerEpoch}},
	{table: "procurement.agent_run_inputs", column: "buyer_message", constraint: "agent_run_inputs_message_check"},
	{table: "procurement.agent_run_inputs", column: "option_id", constraint: "agent_run_inputs_option_check"},
	{table: "ordering.orders", column: "receiver_name", constraint: "orders_receiver_name_check", extra: orderingOrderTrimExtra},
	{table: "ordering.orders", column: "receiver_phone", constraint: "orders_receiver_phone_check", extra: orderingOrderTrimExtra},
	{table: "ordering.orders", column: "buyer_note", constraint: "orders_buyer_note_check", extra: orderingOrderTrimExtra},
}

func TestTrimmedTextChecksUseTheCanonicalPattern(t *testing.T) {
	ctx := context.Background()
	d := pg.NewDB(t)
	mods := migrations()
	if err := migrate.Apply(ctx, d, mods); err != nil {
		t.Fatal(err)
	}
	schemas := make([]string, 0, len(mods))
	for _, m := range mods {
		schemas = append(schemas, m.Name)
	}
	canonical := regexp.MustCompile(`\b([a-z_][a-z0-9_]*) !~ '` + regexp.QuoteMeta(trimtext.Pattern) + `'::text`)

	rows, err := d.Pool().Query(ctx, `
		SELECT c.conrelid::regclass::text, c.conname, pg_get_constraintdef(c.oid)
		  FROM pg_constraint c JOIN pg_namespace n ON n.oid = c.connamespace
		 WHERE c.contype = 'c' AND n.nspname = ANY($1) ORDER BY 1, 2`, schemas)
	if err != nil {
		t.Fatal(err)
	}
	type check struct{ Table, Name, Def string }
	checks, err := pgx.CollectRows(rows, pgx.RowToStructByPos[check])
	if err != nil {
		t.Fatal(err)
	}
	if len(checks) < 100 {
		t.Fatalf("只讀到 %d 個 CHECK，檢查範圍不對", len(checks))
	}
	found := map[string]string{}
	for _, c := range checks {
		for _, m := range canonical.FindAllStringSubmatch(c.Def, -1) {
			found[c.Table+"."+m[1]] = c.Name
		}
		rest := canonical.ReplaceAllString(c.Def, "")
		for _, v := range arch.CheckTrimmedText(c.Table, c.Name, c.Def) {
			t.Errorf("%s：%s", v, c.Def)
		}
		if r, ok := spaceOutsidePattern(rest); ok {
			t.Errorf("%s 的 %s 另外列了空白碼位 %U，頭尾空白只能用 trimtext.Check：%s", c.Table, c.Name, r, c.Def)
		}
	}
	want := map[string]string{}
	for _, col := range trimmedColumns {
		want[col.table+"."+col.column] = col.constraint
	}
	if !maps.Equal(found, want) {
		t.Errorf("用 trimtext.Check 的欄位與 trimmedColumns 不同：\nDB：%v\n登記：%v", found, want)
	}

	rows, err = d.Pool().Query(ctx, `SELECT schemaname || '.' || indexname, indexdef FROM pg_indexes WHERE schemaname = ANY($1) ORDER BY 1`, schemas)
	if err != nil {
		t.Fatal(err)
	}
	type index struct{ Name, Def string }
	indexes, err := pgx.CollectRows(rows, pgx.RowToStructByPos[index])
	if err != nil {
		t.Fatal(err)
	}
	for _, ix := range indexes {
		for _, v := range arch.CheckTrimmedText("索引", ix.Name, ix.Def) {
			t.Errorf("%s：%s", v, ix.Def)
		}
	}

	conn, err := d.Pool().Acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Release()
	var spaces []rune
	for r := rune(0); r <= unicode.MaxRune; r++ {
		if unicode.IsSpace(r) {
			spaces = append(spaces, r)
		}
	}
	for i, col := range trimmedColumns {
		t.Run(col.table+"."+col.column, func(t *testing.T) {
			tmp := fmt.Sprintf("trimmed_%d", i)
			if _, err := conn.Exec(ctx, fmt.Sprintf("CREATE TEMP TABLE %s (LIKE %s INCLUDING CONSTRAINTS)", tmp, col.table)); err != nil {
				t.Fatal(err)
			}
			var same bool
			if err := conn.QueryRow(ctx, `
				SELECT pg_get_constraintdef(a.oid) = pg_get_constraintdef(b.oid)
				  FROM pg_constraint a, pg_constraint b
				 WHERE a.conrelid = $1::regclass AND b.conrelid = $2::regclass AND a.conname = $3 AND b.conname = $3`,
				col.table, tmp, col.constraint).Scan(&same); err != nil || !same {
				t.Fatalf("暫時表沒有與 %s 相同的 %s（err = %v）", col.table, col.constraint, err)
			}
			if _, err := conn.Exec(ctx, fmt.Sprintf(`DO $$ DECLARE c text; BEGIN
				FOR c IN SELECT attname FROM pg_attribute WHERE attrelid = '%s'::regclass AND attnum > 0 AND attnotnull LOOP
					EXECUTE format('ALTER TABLE %s ALTER COLUMN %%I DROP NOT NULL', c);
				END LOOP; END $$`, tmp, tmp)); err != nil {
				t.Fatal(err)
			}
			cols := append([]string{col.column}, slices.Sorted(maps.Keys(col.extra))...)
			insert := fmt.Sprintf("INSERT INTO %s (%s) VALUES (%s)", tmp, strings.Join(cols, ", "), placeholders(len(cols)))
			args := func(v string) []any {
				out := []any{v}
				for _, k := range cols[1:] {
					out = append(out, col.extra[k])
				}
				return out
			}
			for _, r := range spaces {
				s := string(r)
				for _, v := range []string{s, s + s, s + "字", "字" + s} {
					_, err := conn.Exec(ctx, insert, args(v)...)
					var pgErr *pgconn.PgError
					if !errors.As(err, &pgErr) || pgErr.Code != "23514" || pgErr.ConstraintName != col.constraint {
						t.Errorf("%+q：要被 %s 擋下，得到 %v", v, col.constraint, err)
					}
				}
				if _, err := conn.Exec(ctx, insert, args("字"+s+"字")...); err != nil {
					t.Errorf("%+q：中間的空白要通過：%v", "字"+s+"字", err)
				}
			}
		})
	}
}

func spaceOutsidePattern(def string) (rune, bool) {
	for _, m := range regexp.MustCompile(`\\u([0-9a-fA-F]{4})`).FindAllStringSubmatch(def, -1) {
		var r rune
		if _, err := fmt.Sscanf(m[1], "%x", &r); err == nil && unicode.IsSpace(r) {
			return r, true
		}
	}
	for _, r := range def {
		if unicode.IsSpace(r) && r != ' ' && r != '\n' {
			return r, true
		}
	}
	return 0, false
}

func placeholders(n int) string {
	ps := make([]string, n)
	for i := range ps {
		ps[i] = fmt.Sprintf("$%d", i+1)
	}
	return strings.Join(ps, ", ")
}
