package lockorder

var Tables = map[string][][]string{
	"moderation": {
		{"cases"},
		{"reporter_daily_counts"},
		{"reports"},
		{"report_submissions", "submission_evidence", "evidence_accesses", "snapshot_image_accesses"},
		{"report_requests"},
		{"case_inquiries", "case_inquiry_reply_evidence"},
		{
			"authority_orders", "authority_order_targets", "authority_order_prepurged_stores", "authority_order_prepurged_accounts",
			"authority_order_missing_evidence", "authority_target_notice_history", "authority_order_hold_extensions",
		},
		{"violations", "finding_authority_orders"},
		{"measures", "measure_findings", "measure_contents", "measure_revisions", "measure_linked_reviews", "case_measures", "governance_notes"},
		{"match_reviews"},
		{"match_corrections", "match_correction_reactivations"},
		{"measure_requests", "measure_request_evidence"},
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
