package arch

import (
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestSuspensionEntriesAreOnlyCalledByModeration(t *testing.T) {
	root := moduleRoot(t)
	scanned, allowed := 0, 0
	for _, top := range []string{"cmd", "internal"} {
		err := filepath.WalkDir(filepath.Join(root, top), func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") || strings.Contains(path, "/testdata/") {
				return nil
			}
			src, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			if generatedFile(src) {
				return nil
			}
			rel, err := filepath.Rel(root, path)
			if err != nil {
				return err
			}
			res, err := CheckRestrictedCalls(filepath.ToSlash(rel), src, SuspensionEntries)
			if err != nil {
				return err
			}
			scanned++
			allowed += res.Allowed
			for _, v := range res.Violations {
				t.Error(v)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if scanned < 300 || allowed < 3 {
		t.Fatalf("只掃到 %d 個檔、在允許的目錄看到 %d 處：檢查範圍不對", scanned, allowed)
	}
}

func TestCheckRestrictedCallsFlagsEveryCallerOutsideTheAllowedDirs(t *testing.T) {
	const call = "package x\n\nfunc f() { _ = m.identity.SuspendAccount(ctx, 1) }\n"
	const unsuspend = "package x\n\nfunc f() { _, _, _ = id.UnsuspendAccount(ctx, 1, \"r\") }\n"
	const value = "package x\n\nfunc f() { g := id.SuspendAccount; _ = g }\n"
	const clean = "package x\n\nfunc f() { _ = m.Suspend(ctx, 1); _ = AuthoritySuspendAccount; _ = pb.SuspendAccountRequest{} }\n"
	cases := []struct {
		name, file, src string
		want            int
	}{
		{"其他模組呼叫 SuspendAccount", "internal/modules/seller/internal/case/case.go", call, 1},
		{"其他模組呼叫 UnsuspendAccount", "internal/modules/buyer/buyer.go", unsuspend, 1},
		{"legacy 直接呼叫", "internal/legacy/accountservice/server.go", call, 1},
		{"httpapi 取方法值", "internal/httpapi/identity/admin.go", value, 1},
		{"cmd 直接呼叫", "cmd/hawkr/main.go", call, 1},
		{"composition root 直接呼叫", "internal/app/identity.go", call, 1},
		{"名稱相近的識別字不算", "internal/modules/seller/seller.go", clean, 0},
		{"moderation 可以呼叫", "internal/modules/moderation/internal/handle/handle.go", call, 0},
		{"identity 自己的實作可以", "internal/modules/identity/internal/account/account.go", call, 0},
		{"目錄名只是前綴相同的不算", "internal/modules/moderationx/x.go", call, 1},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			res, err := CheckRestrictedCalls(c.file, []byte(c.src), SuspensionEntries)
			if err != nil {
				t.Fatal(err)
			}
			if len(res.Violations) != c.want {
				t.Fatalf("違規 %d 處，預期 %d：%v", len(res.Violations), c.want, res.Violations)
			}
			if c.want == 0 && c.name != "名稱相近的識別字不算" && res.Allowed != 1 {
				t.Fatalf("允許的目錄裡看到 %d 處，預期 1", res.Allowed)
			}
		})
	}
}

func TestHandlersResolveTheirCallerOnlyThroughTheDeclaration(t *testing.T) {
	root := moduleRoot(t)
	used := map[string]bool{}
	err := filepath.WalkDir(filepath.Join(root, "internal", "httpapi"), func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		src, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if generatedFile(src) {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		res, err := CheckRestrictedCalls(rel, src, CallerLookups)
		if err != nil {
			return err
		}
		if res.Allowed > 0 {
			used[rel] = true
		}
		for _, v := range res.Violations {
			t.Error(v)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range CallerLookups.AllowedFiles {
		if !used[file] {
			t.Errorf("%s 已經沒有自己查呼叫者，從允許清單移除", file)
		}
	}
}

func TestAnAllowedFileDoesNotAllowItsNeighbours(t *testing.T) {
	const src = "package x\n\nfunc f() { _, _ = rpc.PrincipalFrom(ctx) }\n"
	for file, want := range map[string]int{
		"internal/httpapi/identity/weblogin.go": 0,
		"internal/httpapi/identity/app.go":      1,
		"internal/httpapi/rpc/caller.go":        0,
	} {
		res, err := CheckRestrictedCalls(file, []byte(src), CallerLookups)
		if err != nil {
			t.Fatal(err)
		}
		if len(res.Violations) != want {
			t.Errorf("%s：違規 %d 處，預期 %d", file, len(res.Violations), want)
		}
	}
}

func TestSuspensionEntriesAllowListIsExact(t *testing.T) {
	got := strings.Join(SuspensionEntries.AllowedDirs, ",")
	if got != "internal/modules/moderation,internal/modules/identity" {
		t.Fatalf("允許呼叫停權入口的目錄 = %s", got)
	}
}

func TestLLMClientCallsOnlyInPlatformLLM(t *testing.T) {
	root := moduleRoot(t)
	scanned := 0
	for _, top := range []string{"cmd", "internal"} {
		err := filepath.WalkDir(filepath.Join(root, top), func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() || !strings.HasSuffix(path, ".go") || strings.Contains(path, "/testdata/") {
				return nil
			}
			src, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			if generatedFile(src) {
				return nil
			}
			rel, err := filepath.Rel(root, path)
			if err != nil {
				return err
			}
			res, err := CheckRestrictedPackageCalls(filepath.ToSlash(rel), src, LLMClientCalls)
			if err != nil {
				return err
			}
			scanned++
			for _, v := range res.Violations {
				t.Error(v)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if scanned < 300 {
		t.Fatalf("只掃到 %d 個檔：檢查範圍不對", scanned)
	}
}

func TestCheckRestrictedPackageCallsResolvesTheImport(t *testing.T) {
	const imp = "import \"google.golang.org/genai\"\n"
	cases := []struct {
		name, file, src string
		want            int
	}{
		{"呼叫 NewClient", "internal/modules/assistant/x.go", "package x\n" + imp + "func f() { _, _ = genai.NewClient(ctx, nil) }\n", 1},
		{"測試檔也算", "internal/modules/assistant/x_test.go", "package x\n" + imp + "func f() { _, _ = genai.NewClient(ctx, nil) }\n", 1},
		{"函式值", "internal/httpapi/x.go", "package x\n" + imp + "var f = genai.NewClient\n", 1},
		{"別名", "cmd/hawkr/main.go", "package x\nimport g \"google.golang.org/genai\"\nfunc f() { _, _ = g.NewClient(ctx, nil) }\n", 1},
		{"dot import", "cmd/hawkr/main.go", "package x\nimport . \"google.golang.org/genai\"\nfunc f() { _, _ = NewClient(ctx, nil) }\n", 1},
		{"只用型別", "internal/modules/assistant/x.go", "package x\n" + imp + "var c *genai.Content\nvar p = genai.NewContentFromText(\"a\", genai.RoleUser)\n", 0},
		{"其他套件的 NewClient", "internal/modules/assistant/x.go", "package x\nimport \"example.com/other\"\nfunc f() { _ = other.NewClient() }\n", 0},
		{"沒 import 的同名變數", "internal/modules/assistant/x.go", "package x\nfunc f() { genai := t; _ = genai.NewClient }\n", 0},
		{"platform/llm 可以", "internal/platform/llm/llm.go", "package x\n" + imp + "func f() { _, _ = genai.NewClient(ctx, nil) }\n", 0},
		{"目錄名只是前綴相同的不算", "internal/platform/llmx/x.go", "package x\n" + imp + "func f() { _, _ = genai.NewClient(ctx, nil) }\n", 1},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			res, err := CheckRestrictedPackageCalls(c.file, []byte(c.src), LLMClientCalls)
			if err != nil {
				t.Fatal(err)
			}
			if len(res.Violations) != c.want {
				t.Fatalf("違規 %d 處，預期 %d：%v", len(res.Violations), c.want, res.Violations)
			}
		})
	}
}

func TestBuyerRestrictionEntriesAreOnlyCalledByModeration(t *testing.T) {
	root := moduleRoot(t)
	scanned := 0
	for _, top := range []string{"cmd", "internal"} {
		err := filepath.WalkDir(filepath.Join(root, top), func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") || strings.Contains(path, "/testdata/") {
				return nil
			}
			src, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			if generatedFile(src) {
				return nil
			}
			rel, err := filepath.Rel(root, path)
			if err != nil {
				return err
			}
			res, err := CheckRestrictedCalls(filepath.ToSlash(rel), src, BuyerRestrictionEntries)
			if err != nil {
				return err
			}
			scanned++
			for _, v := range res.Violations {
				t.Error(v)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if scanned < 300 {
		t.Fatalf("只掃到 %d 個檔：檢查範圍不對", scanned)
	}
}

func TestBuyerRestrictionEntriesFlagOtherCallers(t *testing.T) {
	const restrict = "package x\n\nfunc f() { _, _, _ = m.buyers.RestrictBuyer(ctx, in) }\n"
	const lift = "package x\n\nfunc f() { g := buyers.LiftRestriction; _ = g }\n"
	for _, c := range []struct {
		file, src string
		want      int
	}{
		{"internal/httpapi/buyer/admin.go", restrict, 1},
		{"internal/modules/seller/seller.go", lift, 1},
		{"internal/modules/moderationx/x.go", restrict, 1},
		{"internal/modules/moderation/internal/handle/handle.go", restrict, 0},
		{"internal/modules/buyer/buyer.go", lift, 0},
	} {
		res, err := CheckRestrictedCalls(c.file, []byte(c.src), BuyerRestrictionEntries)
		if err != nil {
			t.Fatal(err)
		}
		if len(res.Violations) != c.want {
			t.Errorf("%s：違規 %d 處，預期 %d：%v", c.file, len(res.Violations), c.want, res.Violations)
		}
	}
}

var stateLockEntries = []StateLockEntry{
	{"internal/app.runDevSeed", "LockDevSeedStores", "開發種子資料：鎖住既有的種子店之後同交易重建"},
	{"coupon/internal/voucher.Service.Claim", "LockExisting", "刪帳訂閱只在關閉當下作廢券，晚到的券沒有人作廢；鎖也擋住同時的買家限制"},
	{"coupon/internal/voucher.Service.Issue", "LockExisting", "刪帳訂閱只在關閉當下作廢券，發放中關閉的買家拿到的券沒有人作廢"},
	{"imageai/internal/admin.Service.UpdateQuota", "LockNotRetired", "StoreRetired 只清一次額度，之後才寫入的額度沒有人清（ADR D3 保留）"},
	{"imageai/internal/transform.Service.charge", "LockNotRetired", "StoreRetired 只清一次用量，之後才寫入的用量沒有人清（ADR D3 保留）"},
	{"notification/internal/app.Service.lockAccount", "ShareLockAccount", "裝置 token 註冊：刪帳或停權清完之後才寫入的 token 沒有人清，仍會收到推播（ADR D3 保留）"},
	{"notification/internal/purge.Service.SuspendedTokens", "ShareLockAccount", "依停權與否決定刪哪些 token；解除停權與其後的註冊插在讀與刪之間時，誤刪的 token 沒有人補回"},
	{"social/internal/actor.Resolver.requireBuyer", "LockActive", "讚數與留言數預先算好，讀取過濾救不了晚到的寫入；inactive_authors 複本靠這把鎖（ADR D3 保留）"},
	{"ordering/internal/checkout.Service.Confirm", "LockActive", "晚到的訂單會進入付款與出貨，讀取過濾不掉，也沒有清理"},
	{"ordering/internal/checkout.Service.Confirm", "LockOpen", "晚到的訂單成立在已停業的店家，讀取過濾不掉，也沒有清理"},
	{"procurement/internal/quote.lockedFacts.parties", "LockActive", "接受回價寫成交，晚到的成交讀取過濾不掉，也沒有清理"},
	{"procurement/internal/quote.lockedFacts.parties", "LockOpen", "接受回價寫成交，已停業店家的晚到成交沒有清理"},
	{"seller/internal/onboarding.Service.Apply", "LockAccount", "同一帳號的開店與刪帳在帳號列排隊；晚到的第二家店或已刪帳號的店沒有人收掉"},
	{"seller/internal/closing.Service.CloseIfClosing", "LockAccount", "帳號列是處分、開店關店與刪帳的排隊點；同交易關店並收回該帳號的賣家角色"},
	{"seller/internal/closing.Service.changeOwnStore", "LockAccount", "帳號列是處分、開店關店與刪帳的排隊點；同交易改店家狀態，晚到的變更會蓋在刪帳或處分之後"},
	{"seller/internal/onboarding.Service.Apply", "LockAccountStores", "同名：seller 自己的 store 查詢，擁有者在自己模組內鎖自己的店家列"},
	{"seller/internal/closing.Service.changeOwnStore", "LockAccountStores", "同名：seller 自己的 store 查詢，擁有者在自己模組內鎖自己的店家列"},
	{"seller/internal/standing.Service.EnterTermination", "LockAccountStores", "同名：seller 自己的 store 查詢，擁有者在自己模組內鎖自己的店家列"},
	{"seller/internal/stint.LockAccountOf", "LockAccountStores", "同名：seller 自己的 store 查詢，擁有者在自己模組內鎖自己的店家列"},
	{"seller/internal/stint.LockAccounts", "LockAccountStores", "同名：seller 自己的 store 查詢，擁有者在自己模組內鎖自己的店家列"},
	{"seller/internal/suspension.Service.pruneLapsedIdentities", "LockAccountStores", "同名：seller 自己的 store 查詢，擁有者在自己模組內鎖自己的店家列"},
	{"seller/internal/suspension.Service.recompute", "LockAccountStores", "同名：seller 自己的 store 查詢，擁有者在自己模組內鎖自己的店家列"},
	{"offboarding/internal/request.Service.lockAccount", "LockAccount", "刪帳與退場同交易改帳號、買家、店家狀態"},
	{"offboarding/internal/request.Service.lockParticipants", "LockForDeletion", "鎖住之後同交易關閉這個買家與店家"},
	{"offboarding/internal/request.Service.AdvanceClosingStore", "LockForDeletion", "鎖住後查沒有未結訂單，同交易關店；晚到的訂單沒有人收"},
	{"offboarding/internal/request.Service.cancelOne", "LockForDeletion", "終止措施同時被撤銷時，取消掉的訂單不能復原"},
	{"moderation/internal/buyermeasure.Service.create", "LockAccount", "帳號列是處分、開店關店與刪帳的排隊點；同交易寫停權或買家限制"},
	{"moderation/internal/buyermeasure.Service.lockForChange", "LockAccount", "帳號列是處分、開店關店與刪帳的排隊點；鎖後重讀措施版本再改停權或限制"},
	{"moderation/internal/buyermeasure.Service.CloseDeletedAccount", "LockAccount", "帳號列是處分、開店關店與刪帳的排隊點；收掉措施時晚到的新措施或申覆沒有人收"},
	{"moderation/internal/buyermeasure.Service.SubmitAppeal", "LockAccount", "帳號列是處分、開店關店與刪帳的排隊點；刪帳收尾之後才寫入的申覆沒有人收"},
	{"moderation/internal/buyermeasure.Service.NotifyEnd", "LockAccount", "帳號列是處分、開店關店與刪帳的排隊點；到期通知只發一次，措施同時改期時發錯的通知收不回"},
	{"moderation/internal/governance.Service.lockAccountsAndStores", "LockAccount", "登記來函時記下哪些帳號已放行清除；帳號清除放行鎖同一列，不排隊會記成尚未清除而資料已清。撤銷時對象可能還沒開店，只有帳號列可以排隊"},
	{"moderation/internal/governance.Service.lockAccountsAndStores", "LockAccountStores", "登記來函時記下哪些店家個資已清除；清理改的是同一批店家列，不排隊會記成尚未清除而資料已清。撤銷時和引用這份來函的處分排隊，引用已撤銷來函的處分沒有人撤"},
	{"moderation/internal/governance.Service.CreateInquiry", "LockStoreAccount", "鎖住後檢查店家個資未清除才寫詢問；清除之後才寫入的詢問沒有人收"},
	{"moderation/internal/governance.Service.lockInquiry", "LockStoreAccount", "詢問與案件的變更和措施、清理在店家列排隊，晚到的回覆或改期沒有人收"},
	{"moderation/internal/measure.Service.lockStints", "LockAccount", "帳號列是處分、開店關店與刪帳的排隊點；同交易寫限制性措施與店家限制"},
	{"moderation/internal/measure.Service.lockStints", "LockAccountStores", "同交易改這些店家的限制與關閉原因"},
	{"moderation/internal/measure.Service.prepareContentMatch", "LockAccountStores", "和撤銷來源下架排隊；依已撤銷來源建立的措施沒有人撤"},
	{"moderation/internal/measure.Service.lockMeasure", "LockStoreAccount", "同一措施的變更在店家列排隊，同交易改店家限制"},
	{"moderation/internal/measure.Service.lockForRequest", "LockAccount", "終止措施的申覆在提交時替來源與關聯帳號的店寫保留；撤銷關聯終止只鎖被關聯帳號，不排隊時撤銷清不掉尚未提交的申覆保留"},
	{"moderation/internal/measure.Service.lockForRequest", "LockAccountStores", "同上：撤銷關聯終止清保留前鎖同一組店家列；新增關聯終止也鎖來源帳號的店家列，鎖後要重讀關聯範圍"},
	{"moderation/internal/measure.Service.lockMeasureScope", "LockAccount", "撤銷終止同交易改帳號名下店家與限制"},
	{"moderation/internal/measure.Service.lockMeasureScope", "LockAccountStores", "撤銷同交易改這些店家的限制與關閉原因"},
	{"moderation/internal/measure.Service.planRevoke", "LockReopenPlan", "決定要重開哪一家店，同交易重開它"},
	{"moderation/internal/measure.Service.lockRepostSources", "LockAccountStores", "和撤銷來源措施排隊；依已撤銷來源作成的重貼下架沒有人撤"},
	{"moderation/internal/measure.Service.LockRepostParties", "LockAccountStores", "同交易扣住重貼內容，來源同時被撤銷時扣住的內容沒有人放"},
	{"moderation/internal/measure.Service.ReactivateSamples", "LockAccountStores", "和撤銷排隊；重新啟用已撤銷措施的樣本會繼續自動下架，沒有人停"},
	{"moderation/internal/measure.Service.NotifyEnd", "LockAccountStores", "到期通知只發一次並結束改善要求，措施同時改期時發錯的通知收不回"},
	{"moderation/internal/measure.Service.EffectTermination", "LockStoreAccount", "鎖住之後同交易讓店家進入終止關閉"},
	{"moderation/internal/measure.Service.EffectTermination", "LockAccountStores", "鎖住之後同交易重算停權並讓這些店家進入關閉"},
	{"moderation/internal/report.Service.checkReporter", "LockNotRetired", "店家退場時只清一次檢舉人的冪等紀錄與每日計數，之後才寫入的沒有人清"},
	{"moderation/internal/report.Service.freezeEvidence", "LockReportEvidenceTarget", "證據快照要和被檢舉的列一致，凍結前被改掉的內容補不回"},
}

func repositoryStateLocks(t *testing.T) ([]string, []StateLockCall) {
	t.Helper()
	root := moduleRoot(t)
	var methods []string
	var calls []StateLockCall
	read := func(path string) (string, []byte) {
		src, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			t.Fatal(err)
		}
		return filepath.ToSlash(rel), src
	}
	for _, module := range StateLockModules {
		paths, err := filepath.Glob(filepath.Join(root, "internal", "modules", module, "*.go"))
		if err != nil {
			t.Fatal(err)
		}
		for _, path := range paths {
			if strings.HasSuffix(path, "_test.go") {
				continue
			}
			rel, src := read(path)
			found, err := StateLockMethods(rel, src)
			if err != nil {
				t.Fatal(err)
			}
			methods = append(methods, found...)
		}
	}
	slices.Sort(methods)
	methods = slices.Compact(methods)
	for _, top := range []string{"cmd", "internal"} {
		err := filepath.WalkDir(filepath.Join(root, top), func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") || strings.Contains(path, "/testdata/") {
				return err
			}
			rel, src := read(path)
			if generatedFile(src) || strings.HasPrefix(string(src), "//go:build integration") {
				return nil
			}
			found, err := FindStateLockCalls(rel, src, methods)
			calls = append(calls, found...)
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	return methods, calls
}

func TestEveryStateLockCallerIsListedWithAReason(t *testing.T) {
	methods, calls := repositoryStateLocks(t)
	for _, known := range []string{"LockActive", "ShareLockAccount", "LockNotRetired"} {
		if !slices.Contains(methods, known) {
			t.Fatalf("沒有找到上鎖方法 %s：檢查範圍不對（找到 %v）", known, methods)
		}
	}
	for _, problem := range CheckStateLockCallers(methods, calls, stateLockEntries) {
		t.Error(problem)
	}
}

const stateLockModuleFixture = `package buyer

func (m *Module) LockActive() error                 { return m.profile.LockActive() }
func (m *Module) ShareLockBuyer() error             { return nil }
func (m *Module) RequireActiveForUpdate() error     { return nil }
func (m *Module) RequireActive() error              { return nil }
func (m *Module) UnlockBuyer() error                { return nil }
func (m *Module) lockOwn() error                    { return nil }
func LockPackageLevel() error                       { return nil }
`

const stateLockCallerFixture = `package social

func (s *Service) Direct() error { return s.buyers.LockActive() }
func (s *Service) Value() error  { lock := s.buyers.ShareLockBuyer; return lock() }
func (a adapter) LockActive() error { return a.inner.LockActive() }

var hook = buyers.RequireActiveForUpdate
`

func stateLockFixture(t *testing.T) ([]string, []StateLockCall) {
	t.Helper()
	methods, err := StateLockMethods("internal/modules/buyer/buyer.go", []byte(stateLockModuleFixture))
	if err != nil {
		t.Fatal(err)
	}
	calls, err := FindStateLockCalls("internal/modules/social/internal/x/x.go", []byte(stateLockCallerFixture), methods)
	if err != nil {
		t.Fatal(err)
	}
	return methods, calls
}

var stateLockFixtureEntries = []StateLockEntry{
	{"social/internal/x.Service.Direct", "LockActive", "理由"},
	{"social/internal/x.Service.Value", "ShareLockBuyer", "理由"},
	{"social/internal/x.var", "RequireActiveForUpdate", "理由"},
}

func TestStateLockScanFindsLockMethodsAndTheirCallers(t *testing.T) {
	t.Parallel()
	methods, calls := stateLockFixture(t)
	if want := []string{"LockActive", "ShareLockBuyer", "RequireActiveForUpdate"}; !slices.Equal(methods, want) {
		t.Fatalf("methods = %v，預期 %v", methods, want)
	}
	var got, want []string
	for _, c := range calls {
		got = append(got, c.Caller+" → "+c.Method)
	}
	for _, e := range stateLockFixtureEntries {
		want = append(want, e.Caller+" → "+e.Method)
	}
	if !slices.Equal(got, want) {
		t.Fatalf("calls = %v，預期 %v", got, want)
	}
}

func TestStateLockListProblems(t *testing.T) {
	t.Parallel()
	methods, calls := stateLockFixture(t)
	orphan := "LockNobody 是公開的上鎖方法"
	withOrphan := append(slices.Clone(methods), "LockNobody")
	blank := slices.Clone(stateLockFixtureEntries)
	blank[0].Reason = " "
	extra := append(slices.Clone(stateLockFixtureEntries), StateLockEntry{"social/internal/x.Service.Gone", "LockActive", "理由"})
	for name, c := range map[string]struct {
		listed []StateLockEntry
		want   string
	}{
		"漏登記":   {stateLockFixtureEntries[1:], "social/internal/x.Service.Direct 用了"},
		"多出的項目": {extra, "social/internal/x.Service.Gone → LockActive 在程式裡已不存在"},
		"空理由":   {blank, "social/internal/x.Service.Direct → LockActive 沒有寫理由"},
		"沒人呼叫":  {stateLockFixtureEntries, orphan},
	} {
		got := CheckStateLockCallers(withOrphan, calls, c.listed)
		if !anyContains(got, c.want) {
			t.Errorf("%s：缺少「%s」：%v", name, c.want, got)
		}
	}
	if got := CheckStateLockCallers(methods, calls, stateLockFixtureEntries); len(got) != 0 {
		t.Errorf("完整清單不應有問題：%v", got)
	}
}

func TestContentRowsAreOnlyLoadedByIDThroughTheFetchFiles(t *testing.T) {
	root := moduleRoot(t)
	used := map[string]bool{}
	err := filepath.WalkDir(filepath.Join(root, "internal", "modules", "social"), func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		src, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		res, err := CheckRestrictedCalls(rel, src, ContentRowLookups)
		if err != nil {
			return err
		}
		if res.Allowed > 0 {
			used[rel] = true
		}
		for _, v := range res.Violations {
			t.Error(v)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range ContentRowLookups.AllowedFiles {
		if !used[file] {
			t.Errorf("%s 已經沒有只憑 ID 取列，從允許清單移除", file)
		}
	}
}

func TestContentRowLookupsFlagOtherFiles(t *testing.T) {
	const src = "package x\n\nfunc f() { _, _ = q.GetComment(ctx, id); _, _ = q.LockComment(ctx, id); _, _ = q.GetForumEntry(ctx, id); g := q.LockForumEntry; _ = g }\n"
	for file, want := range map[string]int{
		"internal/modules/social/internal/fetch/comment.go":   0,
		"internal/modules/social/internal/comment/relay.go":   0,
		"internal/modules/social/internal/comment/comment.go": 4,
		"internal/modules/social/internal/engage/engage.go":   4,
	} {
		res, err := CheckRestrictedCalls(file, []byte(src), ContentRowLookups)
		if err != nil {
			t.Fatal(err)
		}
		if len(res.Violations) != want {
			t.Errorf("%s：違規 %d 個，預期 %d", file, len(res.Violations), want)
		}
	}
}
