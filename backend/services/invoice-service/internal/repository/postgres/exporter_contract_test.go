package postgres

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

func repoFile(t *testing.T, rel ...string) string {
	t.Helper()
	path := filepath.Join(rel...)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("讀不到 %s：%v", path, err)
	}
	return string(raw)
}

func exporterQuery(t *testing.T, metricName string) string {
	t.Helper()
	path := filepath.Join("..", "..", "..", "..", "..", "monitoring", "sql-exporter", "sql_exporter.yml")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("讀不到 %s：%v", path, err)
	}
	lines := strings.Split(string(raw), "\n")
	start := -1
	for i, l := range lines {
		if strings.TrimSpace(l) == "- metric_name: "+metricName {
			start = i
			break
		}
	}
	if start < 0 {
		t.Fatalf("sql_exporter.yml 裡找不到 metric %q", metricName)
	}
	for i := start; i < len(lines); i++ {
		if strings.TrimSpace(lines[i]) != "query: |" {
			continue
		}
		indent := len(lines[i]) - len(strings.TrimLeft(lines[i], " "))
		var body []string
		for j := i + 1; j < len(lines); j++ {
			cur := lines[j]
			if strings.TrimSpace(cur) == "" {
				break
			}
			if len(cur)-len(strings.TrimLeft(cur, " ")) <= indent {
				break
			}
			body = append(body, strings.TrimLeft(cur, " "))
		}
		if len(body) == 0 {
			t.Fatalf("metric %q 的 query 區塊是空的", metricName)
		}
		return strings.Join(body, "\n")
	}
	t.Fatalf("metric %q 之後找不到 `query: |` 區塊", metricName)
	return ""
}

func checkConstraintValues(t *testing.T, constraint string) []string {
	t.Helper()
	schema := repoFile(t, "..", "..", "..", "db", "schema", "schema.sql")
	idx := strings.Index(schema, `"`+constraint+`"`)
	if idx < 0 {
		t.Fatalf("schema.sql 裡找不到 CHECK 約束 %q —— 它被改名或刪除了，"+
			"而本檔的整個覆蓋率論證建立在它身上", constraint)
	}
	rest := schema[idx:]
	end := strings.Index(rest, "\n")
	if end < 0 {
		end = len(rest)
	}
	vals := regexp.MustCompile(`'([A-Z_]+)'`).FindAllStringSubmatch(rest[:end], -1)
	if len(vals) == 0 {
		t.Fatalf("CHECK %q 解不出任何字面值（寫法變了？）：%s", constraint, rest[:end])
	}
	out := make([]string, 0, len(vals))
	for _, m := range vals {
		out = append(out, m[1])
	}
	sort.Strings(out)
	return out
}

func statusesIn(query string, domain []string) map[string]bool {
	out := map[string]bool{}
	for _, s := range domain {
		if strings.Contains(query, "'"+s+"'") {
			out[s] = true
		}
	}
	return out
}

func TestDocumentStatusCoverageHasNoSilentTerminal(t *testing.T) {
	domain := checkConstraintValues(t, "chk_invdoc_status")

	onAutomaticLine := statusesIn(exporterQuery(t, "invoice_statutory_deadline_pending"), domain)
	awaitingHuman := statusesIn(exporterQuery(t, "invoice_documents_awaiting_manual"), domain)

	closedStatuses := map[string]string{
		"ISSUED":                 "發票已開出，法定義務已履行；後續作廢／折讓各有自己的 operation 與指標",
		"VOIDED":                 "作廢已完成並經 invoice_query 確認（C0501）",
		"SUPERSEDED":             "已被重開的新文件取代，新文件自己會落進 ① 或 ②",
		"CANCELLED_BEFORE_ISSUE": "ADM 雙人確認本單不需開立，invoice_admin_audit_logs 留有理由",
		"NOT_APPLICABLE":         "合法的「不開票」路徑（零元／免用發票賣家／切點前訂單），not_applicable_reason 必填",
		"RESOLVED_EXTERNALLY":    "賣家已自行開立並回報號碼，平台不再有開立義務",
		"VOIDING":                "由驅動它的 VOID operation 在 M6 上代表；前提已於 #3073 重驗成立（見上方註解）",
	}

	var uncovered []string
	for _, s := range domain {
		n := 0
		if onAutomaticLine[s] {
			n++
		}
		if awaitingHuman[s] {
			n++
		}
		if _, ok := closedStatuses[s]; ok {
			n++
		}
		if n == 0 {
			uncovered = append(uncovered, s)
		}
	}
	if len(uncovered) > 0 {
		t.Fatalf("🔴 invoice_documents 的狀態 %v 沒有任何指標數得到，也沒有被宣告為已結案。\n"+
			"一份停在這些狀態的文件，法定上傳期限照樣在倒數，而沒有任何告警會亮。\n"+
			"這正是 AWAITING_MANUAL 在 2026-08-31 之前的處境（M6／M7／M8／M30／M31 與 "+
			"invoice_issue_total 六者全盲）。\n"+
			"修法二選一：① 納入 M7 或 M32 的述詞 ② 在 closedStatuses 寫下「為什麼沒有人需要再看它」。",
			uncovered)
	}

	for s := range closedStatuses {
		found := false
		for _, d := range domain {
			if d == s {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("closedStatuses 列了 %q，但 chk_invdoc_status 的值域沒有它 —— "+
				"這條理由從來沒有被套用到任何東西上", s)
		}
	}

	for _, s := range domain {
		if onAutomaticLine[s] && awaitingHuman[s] {
			t.Errorf("狀態 %q 同時落在 M7 與 M32 —— 兩者是**交棒**不是重疊", s)
		}
	}
}

func TestStatutoryDeadlineHandoverIsLossless(t *testing.T) {
	domain := checkConstraintValues(t, "chk_invdoc_status")
	m7 := statusesIn(exporterQuery(t, "invoice_statutory_deadline_pending"), domain)
	m32 := statusesIn(exporterQuery(t, "invoice_documents_awaiting_manual"), domain)

	if !m32["AWAITING_MANUAL"] {
		t.Fatal("M32 的述詞不含 AWAITING_MANUAL —— 那正是它存在的唯一理由")
	}

	queries := repoFile(t, "..", "..", "..", "db", "queries", "invoice_documents.sql")
	idx := strings.Index(queries, "name: MarkInvoiceDocumentAwaitingManual")
	if idx < 0 {
		t.Fatal("找不到 MarkInvoiceDocumentAwaitingManual —— 它被改名了，本檢查的錨失效")
	}
	stmt := queries[idx:]
	if end := strings.Index(stmt, ";"); end > 0 {
		stmt = stmt[:end]
	}
	whereIdx := strings.Index(stmt, "AND status IN")
	if whereIdx < 0 {
		t.Fatalf("MarkInvoiceDocumentAwaitingManual 的 allowed-from 解不出來（寫法變了）：\n%s", stmt)
	}
	from := statusesIn(stmt[whereIdx:], domain)
	if len(from) == 0 {
		t.Fatalf("allowed-from 是空集合？\n%s", stmt[whereIdx:])
	}

	for s := range from {
		if !m7[s] {
			t.Errorf("🔴 %q → AWAITING_MANUAL 是合法轉換，但 %q **不在** M7 的述詞內。\n"+
				"這代表該列在轉換前就已經沒有法定期限告警在看它了 —— 交棒的上游是斷的。", s, s)
		}
	}
}

func TestComplaintStatusCoverageHasNoSilentTerminal(t *testing.T) {
	domain := checkConstraintValues(t, "chk_invcomp_status")
	unresolved := statusesIn(exporterQuery(t, "invoice_complaints_unresolved"), domain)

	closedStatuses := map[string]string{
		"RESOLVED":            "已結案；chk_invcomp_resolved_pair 保證 resolved_at 非空",
		"VIOLATION_CONFIRMED": "已裁決為違規並計入 90 天 3 次停權；chk_invcomp_violation_needs_decider 保證有裁決者",
		"WITHDRAWN":           "買家自行撤回，平台無後續義務",
	}

	var uncovered []string
	for _, s := range domain {
		if unresolved[s] {
			continue
		}
		if _, ok := closedStatuses[s]; ok {
			continue
		}
		uncovered = append(uncovered, s)
	}
	if len(uncovered) > 0 {
		t.Fatalf("🔴 invoice_complaints 的狀態 %v 沒有任何指標數得到，也沒有被宣告為已結案。\n"+
			"一則卡住的申訴 ＝ 一位買家始終沒拿到法定憑證，而賣家的違規計數也停在未定。\n"+
			"修法二選一：① 納入 M33 invoice_complaints_unresolved 的述詞 "+
			"② 在 closedStatuses 寫下「為什麼沒有人需要再看它」。", uncovered)
	}

	for s := range closedStatuses {
		found := false
		for _, d := range domain {
			if d == s {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("closedStatuses 列了 %q，但 chk_invcomp_status 的值域沒有它", s)
		}
	}

	if !unresolved["ESCALATED_TO_ADM"] {
		t.Error("🔴 M33 的述詞不含 ESCALATED_TO_ADM —— 那是本表唯一連時間欄都沒有的等人狀態，" +
			"少了它，一則升級到 ADM 的申訴可以無限期躺著而沒有任何訊號")
	}
}

func TestAdjustmentStatusCoverageHasNoSilentTerminal(t *testing.T) {
	domain := checkConstraintValues(t, "chk_invadj_status")

	stuck := statusesIn(exporterQuery(t, "invoice_adjustment_stuck_rows"), domain)

	closed := map[string]string{
		"COMPLETED": "折讓／作廢已生效，累計已落帳（I4 的單句 CAS 與逐行 allowanced_amount）",
		"CANCELLED": "已決定不做；uq_invadj_* 的述詞都排除它 ⇒ 同一筆退款可以重新建列",

		"SENDING":              "INV.op 的第三條分派軸持有租約中；租約到期會自己回到候選集合",
		"WAITING_CONFIRMATION": "INV.rc 的 ConfirmAllowance 在查；超過 24h 會自轉 FAILED_UNKNOWN 而落進 stuck 指標",

		"BLOCKED_UNKNOWN_DOCUMENT":   "全 repo 零寫入者（chk_invadj_allowance_shape 讓它建不出來）",
		"BLOCKED_PENDING_CORRECTION": "同上",
	}

	var uncovered []string
	for _, s := range domain {
		if !stuck[s] {
			if _, ok := closed[s]; !ok {
				uncovered = append(uncovered, s)
			}
		}
	}
	if len(uncovered) > 0 {
		t.Fatalf("🔴 invoice_adjustments 的狀態 %v 沒有任何指標數得到，也沒有被宣告為已結案。\n"+
			"停在這些狀態的一列 ＝ 一筆退款的錢已經退了、稅務憑證沒開，而沒有任何告警會亮。\n"+
			"ADM 對這張表零可見性，所以「有人會看到」不成立。\n"+
			"修法二選一：① 納入 invoice_adjustment_stuck_rows 的述詞 "+
			"② 在 closed 寫下「為什麼沒有人需要再看它」。", uncovered)
	}
}
