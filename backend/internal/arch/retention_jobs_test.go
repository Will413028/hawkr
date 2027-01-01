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

const (
	backfillsErasure = "帳號或買家放行後的補清排程，只排清除工作"
	storeRetirement  = "店家退場後的清除排程；被保留的店家不會發 StoreRetired"
	hidesOnly        = "停用後的隱藏，不清資料"
	noTimedDeletion  = "不刪除也不清空任何人的資料"
	requestedRemoval = "執行使用者或流程已要求的刪除，不是依時間到期"
	technicalOnly    = "只清冪等鍵、裝置 token 或記憶體狀態這類純技術資料"
	prunesIdentities = "身分雜湊經 seller.reconcile_suspensions 的保留宣告剪除，其餘不刪任何人的資料"
	queueBookkeeping = "只刪做完的佇列列、改排程欄位"
	refundRecords    = "只刪未結的重複退款登記這類金流對帳列"
	releasesVoucher  = "取消或完成訂單時改票券的佔用欄位，不刪任何人的資料"
	paymentState     = "只改金流物件的狀態與錯誤欄位"
)

var jobsWithoutHolds = map[string]string{
	"assistant.purge_buyer_sweep":               backfillsErasure,
	"cart.purge_sweep":                          backfillsErasure,
	"catalog.product_views_purge":               "匿名的商品瀏覽去重列，不屬於任何人",
	"catalog.restock_buyer_purge_sweep":         backfillsErasure,
	"catalog.restock_run":                       "補貨通知是一次性的：發出通知時刪掉用掉的那筆訂閱",
	"catalog.retired_store_sweep":               storeRetirement,
	"moderation.close_deleted_account":          "刪帳號收尾只結束限制與停權、把待決申覆關閉並改快照期限，不刪資料",
	"moderation.notify_measure_end":             "到期通知只記已通知並發事件，不刪資料",
	"moderation.notify_measure_end_sweep":       "只替漏掉的到期措施補排通知工作，不刪資料",
	"moderation.screen_content":                 prunesIdentities,
	"moderation.backfill_repost":                "只讀內容並排比對工作，不刪資料",
	"moderation.rematch_content":                "只重新比對並調整處置與待審，不刪資料",
	"moderation.reassess_content":               "只重新比對並調整處置與待審，不刪資料",
	"contentmatch.cleanup_expired_bank_entries": "只清違規內容的比對指紋，不是任何一方的資料",
	"coupon.expiry_reminder":                    noTimedDeletion,
	"coupon.purge_sweep":                        backfillsErasure,
	"crm.erase_sweep":                           backfillsErasure,
	"delegation.expire_sessions":                noTimedDeletion,
	"discovery.recompute_seller_scores":         "重算推導出的賣家分數，刪掉的是舊的計算結果",
	"idempotency.purge":                         technicalOnly,
	"identity.release_erasure_sweep":            "逐筆走 identity.release_erasure 的同一個放行方法",
	"im.erase_sweep":                            backfillsErasure,
	"im.hide_buyer":                             hidesOnly,
	"im.hide_sweep":                             hidesOnly,
	"im.presence_sweep":                         technicalOnly,
	"inbox.dispatch":                            noTimedDeletion,
	"inbox.sweep":                               technicalOnly,
	"media.apply_deletions":                     requestedRemoval,
	"media.copy_to_secure":                      noTimedDeletion,
	"media.gc_uploads":                          "只收沒被認領的過期上傳，以及擁有模組已要求刪除的資產",
	"media.process_upload":                      noTimedDeletion,
	"moderation.erase_reporter_sweep":           backfillsErasure,
	"notification.announcement_inbox":           noTimedDeletion,
	"notification.announcement_push":            noTimedDeletion,
	"notification.deliver":                      "只刪推播服務回報失效的裝置 token",
	"notification.departed_sweep":               backfillsErasure,
	"notification.fanout_intent":                noTimedDeletion,
	"notification.token_sweep":                  technicalOnly,
	"notification.purge_suspended_tokens":       technicalOnly,
	"offboarding.advance_closing_store":         "關店：搬移關店原因、移除賣家角色、放開關店相關的保留列；身分雜湊經 seller.reconcile_suspensions 的保留宣告剪除",
	"offboarding.complete_account":              "刪帳號本身：停用標記，刪 session 與角色（憑證，不算保留的資料）；身分雜湊經 seller.reconcile_suspensions 的保留宣告剪除",
	"offboarding.reconcile":                     noTimedDeletion,
	"ordering.calendar_coverage_check":          noTimedDeletion,
	"ordering.cancel_expired_payments":          releasesVoucher,
	"ordering.cancel_overdue_shipments":         releasesVoucher,
	"ordering.cancel_store_pending_orders":      releasesVoucher,
	"ordering.close_payment":                    noTimedDeletion,
	"ordering.complete_due_orders":              releasesVoucher,
	"ordering.confirm_due_returns":              noTimedDeletion,
	"ordering.lapse_unshipped_returns":          noTimedDeletion,
	"ordering.respond_due_after_sales":          noTimedDeletion,
	"ordering.resubmit_payment_commands":        noTimedDeletion,
	"ordering.resubmit_transfers":               noTimedDeletion,
	"ordering.sync_recipient_visibility":        hidesOnly,
	"ordering.submit_refund":                    noTimedDeletion,
	"ordering.submit_transfer":                  noTimedDeletion,
	"ordering.warn_handling_due":                noTimedDeletion,
	"payment.account_ensure":                    paymentState,
	"payment.account_resolve":                   paymentState,
	"payment.account_sweep":                     noTimedDeletion,
	"payment.account_sync":                      noTimedDeletion,
	"payment.charge_cancel":                     paymentState,
	"payment.charge_close":                      paymentState,
	"payment.charge_create":                     paymentState,
	"payment.charge_settlement_read":            paymentState,
	"payment.charge_sweep":                      noTimedDeletion,
	"payment.charge_sync":                       paymentState,
	"payment.deadline_scan":                     noTimedDeletion,
	"payment.dispute_sweep":                     noTimedDeletion,
	"payment.dispute_sync":                      refundRecords,
	"payment.earnings_check":                    noTimedDeletion,
	"payment.movement_send":                     paymentState,
	"payment.refund_adopt":                      refundRecords,
	"payment.refund_create":                     refundRecords,
	"payment.refund_settlement_read":            refundRecords,
	"payment.refund_sync":                       refundRecords,
	"payment.settle_run":                        queueBookkeeping,
	"procurement.clear_acceptance_sweep":        "只補排 procurement.clear_acceptance_data",
	"procurement.hide_buyer":                    hidesOnly,
	"procurement.hide_sweep":                    hidesOnly,
	"procurement.purge_sweep":                   backfillsErasure,
	"procurement.run":                           noTimedDeletion,
	"procurement.run_reconcile":                 noTimedDeletion,
	"revalidate":                                noTimedDeletion,
	"review.hide_author":                        hidesOnly,
	"review.hide_sweep":                         hidesOnly,
	"review.purge_sweep":                        backfillsErasure,
	"review.rating_reconcile":                   noTimedDeletion,
	"review.rating_run":                         queueBookkeeping,
	"seller.clear_buyer_blocks_sweep":           "帳號或買家放行後的補清排程，逐買家走 seller.clear_buyer_blocks 同一個清除方法",
	"seller.measure_expiry":                     prunesIdentities,
	"seller.kyc_registry_check":                 noTimedDeletion,
	"seller.kyc_registry_sweep":                 noTimedDeletion,
	"moderation.reconcile_terminations":         prunesIdentities,
	"seller.stamp_first_exposed":                noTimedDeletion,
	"moderation.termination_effect":             prunesIdentities,
	"viewerkey.purge":                           "匿名雜湊用的每日 salt，不屬於任何人",
	"social.cleanup_views":                      "過去日期的鹽已先刪掉，刪除的瀏覽列本來就對不回任何人",
	"social.publish_scheduled":                  noTimedDeletion,
	"social.notify_followers":                   noTimedDeletion,
	"delegation.publish_scheduled":              noTimedDeletion,
	"social.purge_sweep":                        backfillsErasure,
	"social.reconcile_counts":                   "依來源重建計數與下架內容投影",
}

type jobSources struct {
	kinds    map[string]string
	policies map[string][]holdPolicy
}

type holdPolicy struct {
	dir      string
	name     string
	subjects int
	used     bool
}

var holdSubjectFields = []string{"Buyers", "Accounts", "Stores"}

func readJobSources(files map[string][]byte) (jobSources, error) {
	fset := token.NewFileSet()
	consts := map[string]map[string]string{}
	parsed := map[string]*ast.File{}
	for path, src := range files {
		f, err := parser.ParseFile(fset, path, src, 0)
		if err != nil {
			return jobSources{}, err
		}
		parsed[path] = f
		dir := filepath.Dir(path)
		if consts[dir] == nil {
			consts[dir] = map[string]string{}
		}
		ast.Inspect(f, func(n ast.Node) bool {
			vs, ok := n.(*ast.ValueSpec)
			if !ok {
				return true
			}
			for i, name := range vs.Names {
				if i < len(vs.Values) {
					if s, ok := stringLiteral(vs.Values[i]); ok {
						consts[dir][name.Name] = s
					}
				}
			}
			return true
		})
	}
	resolve := func(dir string, e ast.Expr) string {
		if s, ok := stringLiteral(e); ok {
			return s
		}
		if s := consts[dir][typeName(e)]; s != "" {
			return s
		}
		return dir + "." + typeName(e)
	}
	out := jobSources{kinds: map[string]string{}, policies: map[string][]holdPolicy{}}
	uses := map[string]int{}
	for path, f := range parsed {
		dir := filepath.Dir(path)
		holdPackage := importName(f, holdPolicyImport)
		ast.Inspect(f, func(n ast.Node) bool {
			switch v := n.(type) {
			case *ast.Ident:
				uses[dir+"."+v.Name]++
			case *ast.FuncDecl:
				if v.Name.Name != "Kind" || v.Recv == nil || !strings.HasSuffix(typeName(v.Recv.List[0].Type), "Args") || v.Body == nil || len(v.Body.List) != 1 {
					return true
				}
				if ret, ok := v.Body.List[0].(*ast.ReturnStmt); ok && len(ret.Results) == 1 {
					out.kinds[resolve(dir, ret.Results[0])] = dir
				}
			case *ast.ValueSpec:
				for i, name := range v.Names {
					if i >= len(v.Values) {
						continue
					}
					lit, ok := v.Values[i].(*ast.CompositeLit)
					if !ok || !isHoldPolicy(lit.Type, holdPackage) {
						continue
					}
					policy, job := holdPolicy{dir: dir, name: name.Name}, ""
					for _, elt := range lit.Elts {
						kv, ok := elt.(*ast.KeyValueExpr)
						if !ok {
							continue
						}
						if key := typeName(kv.Key); key == "Job" {
							job = resolve(dir, kv.Value)
						} else if slices.Contains(holdSubjectFields, key) {
							policy.subjects++
						}
					}
					out.policies[job] = append(out.policies[job], policy)
				}
			}
			return true
		})
	}
	for job, policies := range out.policies {
		for i, p := range policies {
			out.policies[job][i].used = uses[p.dir+"."+p.name] > 1
		}
	}
	return out, nil
}

const holdPolicyImport = ModulePath + "/internal/platform/retention"

func importName(f *ast.File, path string) string {
	for _, imported := range f.Imports {
		if p, err := strconv.Unquote(imported.Path.Value); err != nil || p != path {
			continue
		}
		if imported.Name != nil {
			return imported.Name.Name
		}
		return path[strings.LastIndex(path, "/")+1:]
	}
	return ""
}

func isHoldPolicy(e ast.Expr, holdPackage string) bool {
	index, ok := e.(*ast.IndexExpr)
	if !ok {
		return false
	}
	sel, ok := index.X.(*ast.SelectorExpr)
	return ok && holdPackage != "" && sel.Sel.Name == "Policy" && typeName(sel.X) == holdPackage
}

func holdDeclarationViolations(found jobSources, exempt map[string]string) []string {
	var out []string
	for _, kind := range slices.Sorted(maps.Keys(found.kinds)) {
		_, exempted := exempt[kind]
		switch declared := len(found.policies[kind]) > 0; {
		case !declared && !exempted:
			out = append(out, "工作 "+kind+" 沒有宣告：在工作旁寫 retention.Policy，或在 jobsWithoutHolds 寫不查保留的理由")
		case declared && exempted:
			out = append(out, "工作 "+kind+" 同時宣告了保留對象與不查的理由")
		}
	}
	for _, job := range slices.Sorted(maps.Keys(found.policies)) {
		if _, ok := found.kinds[job]; !ok {
			out = append(out, "保留宣告 "+job+" 不是任何工作的 Kind")
		}
		for _, p := range found.policies[job] {
			if p.subjects == 0 {
				out = append(out, "保留宣告 "+job+" 沒有任何保留對象")
			}
			if !p.used {
				out = append(out, "保留宣告 "+job+" 的 "+p.name+" 沒有被清除流程使用")
			}
		}
	}
	for _, kind := range slices.Sorted(maps.Keys(exempt)) {
		if _, ok := found.kinds[kind]; !ok {
			out = append(out, "jobsWithoutHolds 的 "+kind+" 已不是工作，移除")
		}
	}
	return out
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

func TestEveryJobDeclaresHowItTreatsHolds(t *testing.T) {
	found, err := readJobSources(nonTestSources(t, moduleRoot(t)))
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range holdDeclarationViolations(found, jobsWithoutHolds) {
		t.Error(v)
	}
}

func TestHoldDeclarationGuardFlagsMissingAndUnusedPolicies(t *testing.T) {
	src := `package x

import "github.com/Will413028/hawkr/backend/internal/platform/retention"

const KindB = "x.b"

type AArgs struct{}

func (AArgs) Kind() string { return "x.a" }

type BArgs struct{}

func (BArgs) Kind() string { return KindB }

type CArgs struct{}

func (CArgs) Kind() string { return "x.c" }

var unused = retention.Policy[uuid.UUID]{Job: KindB, Buyers: retention.Self}

var empty = retention.Policy[uuid.UUID]{Job: "x.c"}

var stray = retention.Policy[uuid.UUID]{Job: "x.d", Stores: retention.Self}

type notAJob struct{}

func (notAJob) Kind() string { return "x.z" }

func use() { _, _ = empty, stray }
`
	lookalike := `package y

import "github.com/Will413028/hawkr/backend/internal/modules/x/internal/retention"

var other = retention.Policy[uuid.UUID]{Job: "x.a", Buyers: retention.Self}

func use() { _ = other }
`
	found, err := readJobSources(map[string][]byte{"x/jobs.go": []byte(src), "y/jobs.go": []byte(lookalike)})
	if err != nil {
		t.Fatal(err)
	}
	got := holdDeclarationViolations(found, map[string]string{"x.gone": noTimedDeletion})
	want := []string{"x.a 沒有宣告", "x.b 的 unused 沒有被清除流程使用", "x.c 沒有任何保留對象", "x.d 不是任何工作的 Kind", "x.gone 已不是工作"}
	for _, fragment := range want {
		if !slices.ContainsFunc(got, func(v string) bool { return strings.Contains(v, fragment) }) {
			t.Errorf("缺少違規 %q：%v", fragment, got)
		}
	}
	if len(got) != len(want) {
		t.Errorf("違規 %d 筆，預期 %d：%v", len(got), len(want), got)
	}
}

var directHoldReads = []string{"PeekHeldSubjects", "HeldPartiesForClearing"}

const holdOwnerModule = "preservation"

var directSnapshotHoldReads = []string{"PeekHeldSet", "UnheldForClearing"}

var measureHoldReaders = []string{"modules/seller/internal/closing/closing.go"}

const judgementHoldRead = "PeekHeldSubjects"

func readsHolds(path, call string) bool {
	return slices.Contains(directHoldReads, call) || !strings.HasSuffix(path, "_test.go") && slices.Contains(directSnapshotHoldReads, call)
}

func TestHoldReadGuardNamesEveryRegistryRead(t *testing.T) {
	for call, want := range map[string][2]bool{
		"PeekHeldSubjects":       {true, true},
		"HeldPartiesForClearing": {true, true},
		"PeekHeldSet":            {true, false},
		"UnheldForClearing":      {true, false},
		"Release":                {false, false},
	} {
		if got := [2]bool{readsHolds("x/jobs.go", call), readsHolds("x/jobs_test.go", call)}; got != want {
			t.Errorf("%s: %v, want %v", call, got, want)
		}
	}
}

func TestModulesReadHoldsOnlyThroughTheirDeclarations(t *testing.T) {
	root := moduleRoot(t)
	seen := 0
	for _, module := range moduleNames(t, root) {
		if module == holdOwnerModule {
			continue
		}
		moduleSources(t, root, module, func(path string, src []byte) {
			if !strings.HasSuffix(path, ".go") {
				return
			}
			fset := token.NewFileSet()
			f, err := parser.ParseFile(fset, path, src, 0)
			if err != nil {
				t.Fatal(err)
			}
			ast.Inspect(f, func(n ast.Node) bool {
				call, ok := n.(*ast.CallExpr)
				if !ok || !readsHolds(path, typeName(call.Fun)) {
					return true
				}
				if typeName(call.Fun) == judgementHoldRead && slices.ContainsFunc(measureHoldReaders, func(allowed string) bool { return strings.HasSuffix(filepath.ToSlash(path), allowed) }) {
					seen++
					return true
				}
				t.Errorf("%s：清除前查保留要經由工作旁的 retention.Policy", fset.Position(call.Pos()))
				return true
			})
		})
	}
	if seen == 0 {
		t.Fatal("檢查範圍不對：看不到任何保留讀取")
	}
}
