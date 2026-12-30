package arch

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func scanRepositoryStateLocks(t *testing.T) (*token.FileSet, StateLockScan) {
	t.Helper()
	root := moduleRoot(t)
	sources := listSources(t)
	fset := token.NewFileSet()
	imp := exportImporter(fset, sources)
	var pkgs []StatePackage
	for _, p := range sources {
		if p.DepOnly || !strings.HasPrefix(p.ImportPath, ModulePath+"/") {
			continue
		}
		var files []*ast.File
		for _, name := range p.GoFiles {
			f, err := parser.ParseFile(fset, filepath.Join(p.Dir, name), nil, 0)
			if err != nil {
				t.Fatal(err)
			}
			files = append(files, f)
		}
		info, err := checkTypes(fset, imp, p.ImportPath, files, false)
		if err != nil {
			t.Fatalf("%s 型別檢查失敗：%v", p.ImportPath, err)
		}
		pkgs = append(pkgs, StatePackage{Path: p.ImportPath, Files: files, Info: info})
	}
	queries := map[string]map[string]string{}
	for module := range StatusTables {
		paths, err := filepath.Glob(filepath.Join(root, "internal", "modules", module, "db", "queries", "*.sql"))
		if err != nil {
			t.Fatal(err)
		}
		queries[module] = map[string]string{}
		for _, path := range paths {
			raw, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			heads := queryHead.FindAllStringSubmatchIndex(string(raw), -1)
			for i, h := range heads {
				end := len(raw)
				if i+1 < len(heads) {
					end = heads[i+1][0]
				}
				queries[module][string(raw[h[2]:h[3]])] = string(raw[h[0]:end])
			}
		}
	}
	scan, err := ScanStateLocks(pkgs, imp, StatusTables, queries)
	if err != nil {
		t.Fatal(err)
	}
	return fset, scan
}

var stateLockEntries = []StateLockEntry{
	{"coupon/internal/voucher.Service.Claim", "buyer.LockExisting", "刪帳訂閱只在關閉當下作廢券，晚到的券沒有人作廢；鎖也擋住同時的買家限制"},
	{"coupon/internal/voucher.Service.Issue", "buyer.LockExisting", "刪帳訂閱只在關閉當下作廢券，發放中關閉的買家拿到的券沒有人作廢"},
	{"imageai/internal/admin.Service.UpdateQuota", "seller.LockNotRetired", "StoreRetired 只清一次額度，之後才寫入的額度沒有人清（ADR D3 保留）"},
	{"imageai/internal/transform.Service.charge", "seller.LockNotRetired", "StoreRetired 只清一次用量，之後才寫入的用量沒有人清（ADR D3 保留）"},
	{"notification/internal/app.Service.lockAccount", "identity.ShareLockAccount", "裝置 token 註冊：刪帳或停權清完之後才寫入的 token 沒有人清，仍會收到推播（ADR D3 保留）"},
	{"notification/internal/purge.Service.SuspendedTokens", "identity.ShareLockAccount", "依停權與否決定刪哪些 token；解除停權與其後的註冊插在讀與刪之間時，誤刪的 token 沒有人補回"},
	{"social/internal/actor.Resolver.requireBuyer", "buyer.LockActive", "讚數與留言數預先算好，讀取過濾救不了晚到的寫入；inactive_authors 複本靠這把鎖（ADR D3 保留）"},
	{"ordering/internal/checkout.Service.Confirm", "buyer.LockActive", "晚到的訂單會進入付款與出貨，讀取過濾不掉，也沒有清理"},
	{"ordering/internal/checkout.Service.Confirm", "seller.LockOpen", "晚到的訂單成立在已停業的店家，讀取過濾不掉，也沒有清理"},
	{"procurement/internal/quote.lockedFacts.parties", "buyer.LockActive", "接受回價寫成交，晚到的成交讀取過濾不掉，也沒有清理"},
	{"procurement/internal/quote.lockedFacts.parties", "seller.LockOpen", "接受回價寫成交，已停業店家的晚到成交沒有清理"},
	{"seller/internal/onboarding.Service.Apply", "identity.LockAccount", "同一帳號的開店與刪帳在帳號列排隊；晚到的第二家店或已刪帳號的店沒有人收掉"},
	{"seller/internal/onboarding.Service.Apply", "identity.GrantRole", "同交易寫這個帳號的賣家角色，已刪帳號不得再拿到角色"},
	{"seller/internal/closing.Service.CloseIfClosing", "identity.LockAccount", "帳號列是處分、開店關店與刪帳的排隊點；同交易關店並收回該帳號的賣家角色"},
	{"seller/internal/closing.Service.changeOwnStore", "identity.LockAccount", "帳號列是處分、開店關店與刪帳的排隊點；同交易改店家狀態，晚到的變更會蓋在刪帳或處分之後"},
	{"seller/internal/closing.Service.close", "identity.RemoveRole", "同交易收回這個帳號的賣家角色"},
	{"seller/internal/closing.Service.Reopen", "identity.GrantRole", "同交易授予這個帳號的賣家角色"},
	{"offboarding/internal/request.Service.lockAccount", "identity.LockAccount", "刪帳與退場同交易改帳號、買家、店家狀態"},
	{"offboarding/internal/request.Service.lockParticipants", "buyer.LockForDeletion", "鎖住之後同交易關閉這個買家"},
	{"offboarding/internal/request.Service.lockParticipants", "seller.LockForDeletion", "鎖住之後同交易關閉這個店家"},
	{"offboarding/internal/request.Service.AdvanceClosingStore", "seller.LockForDeletion", "鎖住後查沒有未結訂單，同交易關店；晚到的訂單沒有人收"},
	{"offboarding/internal/request.Service.cancelOne", "seller.LockForDeletion", "終止措施同時被撤銷時，取消掉的訂單不能復原"},
	{"moderation/internal/buyermeasure.Service.create", "identity.LockAccount", "帳號列是處分、開店關店與刪帳的排隊點；同交易寫停權或買家限制"},
	{"moderation/internal/buyermeasure.Service.create", "buyer.LockNotClosed", "限制措施同交易改這個買家的限制（RestrictBuyer）"},
	{"moderation/internal/buyermeasure.Service.create", "buyer.RestrictBuyer", "同交易寫這個買家的限制列"},
	{"moderation/internal/buyermeasure.Service.create", "identity.SuspendAccount", "同交易寫這個帳號的停權"},
	{"moderation/internal/buyermeasure.Service.lockForChange", "identity.LockAccount", "帳號列是處分、開店關店與刪帳的排隊點；鎖後重讀措施版本再改停權或限制"},
	{"moderation/internal/buyermeasure.Service.Update", "buyer.LockNotClosed", "限制措施同交易改這個買家的限制期限（RescheduleRestriction）"},
	{"moderation/internal/buyermeasure.Service.Update", "buyer.RescheduleRestriction", "同交易改這個買家的限制列"},
	{"moderation/internal/buyermeasure.Service.Update", "identity.RescheduleSuspension", "同交易改這個帳號的停權"},
	{"moderation/internal/buyermeasure.Service.revokeLocked", "buyer.LiftRestriction", "同交易解除這個買家的限制列"},
	{"moderation/internal/buyermeasure.Service.revokeLocked", "identity.UnsuspendAccount", "同交易解除這個帳號的停權"},
	{"moderation/internal/buyermeasure.Service.CloseDeletedAccount", "identity.LockAccount", "帳號列是處分、開店關店與刪帳的排隊點；收掉措施時晚到的新措施或申覆沒有人收"},
	{"moderation/internal/buyermeasure.Service.SubmitAppeal", "identity.LockAccount", "帳號列是處分、開店關店與刪帳的排隊點；刪帳收尾之後才寫入的申覆沒有人收"},
	{"moderation/internal/buyermeasure.Service.NotifyEnd", "identity.LockAccount", "帳號列是處分、開店關店與刪帳的排隊點；到期通知只發一次，措施同時改期時發錯的通知收不回"},
	{"moderation/internal/governance.Service.lockAccountsAndStores", "identity.LockAccount", "主管機關來函的登記與撤銷，要和引用它的措施在帳號列排隊；登記時記下已開始清除的對象"},
	{"moderation/internal/governance.Service.lockAccountsAndStores", "seller.LockAccountStores", "同上，店家列讓來函與措施、清理在同一組列上排隊"},
	{"moderation/internal/governance.Service.CreateInquiry", "seller.LockStoreAccount", "鎖住後檢查店家個資未清除才寫詢問；清除之後才寫入的詢問沒有人收"},
	{"moderation/internal/governance.Service.lockInquiry", "seller.LockStoreAccount", "詢問與案件的變更和措施、清理在店家列排隊，晚到的回覆或改期沒有人收"},
	{"moderation/internal/measure.Service.lockStints", "identity.LockAccount", "帳號列是處分、開店關店與刪帳的排隊點；同交易寫限制性措施與店家限制"},
	{"moderation/internal/measure.Service.lockStints", "seller.LockAccountStores", "同交易改這些店家的限制與關閉原因"},
	{"moderation/internal/measure.Service.prepareContentMatch", "seller.LockAccountStores", "和撤銷來源下架排隊；依已撤銷來源建立的措施沒有人撤"},
	{"moderation/internal/measure.Service.lockMeasure", "seller.LockStoreAccount", "同一措施的變更在店家列排隊，同交易改店家限制"},
	{"moderation/internal/measure.Service.lockForRequest", "identity.LockAccount", "終止措施的申覆和撤銷、刪帳在帳號列排隊，晚到的申覆沒有人收"},
	{"moderation/internal/measure.Service.lockForRequest", "seller.LockAccountStores", "申覆同交易寫店家的依法保留，和清理、撤銷在店家列排隊"},
	{"moderation/internal/measure.Service.lockMeasureScope", "identity.LockAccount", "撤銷終止同交易改帳號名下店家與限制"},
	{"moderation/internal/measure.Service.lockMeasureScope", "seller.LockAccountStores", "撤銷同交易改這些店家的限制與關閉原因"},
	{"moderation/internal/measure.Service.planRevoke", "seller.ReopenPlan", "決定要重開哪一家店，同交易重開它"},
	{"moderation/internal/measure.Service.lockRepostSources", "seller.LockAccountStores", "和撤銷來源措施排隊；依已撤銷來源作成的重貼下架沒有人撤"},
	{"moderation/internal/measure.Service.LockRepostParties", "seller.LockAccountStores", "同交易扣住重貼內容，來源同時被撤銷時扣住的內容沒有人放"},
	{"moderation/internal/measure.Service.ReactivateSamples", "seller.LockAccountStores", "和撤銷排隊；重新啟用已撤銷措施的樣本會繼續自動下架，沒有人停"},
	{"moderation/internal/measure.Service.NotifyEnd", "seller.LockAccountStores", "到期通知只發一次並結束改善要求，措施同時改期時發錯的通知收不回"},
	{"moderation/internal/measure.Service.EffectTermination", "seller.LockStoreAccount", "鎖住之後同交易讓店家進入終止關閉"},
	{"moderation/internal/measure.Service.EffectTermination", "seller.LockAccountStores", "鎖住之後同交易重算停權並讓這些店家進入關閉"},
	{"moderation/internal/report.Service.lockReporter", "seller.LockNotRetired", "晚到的檢舉進審核佇列，佇列不依檢舉人狀態過濾，也沒有清理"},
	{"moderation/internal/report.Service.lockReporter", "buyer.LockNotClosed", "晚到的檢舉進審核佇列，佇列不依檢舉人狀態過濾，也沒有清理"},
	{"moderation/internal/report.Service.lockReportParticipants", "buyer.LockNotClosed", "檢舉人與被檢舉買家是否已關閉決定收不收，晚到的案件沒有人收"},
	{"moderation/internal/report.Service.freezeEvidence", "buyer.LockReportEvidenceTarget", "證據快照要和被檢舉的列一致，凍結前被改掉的內容補不回"},
	{"moderation/internal/report.Service.freezeEvidence", "seller.LockReportEvidenceTarget", "證據快照要和被檢舉的列一致，凍結前被改掉的內容補不回"},
}

func TestEveryStateLockCallerIsListedWithAReason(t *testing.T) {
	fset, scan := scanRepositoryStateLocks(t)
	for _, known := range []string{"buyer.LockActive", "identity.ShareLockAccount", "seller.LockNotRetired"} {
		if !slices.Contains(scan.PureLock, known) {
			t.Fatalf("掃描沒有找到 %s：檢查範圍不對（找到 %v）", known, scan.PureLock)
		}
	}
	for _, problem := range CheckStateLockCallers(fset, scan, stateLockEntries) {
		t.Error(problem)
	}
}

type stateFixtureImporter map[string]*types.Package

func (i stateFixtureImporter) Import(path string) (*types.Package, error) {
	if p := i[path]; p != nil {
		return p, nil
	}
	return nil, fmt.Errorf("fixture 沒有 %s", path)
}

func stateLockFixture(t *testing.T) (*token.FileSet, StateLockScan) {
	t.Helper()
	fset := token.NewFileSet()
	imp := stateFixtureImporter{}
	var pkgs []StatePackage
	add := func(path, src string) {
		f, err := parser.ParseFile(fset, path+"/x.go", src, 0)
		if err != nil {
			t.Fatal(err)
		}
		info := &types.Info{Defs: map[*ast.Ident]types.Object{}, Uses: map[*ast.Ident]types.Object{}}
		pkg, err := (&types.Config{Importer: imp}).Check(path, fset, []*ast.File{f}, info)
		if err != nil {
			t.Fatal(err)
		}
		imp[path] = pkg
		pkgs = append(pkgs, StatePackage{Path: path, Files: []*ast.File{f}, Info: info})
	}
	buyerPath, sellerPath := modulesPath+"buyer", modulesPath+"seller"
	add(buyerPath+"/internal/store", `package store
type Queries struct{}
func (*Queries) Share()  {}
func (*Queries) Rename() {}
`)
	add(buyerPath, `package buyer
import "`+buyerPath+`/internal/store"
type Module struct{ q *store.Queries }
func (m *Module) LockActive(id int64) error     { return m.share() }
func (m *Module) LockValue(id int64) error      { return m.share() }
func (m *Module) LockPort(id int64) error       { return m.share() }
func (m *Module) LockForwarded(id int64) error  { return m.share() }
func (m *Module) LockNobody(id int64) error     { return m.share() }
func (m *Module) Update(id int64) error         { m.q.Share(); m.q.Rename(); return nil }
func (m *Module) share() error                  { m.q.Share(); return nil }
`)
	add(sellerPath+"/internal/store", `package store
type Queries struct{}
func (*Queries) Read() {}
`)
	add(sellerPath, `package seller
import "`+sellerPath+`/internal/store"
type Module struct{ q *store.Queries }
func (m *Module) LockActive(id int64) error { m.q.Read(); return nil }
`)
	add(modulesPath+"social", `package social
import (
	"`+buyerPath+`"
	"`+sellerPath+`"
)
type port interface{ LockPort(int64) error }
type forwarder interface{ LockForwarded(int64) error }
type adapter struct{ inner forwarder }
func (a adapter) LockForwarded(id int64) error { return a.inner.LockForwarded(id) }
type Service struct {
	b *buyer.Module
	s *seller.Module
	p port
	f forwarder
}
func (s Service) Direct() error  { return s.b.LockActive(1) }
func (s Service) Value() error   { lock := s.b.LockValue; return lock(1) }
func (s Service) Port() error    { return s.p.LockPort(1) }
func (s Service) Forward() error { return s.f.LockForwarded(1) }
func (s Service) Other() error   { return s.s.LockActive(1) }
func (s Service) Write() error   { return s.b.Update(1) }
`)
	queries := map[string]map[string]string{
		"buyer": {
			"Share":  "SELECT buyer_id FROM buyer.buyers WHERE buyer_id = 1 FOR SHARE",
			"Rename": "UPDATE buyer.buyers SET display_name = '' WHERE buyer_id = 1",
		},
		"seller": {"Read": "SELECT store_id FROM seller.stores"},
	}
	scan, err := ScanStateLocks(pkgs, imp, StatusTables, queries)
	if err != nil {
		t.Fatal(err)
	}
	return fset, scan
}

var stateLockFixtureEntries = []StateLockEntry{
	{"social.Service.Direct", "buyer.LockActive", "理由"},
	{"social.Service.Value", "buyer.LockValue", "理由"},
	{"social.Service.Port", "buyer.LockPort", "理由"},
	{"social.Service.Forward", "buyer.LockForwarded", "理由"},
}

func TestStateLockScanFindsPureLocksAndTheirCrossModuleCallers(t *testing.T) {
	t.Parallel()
	_, scan := stateLockFixture(t)
	wantMethods := []string{"buyer.LockActive", "buyer.LockForwarded", "buyer.LockNobody", "buyer.LockPort", "buyer.LockValue"}
	if !slices.Equal(scan.Methods, wantMethods) || !slices.Equal(scan.PureLock, wantMethods) {
		t.Fatalf("Methods = %v，PureLock = %v，預期 %v", scan.Methods, scan.PureLock, wantMethods)
	}
	var got, want []string
	for _, c := range scan.Calls {
		got = append(got, c.Caller+" → "+c.Method)
	}
	for _, e := range stateLockFixtureEntries {
		want = append(want, e.Caller+" → "+e.Method)
	}
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Fatalf("Calls = %v，預期 %v", got, want)
	}
}

func TestStateLockListProblems(t *testing.T) {
	t.Parallel()
	fset, scan := stateLockFixture(t)
	orphan := "buyer.LockNobody 是只上鎖"
	blank := slices.Clone(stateLockFixtureEntries)
	blank[0].Reason = " "
	extra := append(slices.Clone(stateLockFixtureEntries), StateLockEntry{"social.Service.Gone", "buyer.LockActive", "理由"})
	for name, c := range map[string]struct {
		listed []StateLockEntry
		want   string
	}{
		"漏登記":   {stateLockFixtureEntries[1:], "social.Service.Direct 呼叫了"},
		"多出的項目": {extra, "social.Service.Gone → buyer.LockActive 在程式裡已不存在"},
		"空理由":   {blank, "social.Service.Direct → buyer.LockActive 沒有寫理由"},
		"沒人呼叫":  {stateLockFixtureEntries, orphan},
	} {
		got := CheckStateLockCallers(fset, scan, c.listed)
		if !anyContains(got, c.want) {
			t.Errorf("%s：缺少「%s」：%v", name, c.want, got)
		}
	}
	if got := CheckStateLockCallers(fset, scan, stateLockFixtureEntries); len(got) != 1 || !anyContains(got, orphan) {
		t.Errorf("完整清單應只剩沒人呼叫的方法：%v", got)
	}
}
