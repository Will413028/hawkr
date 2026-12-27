package lockorder

var Tables = map[string][][]string{
	"moderation": {
		{"cases", "store_cases"},
		{"reports", "store_reports"},
		{"report_submissions", "submission_evidence", "report_supplements", "report_evidence", "report_case_moves", "evidence_accesses"},
		{"case_inquiries", "case_inquiry_reply_evidence"},
		{
			"authority_orders", "authority_order_targets", "authority_order_prepurged_stores", "authority_order_prepurged_accounts",
			"authority_order_missing_evidence", "authority_target_notice_history", "authority_order_hold_extensions",
		},
		{"violations", "finding_reports", "finding_moderation_reports", "finding_authority_orders"},
		{"measures", "measure_findings", "measure_contents", "measure_revisions", "measure_linked_reviews", "case_measures", "governance_notes"},
		{"match_reviews"},
		{"measure_requests", "measure_request_evidence"},
		{"report_requests", "reporter_daily_counts"},
	},
}

var tablePositions = func() map[string]map[string]int {
	m := make(map[string]map[string]int, len(Tables))
	for schema, groups := range Tables {
		m[schema] = map[string]int{}
		for i, group := range groups {
			for _, table := range group {
				m[schema][table] = i
			}
		}
	}
	return m
}()
