package devseed

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

type Service struct{ db *db.DB }

func New(d *db.DB) *Service {
	if d == nil {
		panic("moderation/devseed: missing dependency")
	}
	return &Service{db: d}
}

var clearSQL = []string{
	`DELETE FROM moderation.snapshot_image_accesses WHERE snapshot_id IN (SELECT evidence_snapshot_id FROM moderation.report_submissions WHERE report_id IN (SELECT id FROM moderation.reports WHERE case_id IN (SELECT id FROM moderation.cases WHERE subject_store_id = ANY($1))) UNION ALL SELECT evidence_snapshot_id FROM moderation.measure_contents WHERE measure_id IN (SELECT id FROM moderation.measures WHERE store_id = ANY($1)) UNION ALL SELECT evidence_snapshot_id FROM moderation.match_reviews WHERE store_id = ANY($1) OR source_measure_id IN (SELECT id FROM moderation.measures WHERE store_id = ANY($1)))`,
	`DELETE FROM moderation.evidence_accesses WHERE request_id IN (SELECT id FROM moderation.measure_requests WHERE measure_id IN (SELECT id FROM moderation.measures WHERE store_id = ANY($1))) OR inquiry_id IN (SELECT id FROM moderation.case_inquiries WHERE store_id = ANY($1))`,
	`DELETE FROM moderation.measure_request_evidence WHERE request_id IN (SELECT id FROM moderation.measure_requests WHERE measure_id IN (SELECT id FROM moderation.measures WHERE store_id = ANY($1)))`,
	`DELETE FROM moderation.measure_requests WHERE measure_id IN (SELECT id FROM moderation.measures WHERE store_id = ANY($1))`,
	`DELETE FROM moderation.match_correction_reactivations WHERE correction_id IN (SELECT id FROM moderation.match_corrections WHERE measure_id IN (SELECT id FROM moderation.measures WHERE store_id = ANY($1)) OR match_review_id IN (SELECT id FROM moderation.match_reviews WHERE store_id = ANY($1) OR source_measure_id IN (SELECT id FROM moderation.measures WHERE store_id = ANY($1)) OR measure_id IN (SELECT id FROM moderation.measures WHERE store_id = ANY($1))))`,
	`DELETE FROM moderation.match_corrections WHERE measure_id IN (SELECT id FROM moderation.measures WHERE store_id = ANY($1)) OR match_review_id IN (SELECT id FROM moderation.match_reviews WHERE store_id = ANY($1) OR source_measure_id IN (SELECT id FROM moderation.measures WHERE store_id = ANY($1)) OR measure_id IN (SELECT id FROM moderation.measures WHERE store_id = ANY($1)))`,
	`DELETE FROM moderation.match_reviews WHERE store_id = ANY($1) OR source_measure_id IN (SELECT id FROM moderation.measures WHERE store_id = ANY($1)) OR measure_id IN (SELECT id FROM moderation.measures WHERE store_id = ANY($1))`,
	`DELETE FROM moderation.measure_linked_reviews WHERE measure_id IN (SELECT id FROM moderation.measures WHERE store_id = ANY($1))`,
	`DELETE FROM moderation.governance_notes WHERE measure_id IN (SELECT id FROM moderation.measures WHERE store_id = ANY($1)) OR case_id IN (SELECT id FROM moderation.cases WHERE subject_store_id = ANY($1))`,
	`DELETE FROM moderation.measure_findings WHERE measure_id IN (SELECT id FROM moderation.measures WHERE store_id = ANY($1))`,
	`DELETE FROM moderation.measure_revisions WHERE measure_id IN (SELECT id FROM moderation.measures WHERE store_id = ANY($1))`,
	`DELETE FROM moderation.measure_contents WHERE measure_id IN (SELECT id FROM moderation.measures WHERE store_id = ANY($1))`,
	`DELETE FROM moderation.case_measures WHERE measure_id IN (SELECT id FROM moderation.measures WHERE store_id = ANY($1))`,
	`DELETE FROM moderation.measures WHERE store_id = ANY($1)`,
	`DELETE FROM moderation.finding_authority_orders WHERE violation_id IN (SELECT id FROM moderation.violations WHERE store_id = ANY($1))`,
	`DELETE FROM moderation.authority_target_notice_history WHERE order_id IN (SELECT order_id FROM moderation.authority_order_targets WHERE store_id = ANY($1) OR account_id IN (SELECT account_id FROM seller.pub_store_standings() WHERE store_id = ANY($1)))`,
	`DELETE FROM moderation.authority_order_prepurged_stores WHERE order_id IN (SELECT order_id FROM moderation.authority_order_targets WHERE store_id = ANY($1) OR account_id IN (SELECT account_id FROM seller.pub_store_standings() WHERE store_id = ANY($1)))`,
	`DELETE FROM moderation.authority_order_prepurged_accounts WHERE order_id IN (SELECT order_id FROM moderation.authority_order_targets WHERE store_id = ANY($1) OR account_id IN (SELECT account_id FROM seller.pub_store_standings() WHERE store_id = ANY($1)))`,
	`DELETE FROM moderation.authority_order_missing_evidence WHERE order_id IN (SELECT order_id FROM moderation.authority_order_targets WHERE store_id = ANY($1) OR account_id IN (SELECT account_id FROM seller.pub_store_standings() WHERE store_id = ANY($1)))`,
	`DELETE FROM moderation.authority_order_hold_extensions WHERE order_id IN (SELECT order_id FROM moderation.authority_order_targets WHERE store_id = ANY($1) OR account_id IN (SELECT account_id FROM seller.pub_store_standings() WHERE store_id = ANY($1)))`,
	`DELETE FROM moderation.authority_order_targets WHERE order_id IN (SELECT order_id FROM moderation.authority_order_targets WHERE store_id = ANY($1) OR account_id IN (SELECT account_id FROM seller.pub_store_standings() WHERE store_id = ANY($1)))`,
	`DELETE FROM moderation.authority_orders WHERE id NOT IN (SELECT order_id FROM moderation.authority_order_targets) AND cardinality($1::uuid[]) >= 0`,
	`DELETE FROM moderation.violations WHERE store_id = ANY($1)`,
	`DELETE FROM moderation.evidence_accesses WHERE report_id IN (SELECT id FROM moderation.reports WHERE case_id IN (SELECT id FROM moderation.cases WHERE subject_store_id = ANY($1)))`,
	`DELETE FROM moderation.submission_evidence WHERE report_id IN (SELECT id FROM moderation.reports WHERE case_id IN (SELECT id FROM moderation.cases WHERE subject_store_id = ANY($1)))`,
	`DELETE FROM moderation.report_requests WHERE report_id IN (SELECT id FROM moderation.reports WHERE case_id IN (SELECT id FROM moderation.cases WHERE subject_store_id = ANY($1)))`,
	`DELETE FROM moderation.reporter_daily_counts WHERE reporter_buyer_id IN (SELECT reporter_buyer_id FROM moderation.reports WHERE case_id IN (SELECT id FROM moderation.cases WHERE subject_store_id = ANY($1)))`,
	`DELETE FROM moderation.report_submissions WHERE report_id IN (SELECT id FROM moderation.reports WHERE case_id IN (SELECT id FROM moderation.cases WHERE subject_store_id = ANY($1)))`,
	`DELETE FROM moderation.reports WHERE case_id IN (SELECT id FROM moderation.cases WHERE subject_store_id = ANY($1))`,
	`DELETE FROM moderation.case_inquiry_reply_evidence WHERE inquiry_id IN (SELECT id FROM moderation.case_inquiries WHERE store_id = ANY($1))`,
	`DELETE FROM moderation.case_inquiries WHERE store_id = ANY($1)`,
	`DELETE FROM moderation.cases WHERE subject_store_id = ANY($1)`,
}

const measureIDsSQL = `SELECT id::text FROM moderation.measures WHERE store_id = ANY($1) ORDER BY 1`

const mixedOrdersSQL = `
WITH touching AS (
    SELECT DISTINCT order_id FROM moderation.authority_order_targets
    WHERE store_id = ANY($1) OR account_id IN (SELECT account_id FROM seller.pub_store_standings() WHERE store_id = ANY($1))
)
SELECT t.order_id::text,
       EXISTS (SELECT 1 FROM moderation.authority_order_targets x WHERE x.order_id = t.order_id
               AND CASE WHEN x.store_id IS NULL
                        THEN x.account_id NOT IN (SELECT account_id FROM seller.pub_store_standings() WHERE store_id = ANY($1))
                        ELSE x.store_id <> ALL($1) END),
       EXISTS (SELECT 1 FROM moderation.measures m WHERE m.source_authority_order_id = t.order_id AND m.store_id <> ALL($1)),
       EXISTS (SELECT 1 FROM moderation.finding_authority_orders f JOIN moderation.violations v ON v.id = f.violation_id
               WHERE f.order_id = t.order_id AND v.store_id <> ALL($1))
FROM touching t
ORDER BY 1`

func (s *Service) Clear(ctx context.Context, storeIDs []ids.StoreID) error {
	conn := s.db.Conn(ctx)
	for _, stmt := range clearSQL {
		if _, err := conn.Exec(ctx, stmt, storeIDs); err != nil {
			return fmt.Errorf("moderation：清除種子店家的使用痕跡：%w", err)
		}
	}
	return nil
}

func (s *Service) MeasureIDs(ctx context.Context, storeIDs []ids.StoreID) ([]string, error) {
	return lines(ctx, s.db.Conn(ctx), measureIDsSQL, func(rows scanner) (string, error) {
		var id string
		err := rows.Scan(&id)
		return id, err
	}, storeIDs)
}

func (s *Service) MixedAuthorityOrders(ctx context.Context, ids []ids.StoreID) ([]string, error) {
	conn := s.db.Conn(ctx)
	mixed, err := lines(ctx, conn, mixedOrdersSQL, func(rows scanner) (string, error) {
		var id string
		var targets, derived, findings bool
		if err := rows.Scan(&id, &targets, &derived, &findings); err != nil {
			return "", err
		}
		var what []string
		if targets {
			what = append(what, "有不碰種子的對象")
		}
		if derived {
			what = append(what, "非種子店家的措施依它而生")
		}
		if findings {
			what = append(what, "非種子店家的認定引用它")
		}
		if len(what) == 0 {
			return "", nil
		}
		return fmt.Sprintf("  主管機關來函 %s：%s", id, strings.Join(what, "、")), nil
	}, ids)
	if err != nil {
		return nil, err
	}
	mixed = slices.DeleteFunc(mixed, func(l string) bool { return l == "" })
	return mixed, nil
}

type scanner interface{ Scan(dest ...any) error }

func lines(ctx context.Context, conn db.DBTX, query string, line func(scanner) (string, error), args ...any) ([]string, error) {
	rows, err := conn.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("moderation：檢查種子的前提：%w", err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		l, err := line(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}
