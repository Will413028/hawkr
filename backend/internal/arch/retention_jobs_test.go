package arch

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

type holdSubjects string

const (
	holdBuyerAccount holdSubjects = "買家帳號"
	holdAccount      holdSubjects = "帳號"
	holdStore        holdSubjects = "店家"
)

type retentionJob struct {
	checks []holdSubjects
	reason string
}

const (
	backfillsErasure = "帳號或買家放行後的補清排程，不是依時間到期"
	storeRetirement  = "店家退場後的清除；被保留的店家不會發 StoreRetired"
	hidesOnly        = "停用後的隱藏補跑，不清資料"
	noTimedDeletion  = "不刪除也不清空任何人的資料"
	requestedRemoval = "執行使用者或流程已要求的刪除，不是依時間到期"
	technicalOnly    = "只清冪等鍵、裝置 token 或記憶體狀態這類純技術資料"
)

var retentionJobs = map[string]retentionJob{
	"assistant.purge_expired_chats":  {checks: []holdSubjects{holdBuyerAccount}},
	"cart.expire":                    {checks: []holdSubjects{holdBuyerAccount}},
	"notification.retention_sweep":   {checks: []holdSubjects{holdAccount, holdStore}},
	"identity.release_erasure_sweep": {checks: []holdSubjects{holdAccount}},

	"ordering.purge_personal_data":           {checks: []holdSubjects{holdBuyerAccount, holdStore}},
	"procurement.clear_acceptance_sweep":     {checks: []holdSubjects{holdBuyerAccount, holdStore}},
	"procurement.expire_conversations_sweep": {checks: []holdSubjects{holdBuyerAccount, holdStore}},
	"procurement.run_event_purge":            {checks: []holdSubjects{holdBuyerAccount}},
	"moderation.purge_expired_reports":       {checks: []holdSubjects{holdBuyerAccount, holdStore}},
	"delegation.purge_audit_logs":            {checks: []holdSubjects{holdAccount, holdStore}},
	"seller.purge_pii":                       {checks: []holdSubjects{holdAccount, holdStore}},
	"buyer.cleanup_evidence_snapshots":       {checks: []holdSubjects{holdBuyerAccount}},
	"catalog.cleanup_evidence_snapshots":     {checks: []holdSubjects{holdStore}},
	"im.cleanup_evidence_snapshots":          {checks: []holdSubjects{holdBuyerAccount, holdStore}},
	"review.cleanup_evidence_snapshots":      {checks: []holdSubjects{holdBuyerAccount, holdStore}},
	"social.cleanup_evidence_snapshots":      {checks: []holdSubjects{holdAccount, holdStore}},

	"social.cleanup_views": {reason: "過去日期的鹽已先刪掉，刪除的瀏覽列本來就對不回任何人"},
	"media.gc_uploads":     {reason: "只收沒被認領的過期上傳，以及擁有模組已要求刪除的資產"},

	"idempotency.purge":                         {reason: technicalOnly},
	"inbox.sweep":                               {reason: technicalOnly},
	"im.presence_sweep":                         {reason: technicalOnly},
	"notification.token_sweep":                  {reason: technicalOnly},
	"seller.product_views_purge":                {reason: "匿名的商品瀏覽事件與彙總，不屬於任何人"},
	"contentmatch.cleanup_expired_bank_entries": {reason: "只清違規內容的比對指紋，不是任何一方的資料"},
	"assistant.purge_buyer_sweep":               {reason: backfillsErasure},
	"buyer.cleanup_pii":                         {reason: backfillsErasure},
	"cart.purge_sweep":                          {reason: backfillsErasure},
	"coupon.purge_sweep":                        {reason: backfillsErasure},
	"crm.erase_sweep":                           {reason: backfillsErasure},
	"im.erase_sweep":                            {reason: backfillsErasure},
	"moderation.erase_reporter_sweep":           {reason: backfillsErasure},
	"notification.departed_sweep":               {reason: backfillsErasure},
	"review.purge_sweep":                        {reason: backfillsErasure},
	"procurement.purge_sweep":                   {reason: backfillsErasure},
	"procurement.hide_sweep":                    {reason: hidesOnly},
	"seller.clear_buyer_blocks_sweep":           {reason: backfillsErasure},
	"social.purge_sweep":                        {reason: backfillsErasure},
	"catalog.retired_store_sweep":               {reason: storeRetirement},
	"catalog.restock_orphan_sweep":              {reason: "清掉規格已不存在的補貨登記，依規格刪除而非依時間"},
	"media.apply_deletions":                     {reason: requestedRemoval},
	"im.hide_sweep":                             {reason: hidesOnly},
	"review.hide_sweep":                         {reason: hidesOnly},
	"catalog.restock_run":                       {reason: noTimedDeletion},
	"coupon.expiry_reminder":                    {reason: noTimedDeletion},
	"delegation.expire_sessions":                {reason: noTimedDeletion},
	"discovery.recompute_seller_scores":         {reason: noTimedDeletion},
	"media.copy_to_secure":                      {reason: noTimedDeletion},
	"offboarding.reconcile":                     {reason: noTimedDeletion},
	"social.reconcile_counts":                   {reason: noTimedDeletion},
	"ordering.calendar_coverage_check":          {reason: noTimedDeletion},
	"ordering.cancel_expired_payments":          {reason: noTimedDeletion},
	"ordering.cancel_overdue_shipments":         {reason: noTimedDeletion},
	"ordering.complete_due_orders":              {reason: noTimedDeletion},
	"ordering.confirm_due_returns":              {reason: noTimedDeletion},
	"ordering.lapse_unshipped_returns":          {reason: noTimedDeletion},
	"ordering.respond_due_after_sales":          {reason: noTimedDeletion},
	"ordering.resubmit_payment_commands":        {reason: noTimedDeletion},
	"ordering.resubmit_transfers":               {reason: noTimedDeletion},
	"ordering.warn_handling_due":                {reason: noTimedDeletion},
	"payment.account_sweep":                     {reason: noTimedDeletion},
	"payment.charge_sweep":                      {reason: noTimedDeletion},
	"payment.deadline_scan":                     {reason: noTimedDeletion},
	"payment.dispute_sweep":                     {reason: noTimedDeletion},
	"payment.settle_run":                        {reason: noTimedDeletion},
	"procurement.run_reconcile":                 {reason: noTimedDeletion},
	"review.rating_reconcile":                   {reason: noTimedDeletion},
	"review.rating_run":                         {reason: noTimedDeletion},
	"seller.kyc_registry_sweep":                 {reason: noTimedDeletion},
	"seller.measure_close_ended_requests":       {reason: noTimedDeletion},
	"seller.product_views_rollup":               {reason: noTimedDeletion},
	"seller.reconcile_suspensions":              {reason: noTimedDeletion},
	"seller.reconcile_terminations":             {reason: noTimedDeletion},
	"seller.stamp_first_exposed":                {reason: noTimedDeletion},
}

func periodicKinds(files map[string][]byte) (map[string]string, error) {
	fset := token.NewFileSet()
	consts := map[string]map[string]string{}
	kindExprs := map[string]map[string]ast.Expr{}
	parsed := map[string]*ast.File{}
	for path, src := range files {
		f, err := parser.ParseFile(fset, path, src, 0)
		if err != nil {
			return nil, err
		}
		parsed[path] = f
		dir := filepath.Dir(path)
		if consts[dir] == nil {
			consts[dir], kindExprs[dir] = map[string]string{}, map[string]ast.Expr{}
		}
		for _, d := range f.Decls {
			switch v := d.(type) {
			case *ast.GenDecl:
				for _, spec := range v.Specs {
					vs, ok := spec.(*ast.ValueSpec)
					if !ok {
						continue
					}
					for i, name := range vs.Names {
						if i < len(vs.Values) {
							if s, ok := stringLiteral(vs.Values[i]); ok {
								consts[dir][name.Name] = s
							}
						}
					}
				}
			case *ast.FuncDecl:
				if v.Name.Name != "Kind" || v.Recv == nil || v.Body == nil || len(v.Body.List) != 1 {
					continue
				}
				if ret, ok := v.Body.List[0].(*ast.ReturnStmt); ok && len(ret.Results) == 1 {
					kindExprs[dir][typeName(v.Recv.List[0].Type)] = ret.Results[0]
				}
			}
		}
	}
	out := map[string]string{}
	for path, f := range parsed {
		dir := filepath.Dir(path)
		if !strings.Contains(string(files[path]), "NewPeriodicJob(") && !strings.Contains(string(files[path]), "CleanupPeriodicJobs(") {
			continue
		}
		ast.Inspect(f, func(n ast.Node) bool {
			if sel, ok := n.(*ast.SelectorExpr); ok {
				if _, ok := sel.X.(*ast.CompositeLit); ok {
					return false
				}
			}
			lit, ok := n.(*ast.CompositeLit)
			if !ok || len(lit.Elts) != 0 {
				return true
			}
			ident, ok := lit.Type.(*ast.Ident)
			if !ok {
				return true
			}
			expr, ok := kindExprs[dir][ident.Name]
			if !ok {
				return true
			}
			kind, ok := stringLiteral(expr)
			if !ok {
				kind = consts[dir][typeName(expr)]
			}
			if kind == "" {
				kind = dir + "." + ident.Name
			}
			out[kind] = dir
			return true
		})
	}
	return out, nil
}

func stringLiteral(e ast.Expr) (string, bool) {
	lit, ok := e.(*ast.BasicLit)
	if !ok || lit.Kind != token.STRING {
		return "", false
	}
	s, err := strconv.Unquote(lit.Value)
	return s, err == nil
}

func nonTestSources(t *testing.T, root string) map[string][]byte {
	t.Helper()
	out := map[string][]byte{}
	err := filepath.WalkDir(filepath.Join(root, "internal"), func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == "testdata" {
				return fs.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		src, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		out[path] = src
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestEveryPeriodicJobDeclaresHowItTreatsHolds(t *testing.T) {
	sources := nonTestSources(t, moduleRoot(t))
	found, err := periodicKinds(sources)
	if err != nil {
		t.Fatal(err)
	}
	for _, kind := range slices.Sorted(maps.Keys(found)) {
		job, ok := retentionJobs[kind]
		if !ok {
			t.Errorf("定期工作 %s 沒有宣告：在 retentionJobs 寫明檢查哪些保留對象，或不檢查的理由", kind)
			continue
		}
		if (len(job.checks) > 0) == (job.reason != "") {
			t.Errorf("%s 要恰好宣告一種：檢查的對象或不檢查的理由", kind)
		}
		if len(job.checks) > 0 {
			reads := false
			for path, src := range sources {
				if filepath.Dir(path) == found[kind] && strings.Contains(string(src), "preservation.") {
					reads = true
				}
			}
			if !reads {
				t.Errorf("%s 宣告檢查保留，但 %s 沒有用到 preservation", kind, found[kind])
			}
		}
	}
	for kind := range retentionJobs {
		if _, ok := found[kind]; !ok {
			t.Errorf("retentionJobs 的 %s 已不是定期工作，移除宣告", kind)
		}
	}
}

func TestPeriodicJobDetectorFindsRegisteredKinds(t *testing.T) {
	src := `package x

const KindB = "x.b"

type A struct{}

func (A) Kind() string { return "x.a" }

type B struct{}

func (B) Kind() string { return KindB }

type C struct{}

func (C) Kind() string { return "x.c" }

func jobs() {
	river.NewPeriodicJob(nil, func() (river.JobArgs, *river.InsertOpts) { return A{}, nil }, nil)
	river.NewPeriodicJob(nil, func() (river.JobArgs, *river.InsertOpts) { return B{}, nil }, nil)
	_ = C{}.InsertOpts()
}
`
	found, err := periodicKinds(map[string][]byte{"x/jobs.go": []byte(src)})
	if err != nil {
		t.Fatal(err)
	}
	if got := slices.Sorted(maps.Keys(found)); !slices.Equal(got, []string{"x.a", "x.b"}) {
		t.Fatalf("找到的定期工作：%v", got)
	}
}
