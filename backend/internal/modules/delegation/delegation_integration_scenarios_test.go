//go:build integration

package delegation

import (
	"context"
	"errors"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/delegation/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/delegation/internal/text"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/errsentence"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

func wantKind(t *testing.T, err error, want apperr.Kind) {
	t.Helper()
	if got := apperr.KindOf(err); got != want || err == nil {
		t.Fatalf("err = %v（分類 %v），預期分類 %v", err, got, want)
	}
}

func wantMessage(t *testing.T, err error, want string) {
	t.Helper()
	var ae *apperr.Error
	if !errors.As(err, &ae) || errsentence.Of(ae) != want {
		t.Fatalf("err = %v，預期訊息 %q", err, want)
	}
}

func sameCapabilitySet(a, b []Capability) bool {
	x, y := slices.Clone(a), slices.Clone(b)
	slices.Sort(x)
	slices.Sort(y)
	return slices.Equal(x, y)
}

func fromCapabilities(caps []Capability) []string {
	out := make([]string, len(caps))
	for i, cap := range caps {
		out[i] = string(cap)
	}
	return out
}

var testStore = idfixture.Store(2685914682)

func (f *fixture) delegationAdmin(t *testing.T, email string, owner bool) ids.AdminID {
	t.Helper()
	id := f.admin(t, email)
	if owner {
		f.grantOwner(t, id)
	}
	return id
}

func storeOf(id ids.StoreID, status seller.Status, suspended bool) seller.Store {
	var st seller.Store
	st.StoreID, st.AccountID, st.StoreName, st.Status, st.Sanctions = id, idfixture.Account(idfixture.Number(idfixture.OffsetStore(id, int64(7)).UUID())), "梨山盛花園", status, sanctionsOf(suspended)
	st.Conditions = seller.Conditions{
		Derived: true, Active: status != seller.Closed, NotClosing: status != seller.Closing, KYCApproved: true, TransfersActive: true,
		StoreName: true, Logo: true, Address: true,
	}
	return st
}

func liveFn(id ids.StoreID) (seller.Store, error) {
	return storeOf(id, seller.Active, false), nil
}

func missingFn(ids.StoreID) (seller.Store, error) {
	return seller.Store{}, apperr.DeveloperOnly(apperr.KindNotFound, "store not found")
}

var errSellerDown = errors.New("seller 沒有回應")

func downFn(ids.StoreID) (seller.Store, error) { return seller.Store{}, errSellerDown }

func wantSellerError(t *testing.T, err error) {
	t.Helper()
	if !errors.Is(err, errSellerDown) || apperr.KindOf(err) != apperr.KindInternal {
		t.Fatalf("err = %v（kind %v），預期原樣的 seller 錯誤、Internal", err, apperr.KindOf(err))
	}
}

func fixedFn(status seller.Status, suspended bool) func(ids.StoreID) (seller.Store, error) {
	return func(id ids.StoreID) (seller.Store, error) { return storeOf(id, status, suspended), nil }
}

func (f *fixture) grant(t *testing.T, admin ids.AdminID, storeID ids.StoreID, caps ...Capability) GrantedAuthorization {
	t.Helper()
	if len(caps) == 0 {
		caps = []Capability{model.CapabilityProductsRead, CapabilityProductsWrite, model.CapabilityPostsRead, model.CapabilityPostsWrite, model.CapabilityPostsPublish, model.CapabilityOrdersRead}
	}
	g, err := f.m.GrantDelegationAuthorization(context.Background(), DelegationAuthorizationChange{
		AdminID: admin, StoreID: storeID, Source: model.AuthorizationContract, SourceReference: "CT-2026-0927",
		Capabilities: caps, OperationReason: "合約簽署",
	})
	if err != nil {
		t.Fatal(err)
	}
	return g
}

func startInput(admin ids.AdminID, storeID ids.StoreID, key string, caps ...Capability) StartDelegationInput {
	if len(caps) == 0 {
		caps = []Capability{model.CapabilityProductsRead, CapabilityProductsWrite}
	}
	return StartDelegationInput{
		AdminID: admin, StoreID: storeID, Reason: model.ReasonSellerRequest,
		CaseReference: "HK-2026-0927", Capabilities: caps, TTLSeconds: 1800,
		RequestID: "req-" + key, CorrelationID: "corr-" + key, UserAgent: "integration-test",
	}
}

func (f *fixture) create(t *testing.T, in StartDelegationInput) StartedDelegation {
	t.Helper()
	s, err := f.m.StartDelegation(context.Background(), in)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

type issuedSession = StartedDelegation

func (f *fixture) start(t *testing.T, in StartDelegationInput) issuedSession {
	t.Helper()
	return f.create(t, in)
}

func (f *fixture) end(ctx context.Context, s issuedSession) error {
	_, err := f.m.EndOwnDelegationSession(ctx, s.Session.ID, s.Session.Actor.AdminID)
	return err
}

func (f *fixture) resolve(ctx context.Context, s issuedSession, activity bool) (DelegationSession, error) {
	got, err := f.m.OwnDelegationSession(ctx, s.Session.ID, s.Session.Actor.AdminID)
	if err != nil || !activity {
		return got, err
	}
	if err := f.m.TouchDelegation(ctx, s.Session.ID); err != nil {
		return got, err
	}
	return f.m.OwnDelegationSession(ctx, s.Session.ID, s.Session.Actor.AdminID)
}

func wantDenial(t *testing.T, err error, d DelegationDenial) {
	t.Helper()
	got, ok := DelegationDenialOf(err)
	if !ok || got.Denial != d {
		t.Fatalf("err = %v，預期拒絕 %d", err, d)
	}
}

func TestDelegationLifecycle(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	admin := f.delegationAdmin(t, "ops@hawkr.example", true)
	f.grant(t, admin, testStore)

	pre, err := f.m.DelegationPreflight(ctx, DelegationPreflightInput{AdminID: admin, StoreID: testStore})
	if err != nil || !pre.Allowed || !pre.TargetKnown || pre.Target.StoreName != "梨山盛花園" || len(pre.Capabilities) != 6 ||
		pre.TTL != 30*time.Minute || pre.IdleTimeout != 15*time.Minute || pre.Actor.DisplayName != "ops@hawkr.example" {
		t.Fatalf("preflight = %+v, %v", pre, err)
	}
	started := f.create(t, startInput(admin, testStore, "ik-1"))
	s := started.Session
	if s.Status != model.DelegationActive || s.Revision != 0 || !regexp.MustCompile(`^OPS-[0-9A-Z]{13}$`).MatchString(s.DisplayCode) ||
		s.Target.SellerAccountID != idfixture.Account(idfixture.Number(idfixture.OffsetStore(testStore, int64(7)).UUID())) || s.ExpiresAt.Sub(s.IssuedAt) != 30*time.Minute {
		t.Fatalf("建立 = %+v", started)
	}

	a, err := f.resolve(ctx, started, false)
	if err != nil {
		t.Fatal(err)
	}
	f.now = f.now.Add(10 * time.Second)
	b, _ := f.resolve(ctx, started, false)
	if a.ID != s.ID || a.Revision != b.Revision || !a.ExpiresAt.Equal(b.ExpiresAt) || a.Status != b.Status {
		t.Fatalf("兩次讀取不同：%+v %+v", a, b)
	}

	f.now = f.now.Add(50 * time.Second)
	if err := f.end(ctx, started); err != nil {
		t.Fatal(err)
	}
	ended, err := f.resolve(ctx, started, false)
	if err != nil || ended.Status != model.DelegationExpired || ended.Revision != 1 || ended.EndedAt == nil ||
		!ended.ExpiresAt.Equal(s.ExpiresAt) {
		t.Fatalf("結束後 = %+v, %v", ended, err)
	}
	if err := f.end(ctx, started); err != nil {
		t.Fatalf("重複結束 = %v", err)
	}
}

func TestPreflightDenials(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	admin := f.delegationAdmin(t, "ops@hawkr.example", true)
	other := f.delegationAdmin(t, "other@hawkr.example", true)
	outsider := f.delegationAdmin(t, "outsider@hawkr.example", false)
	preflight := func(adminID ids.AdminID, storeID ids.StoreID) DelegationPreflight {
		t.Helper()
		p, err := f.m.DelegationPreflight(ctx, DelegationPreflightInput{AdminID: adminID, StoreID: storeID})
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	wantDenied := func(p DelegationPreflight, d DelegationDenial) {
		t.Helper()
		if p.Allowed || p.Denial != d || p.DeniedLabel.String() == "" || len(p.ReasonOptions) != 3 || len(p.Capabilities) == 0 {
			t.Fatalf("= %+v，預期拒絕 %d", p, d)
		}
	}

	f.storeFn = downFn
	p := preflight(outsider, testStore)
	wantDenied(p, DenialAdminNotAllowlisted)
	if p.TargetKnown || p.Target.StoreID != testStore || len(p.Capabilities) != 10 {
		t.Fatalf("還沒讀到店家 = %+v", p)
	}
	_, err := f.m.DelegationPreflight(ctx, DelegationPreflightInput{AdminID: admin, StoreID: testStore})
	wantSellerError(t, err)
	f.storeFn = missingFn
	wantDenied(preflight(admin, testStore), DenialStoreNotDelegable)
	f.storeFn = fixedFn(seller.Closed, false)
	p = preflight(admin, testStore)
	wantDenied(p, DenialStoreClosed)
	if p.DeniedLabel != seller.StoreActionUnavailableText(seller.StoreReasonStoreClosed, seller.StoreActionDelegate) || !p.TargetKnown || p.Target.StoreName == "" {
		t.Fatalf("已關閉 = %+v", p)
	}
	f.storeFn = liveFn
	wantDenied(preflight(admin, testStore), DenialAuthorizationNotFound)

	f.grant(t, admin, testStore, model.CapabilityPostsRead)
	for name, tc := range map[string]struct {
		fn    func(ids.StoreID) (seller.Store, error)
		label string
	}{
		"停權":  {fixedFn(seller.Active, true), seller.StoreActionUnavailableText(seller.StoreReasonAccountSuspended, seller.StoreActionDelegate).String()},
		"關閉中": {fixedFn(seller.Closing, false), seller.StoreActionUnavailableText(seller.StoreReasonStoreClosing, seller.StoreActionDelegate).String()},
	} {
		f.storeFn = tc.fn
		p = preflight(admin, testStore)
		wantDenied(p, DenialStoreNotOperable)
		if p.DeniedLabel.String() != tc.label {
			t.Fatalf("%s：標籤 %q，預期 seller 給的句子 %q", name, p.DeniedLabel.String(), tc.label)
		}
		if !slices.Equal(p.Capabilities, []Capability{model.CapabilityPostsRead}) {
			t.Fatalf("%s：不允許時回「會核發的集合」：%v", name, p.Capabilities)
		}
	}
	f.storeFn = liveFn
	if p := preflight(admin, testStore); !p.Allowed {
		t.Fatalf("= %+v", p)
	}

	f.now = f.now.Add(time.Minute)
	until := f.now.Add(time.Hour)
	if _, err := f.m.UpdateDelegationAuthorization(ctx, DelegationAuthorizationChange{
		AdminID: admin, StoreID: testStore, Source: model.AuthorizationContract, SourceReference: "CT-2026-0927",
		Capabilities: []Capability{model.CapabilityPostsRead}, EffectiveUntil: &until, OperationReason: "合約期限",
	}); err != nil {
		t.Fatal(err)
	}
	f.now = until
	wantDenied(preflight(admin, testStore), DenialAuthorizationRevoked)

	var store2 = idfixture.OffsetStore(testStore, 1)
	f.grant(t, admin, store2)
	f.start(t, startInput(admin, store2, "ik-1"))
	wantDenied(preflight(admin, store2), DenialActorBusy)
	wantDenied(preflight(other, store2), DenialStoreBusy)

	var store4 = idfixture.OffsetStore(testStore, 3)
	f.grant(t, admin, store4)
	if _, err := f.m.RevokeDelegationAuthorization(ctx, DelegationAuthorizationRevocation{AdminID: admin, StoreID: store4, Reason: "合約到期"}); err != nil {
		t.Fatal(err)
	}
	wantDenied(preflight(other, store4), DenialAuthorizationRevoked)
}

func TestStartDelegationValidatesAndReevaluatesTheGrant(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	admin := f.delegationAdmin(t, "ops@hawkr.example", true)

	_, err := f.m.StartDelegation(ctx, startInput(admin, testStore, "ik-1"))
	wantDenial(t, err, DenialAuthorizationNotFound)
	wantMessage(t, err, text.DelegationAdminAuthorizationNotEnabled().String())

	f.grant(t, admin, testStore, model.CapabilityProductsRead)
	invalid := map[string]func(*StartDelegationInput){
		"不認得的理由":   func(in *StartDelegationInput) { in.Reason = "seller_request" },
		"沒有案件編號":   func(in *StartDelegationInput) { in.CaseReference = "" },
		"案件編號太短":   func(in *StartDelegationInput) { in.CaseReference = "HK1" },
		"沒有能力":     func(in *StartDelegationInput) { in.Capabilities = nil },
		"不認得的能力":   func(in *StartDelegationInput) { in.Capabilities = []Capability{"orders.refund"} },
		"重複的能力":    func(in *StartDelegationInput) { in.Capabilities = []Capability{"PRODUCTS_READ", "PRODUCTS_READ"} },
		"TTL 是零":   func(in *StartDelegationInput) { in.TTLSeconds = 0 },
		"TTL 超過上限": func(in *StartDelegationInput) { in.TTLSeconds = 1801 },
	}
	for name, mut := range invalid {
		in := startInput(admin, testStore, "ik-1", model.CapabilityProductsRead)
		mut(&in)
		_, err := f.m.StartDelegation(ctx, in)
		if d, ok := DelegationDenialOf(err); !ok || d.Denial != DenialInvalidCommand {
			t.Errorf("%s = %v，預期 9260", name, err)
		}
	}
	_, err = f.m.StartDelegation(ctx, startInput(admin, testStore, "ik-1", model.CapabilityProductsRead, CapabilityProductsWrite))
	wantDenial(t, err, DenialCapabilityDenied)
	if n := f.count(t, `SELECT count(*) FROM delegation.delegated_operation_sessions`); n != 0 {
		t.Fatalf("拒絕的建立留下 %d 列", n)
	}
	s := f.start(t, startInput(admin, testStore, "ik-1", model.CapabilityProductsRead))
	if s.Session.Actor.DisplayName != "ops@hawkr.example" {
		t.Fatalf("沒有帶顯示名時用 email：%+v", s.Session.Actor)
	}
}

func TestSessionCaseReferenceIsNotNullInSchema(t *testing.T) {
	f := setup(t)
	var nullable string
	if err := f.db.Pool().QueryRow(context.Background(), `SELECT is_nullable FROM information_schema.columns WHERE table_schema = 'delegation' AND table_name = 'delegated_operation_sessions' AND column_name = 'case_reference'`).Scan(&nullable); err != nil {
		t.Fatal(err)
	}
	if nullable != "NO" {
		t.Fatalf("delegated_operation_sessions.case_reference is_nullable = %q", nullable)
	}
}

func TestConcurrentStartsForOneStoreCreateOneSession(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	admin := f.delegationAdmin(t, "ops@hawkr.example", true)
	f.grant(t, admin, testStore)
	const n = 5
	var wg sync.WaitGroup
	errs := make([]error, n)
	for i := range n {
		wg.Go(func() { _, errs[i] = f.m.StartDelegation(ctx, startInput(admin, testStore, "ik-1")) })
	}
	wg.Wait()
	succeeded := 0
	for _, err := range errs {
		if err == nil {
			succeeded++
		}
	}
	if succeeded != 1 {
		t.Fatalf("%d 個成功，預期 1：%v", succeeded, errs)
	}
	if c := f.count(t, `SELECT count(*) FROM delegation.delegated_operation_sessions`); c != 1 {
		t.Fatalf("%d 列，預期 1", c)
	}
}

func TestIdleTimeout(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	admin := f.delegationAdmin(t, "ops@hawkr.example", true)
	f.grant(t, admin, testStore)
	var store2 = idfixture.OffsetStore(testStore, 1)
	f.grant(t, admin, store2)
	other := f.delegationAdmin(t, "other@hawkr.example", true)

	polled := f.start(t, startInput(admin, testStore, "ik-1"))
	active := f.start(t, startInput(other, store2, "ik-2"))
	for range 5 {
		f.now = f.now.Add(4 * time.Minute)
		if _, err := f.resolve(ctx, polled, false); err != nil {
			t.Fatal(err)
		}
		if _, err := f.resolve(ctx, active, true); err != nil {
			t.Fatal(err)
		}
	}
	if s, _ := f.resolve(ctx, polled, false); s.Status != model.DelegationExpired {
		t.Fatalf("輪詢不得順延閒置逾時：%s", s.Status)
	}
	if s, _ := f.resolve(ctx, active, false); s.Status != model.DelegationActive || s.Revision != 0 {
		t.Fatalf("代行資源的路由要順延，而且不動 revision：%+v", s)
	}
	s, err := f.resolve(ctx, polled, true)
	if err != nil || s.Status != model.DelegationExpired {
		t.Fatalf("= %+v, %v", s, err)
	}
	if p, err := f.m.DelegationPreflight(ctx, DelegationPreflightInput{AdminID: admin, StoreID: testStore}); err != nil || !p.Allowed {
		t.Fatalf("preflight = %+v, %v", p, err)
	}
	if n := f.count(t, `SELECT count(*) FROM delegation.delegated_operation_sessions WHERE id = $1 AND ended_at IS NULL AND expires_at > $2`,
		polled.Session.ID, f.now); n != 1 {
		t.Fatal("fixture：這一列要還沒 hard 到期、也還沒結束")
	}
	again := f.start(t, startInput(admin, testStore, "ik-3"))
	if again.Session.ID == polled.Session.ID {
		t.Fatal("要建立新的 session")
	}
	if n := f.count(t, `SELECT count(*) FROM delegation.delegated_operation_sessions WHERE id = $1 AND ended_at IS NOT NULL`, polled.Session.ID); n != 1 {
		t.Fatal("閒置逾時的列要被結束，否則它繼續佔著 partial unique index")
	}
	f.now = active.Session.ExpiresAt
	if s, _ := f.resolve(ctx, active, true); s.Status != model.DelegationExpired {
		t.Fatalf("hard 到期 = %s", s.Status)
	}
}

func TestRevokeDelegation(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	admin := f.delegationAdmin(t, "ops@hawkr.example", true)
	governor := f.delegationAdmin(t, "governor@hawkr.example", false)
	f.grant(t, admin, testStore)
	s := f.start(t, startInput(admin, testStore, "ik-1"))

	_, err := f.m.RevokeDelegation(ctx, RevokeDelegationInput{SessionID: s.Session.ID, AdminID: governor, Reason: ""})
	wantDenial(t, err, DenialInvalidCommand)
	_, err = f.m.RevokeDelegation(ctx, RevokeDelegationInput{SessionID: ids.New[ids.DelegationSessionID](uuid.NewV7), AdminID: governor, Reason: "異常"})
	wantDenial(t, err, DenialSessionNotFound)

	f.now = f.now.Add(90 * time.Second)
	revoked, err := f.m.RevokeDelegation(ctx, RevokeDelegationInput{SessionID: s.Session.ID, AdminID: governor, Reason: "賣家要求中止"})
	if err != nil || revoked.Status != DelegationRevoked || revoked.Revision != 1 || revoked.RevokedAt == nil || revoked.EndedAt == nil ||
		*revoked.RevokedByAdminID != governor || *revoked.RevokeReason != "賣家要求中止" {
		t.Fatalf("撤銷 = %+v, %v", revoked, err)
	}
	f.now = f.now.Add(time.Minute)
	again, err := f.m.RevokeDelegation(ctx, RevokeDelegationInput{SessionID: s.Session.ID, AdminID: admin, Reason: "再撤一次"})
	if err != nil || !again.RevokedAt.Equal(*revoked.RevokedAt) || again.Revision != 1 || *again.RevokeReason != "賣家要求中止" {
		t.Fatalf("重放 = %+v, %v", again, err)
	}
	first, err := f.m.DelegationSessionSummary(ctx, s.Session.ID)
	if err != nil || first.Duration != 90*time.Second || first.Session.RevokedByDisplayName == nil ||
		*first.Session.RevokedByDisplayName != "governor@hawkr.example" {
		t.Fatalf("摘要 = %+v, %v", first, err)
	}
	f.now = f.now.Add(10 * time.Minute)
	if second, _ := f.m.DelegationSessionSummary(ctx, s.Session.ID); second.Duration != first.Duration {
		t.Fatalf("時長 %v → %v", first.Duration, second.Duration)
	}
	if r, err := f.resolve(ctx, s, true); err != nil || r.Status != DelegationRevoked {
		t.Fatalf("= %+v, %v", r, err)
	}
}

func TestRevokeKeepsAnEarlierEnd(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	admin := f.delegationAdmin(t, "ops@hawkr.example", true)
	f.grant(t, admin, testStore)
	s := f.start(t, startInput(admin, testStore, "ik-1"))
	f.now = f.now.Add(2 * time.Minute)
	if err := f.end(ctx, s); err != nil {
		t.Fatal(err)
	}
	endedAt := f.now
	f.now = f.now.Add(time.Hour)
	r, err := f.m.RevokeDelegation(ctx, RevokeDelegationInput{SessionID: s.Session.ID, AdminID: admin, Reason: "事後補治理痕跡"})
	if err != nil || r.EndedAt == nil || !r.EndedAt.Equal(endedAt) {
		t.Fatalf("撤銷已經結束的 session 保留原本的結束時刻：%+v, %v", r, err)
	}
}

func TestSummaryDurationStopsAtIdleTimeout(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	admin := f.delegationAdmin(t, "ops@hawkr.example", true)
	f.grant(t, admin, testStore)
	s := f.start(t, startInput(admin, testStore, "ik-1"))
	f.now = f.now.Add(time.Minute)
	if _, err := f.resolve(ctx, s, true); err != nil {
		t.Fatal(err)
	}
	f.now = f.now.Add(20 * time.Minute)
	first, err := f.m.DelegationSessionSummary(ctx, s.Session.ID)
	if err != nil || first.Session.Status != model.DelegationExpired || first.Session.EndedAt != nil || first.Duration != time.Minute {
		t.Fatalf("右端是最後活動（1 分鐘），不是現在也不是最後活動加閒置：%+v, %v", first, err)
	}
	if _, err := f.m.RevokeDelegation(ctx, RevokeDelegationInput{SessionID: s.Session.ID, AdminID: admin, Reason: "閒置之後撤銷"}); err != nil {
		t.Fatal(err)
	}
	if after, _ := f.m.DelegationSessionSummary(ctx, s.Session.ID); after.Duration != time.Minute || after.Session.EndedAt == nil {
		t.Fatalf("= %+v", after)
	}
}

func TestAdminSignOutEndsItsDelegations(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	admin := f.delegationAdmin(t, "ops@hawkr.example", true)
	other := f.delegationAdmin(t, "other@hawkr.example", true)
	f.grant(t, admin, testStore)
	f.grant(t, admin, idfixture.OffsetStore(testStore, 1))
	mine := f.start(t, startInput(admin, testStore, "ik-1"))
	theirs := f.start(t, startInput(other, idfixture.OffsetStore(testStore, 1), "ik-2"))

	f.now = f.now.Add(time.Minute)
	if err := f.m.EndDelegationsOfAdmin(ctx, admin); err != nil {
		t.Fatal(err)
	}
	if got, err := f.resolve(ctx, mine, false); err != nil || got.Status != model.DelegationExpired {
		t.Fatalf("登出之後 credential 解出的 session 是到期（呼叫方據此拒絕），不是進行中：%+v, %v", got, err)
	}
	if got, err := f.resolve(ctx, mine, true); err != nil || got.Status != model.DelegationExpired {
		t.Fatalf("以活動方式使用也是到期，閒置期限不會把它救回來：%+v, %v", got, err)
	}
	s, err := f.m.DelegationSessionSummary(ctx, mine.Session.ID)
	if err != nil || s.Session.Status != model.DelegationExpired || s.Session.EndedAt == nil || s.Session.RevokedAt != nil || s.Session.RevokeReason != nil {
		t.Fatalf("登出的管理員的代行是結束（到期、有 ended_at），不是撤銷：%+v, %v", s, err)
	}
	if !s.Session.ExpiresAt.Equal(mine.Session.ExpiresAt) {
		t.Fatalf("結束不改到期時間：%v，原值 %v", s.Session.ExpiresAt, mine.Session.ExpiresAt)
	}
	if s, _ := f.resolve(ctx, theirs, false); s.Status != model.DelegationActive {
		t.Fatalf("別人的代行不受影響：%+v", s)
	}
	if err := f.m.EndDelegationsOfAdmin(ctx, admin); err != nil {
		t.Fatal(err)
	}
}

func TestFailedSessionRevocationRollsBackTheRoleRevocation(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	admin := f.delegationAdmin(t, "ops@hawkr.example", true)
	f.grant(t, admin, testStore)
	started := f.start(t, startInput(admin, testStore, "ik-disable"))

	_, err := f.db.Pool().Exec(ctx, `
		CREATE FUNCTION delegation.reject_revoke() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN
			IF NEW.status = 'REVOKED' THEN RAISE EXCEPTION 'reject revoke'; END IF;
			RETURN NEW;
		END $$`)
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.db.Pool().Exec(ctx, `CREATE TRIGGER reject_revoke BEFORE UPDATE ON delegation.delegated_operation_sessions
		FOR EACH ROW EXECUTE FUNCTION delegation.reject_revoke()`)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.identity.RevokeAdminRole(ctx, roleChange(admin)); err == nil {
		t.Fatal("撤銷 session 失敗時，角色撤銷必須一起回滾")
	}
	if n := f.count(t, `SELECT count(*) FROM identity.admin_roles WHERE admin_id = $1`, admin); n != 1 {
		t.Fatalf("回滾後的角色列 = %d", n)
	}
	session, err := f.resolve(ctx, started, false)
	if err != nil || session.Status != DelegationActive {
		t.Fatalf("回滾後 session = %+v, %v", session, err)
	}
	if _, err := f.db.Pool().Exec(ctx, `DROP TRIGGER reject_revoke ON delegation.delegated_operation_sessions`); err != nil {
		t.Fatal(err)
	}
	if _, err := f.identity.RevokeAdminRole(ctx, roleChange(admin)); err != nil {
		t.Fatal(err)
	}
	if n := f.count(t, `SELECT count(*) FROM identity.admin_roles WHERE admin_id = $1`, admin); n != 0 {
		t.Fatalf("撤銷後的角色列 = %d", n)
	}
	session, err = f.resolve(ctx, started, false)
	if err != nil || session.Status != DelegationRevoked || session.RevokeReason == nil || *session.RevokeReason != RevokeReasonAdminRoleRevoked {
		t.Fatalf("撤銷後 session = %+v, %v", session, err)
	}
}

func operationInput(sessionID ids.DelegationSessionID, key string) model.OperationAuditInput {
	return model.OperationAuditInput{
		SessionID: sessionID, Capability: CapabilityProductsWrite, Action: AuditProductUpdate, ResourceType: ResourceProduct,
		ResourceID: "2701445588392017", ResourceName: "梨山水蜜桃",
		RequestID: "req-" + key, CorrelationID: "corr-" + key,
	}
}

func (f *fixture) succeeded(t *testing.T, in model.OperationAuditInput) ids.AdminAuditLogID {
	t.Helper()
	in.AuditID = ids.New[ids.AdminAuditLogID](uuid.NewV7)
	if err := f.m.audit.RecordOperation(context.Background(), in, model.OperationOutcome{ResourceID: in.ResourceID, ResourceName: in.ResourceName}); err != nil {
		t.Fatal(err)
	}
	return in.AuditID
}

func (f *fixture) failed(t *testing.T, s DelegationSession, in model.OperationAuditInput) {
	t.Helper()
	if err := f.m.audit.RecordFailure(context.Background(), model.FailureAuditInput{
		Session: s, Capability: in.Capability, Action: in.Action, ResourceType: in.ResourceType, ResourceID: in.ResourceID,
		RequestID: in.RequestID, CorrelationID: in.CorrelationID, Cause: errors.New("boom"),
	}); err != nil {
		t.Fatal(err)
	}
}

func (f *fixture) auditRow(t *testing.T, id ids.AdminAuditLogID) AuditLog {
	t.Helper()
	p, err := f.m.DelegationAuditLogs(context.Background(), AuditLogFilter{}, DelegationPaging[ids.AdminAuditLogID]{PageSize: 50})
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range p.Logs {
		if l.ID == id {
			return l
		}
	}
	t.Fatalf("找不到稽核 %s", id)
	return AuditLog{}
}

func TestRecordedOperationCarriesTheOutcomeAndSessionReason(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	admin := f.delegationAdmin(t, "ops@hawkr.example", true)
	f.grant(t, admin, testStore)
	s := f.start(t, startInput(admin, testStore, "ik-1"))

	in := operationInput(s.Session.ID, "ik-outcome")
	in.ResourceVersionBefore, in.AuditID = ptr(int64(12)), ids.New[ids.AdminAuditLogID](uuid.NewV7)
	if err := f.m.audit.RecordOperation(ctx, in, model.OperationOutcome{VersionAfter: 13, ChangedFields: []ChangedField{{Field: "title", Label: "標題", Before: "舊的", After: "新的"}}}); err != nil {
		t.Fatal(err)
	}
	l := f.auditRow(t, in.AuditID)
	if l.Result != model.AuditSucceeded || len(l.ChangedFields) != 1 ||
		l.ResourceID == nil || *l.ResourceID != "2701445588392017" || l.ResourceVersionAfter == nil || *l.ResourceVersionAfter != 13 {
		t.Fatalf("稽核列 = %+v", l)
	}
	if l.ReasonCode != string(s.Session.Reason) || l.CaseReference != s.Session.CaseReference {
		t.Fatalf("稽核讀取沒有回傳 session 的理由：%+v", l)
	}
}

func TestPIIRevealAuditUsesSessionReason(t *testing.T) {
	f := setup(t)
	admin := f.delegationAdmin(t, "ops@hawkr.example", true)
	f.grant(t, admin, testStore)
	s := f.start(t, startInput(admin, testStore, "ik-1", model.CapabilityOrdersRead))
	id := f.succeeded(t, model.OperationAuditInput{
		SessionID: s.Session.ID, Capability: model.CapabilityOrdersRead, Action: model.AuditOrderPIIReveal, ResourceType: model.ResourceOrder,
		ResourceID: "O123456789", RequestID: "req-pii", CorrelationID: "corr-pii",
	})
	l := f.auditRow(t, id)
	if l.ResourceID == nil || *l.ResourceID != "O123456789" || l.ResourceName != nil || l.RiskLevel != model.RiskHigh ||
		l.ReasonCode != string(s.Session.Reason) || l.CaseReference != s.Session.CaseReference {
		t.Fatalf("= %+v", l)
	}
}

func TestOperationAuditChecksTheCapabilityOnlyOnSuccess(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	admin := f.delegationAdmin(t, "ops@hawkr.example", true)
	f.grant(t, admin, testStore)
	s := f.start(t, startInput(admin, testStore, "ik-1"))
	in := operationInput(s.Session.ID, "ik-posts")
	in.Capability, in.Action, in.ResourceType = model.CapabilityPostsPublish, model.AuditPostPublish, model.ResourcePost
	wantDenial(t, f.m.audit.RecordOperation(ctx, in, model.OperationOutcome{}), DenialCapabilityDenied)
	f.failed(t, s.Session, in)
	bad := operationInput(s.Session.ID, "ik-refund")
	bad.Capability = "orders.refund"
	err := f.m.audit.RecordFailure(ctx, model.FailureAuditInput{Session: s.Session, Capability: bad.Capability, Action: bad.Action, ResourceType: bad.ResourceType, Cause: errors.New("boom")})
	if err == nil || apperr.KindOf(err) != apperr.KindInternal {
		t.Fatalf("= %v", err)
	}
}

func TestOperationAuditRequiresAUsableSessionAndAValidInput(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	admin := f.delegationAdmin(t, "ops@hawkr.example", true)
	f.grant(t, admin, testStore)
	f.grant(t, admin, idfixture.OffsetStore(testStore, 1))
	s := f.start(t, startInput(admin, testStore, "ik-1"))
	record := func(in model.OperationAuditInput) error {
		return f.m.audit.RecordOperation(ctx, in, model.OperationOutcome{})
	}

	invalid := map[string]func(*model.OperationAuditInput){
		"不認得的動作": func(in *model.OperationAuditInput) { in.Action = "ORDER_REFUND_APPROVE" },
		"資源種類":   func(in *model.OperationAuditInput) { in.ResourceType = "Product" },
		"沒有能力":   func(in *model.OperationAuditInput) { in.Capability = "" },
	}
	for name, mut := range invalid {
		in := operationInput(s.Session.ID, "ik-"+name)
		mut(&in)
		err := record(in)
		if d, ok := DelegationDenialOf(err); !ok || d.Denial != DenialInvalidCommand {
			t.Errorf("%s = %v", name, err)
		}
	}
	read := operationInput(s.Session.ID, "ik-read")
	read.Action, read.Capability = model.AuditProductRead, model.CapabilityProductsRead
	f.succeeded(t, read)

	wantDenial(t, record(operationInput(ids.New[ids.DelegationSessionID](uuid.NewV7), "ik-x")), DenialSessionNotFound)

	f.now = s.Session.ExpiresAt
	wantDenial(t, record(operationInput(s.Session.ID, "ik-late")), DenialSessionExpired)
	f.now = f.now.Add(time.Minute)
	live := f.start(t, startInput(admin, idfixture.OffsetStore(testStore, 1), "ik-2"))
	if _, err := f.m.RevokeDelegation(ctx, RevokeDelegationInput{SessionID: live.Session.ID, AdminID: admin, Reason: "中止"}); err != nil {
		t.Fatal(err)
	}
	wantDenial(t, record(operationInput(live.Session.ID, "ik-revoked")), DenialSessionRevoked)
}

func TestAuditLogsAndSummary(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	admin := f.delegationAdmin(t, "ops@hawkr.example", true)
	other := f.delegationAdmin(t, "other@hawkr.example", true)
	f.grant(t, admin, testStore)
	f.grant(t, admin, idfixture.OffsetStore(testStore, 1))
	s := f.start(t, startInput(admin, testStore, "ik-1"))
	o := f.start(t, startInput(other, idfixture.OffsetStore(testStore, 1), "ik-2"))

	f.succeeded(t, operationInput(s.Session.ID, "ik-a"))
	f.now = f.now.Add(time.Second)
	publish := operationInput(s.Session.ID, "ik-b")
	publish.Action = model.AuditProductPublish
	published := f.succeeded(t, publish)
	f.failed(t, o.Session, operationInput(o.Session.ID, "ik-c"))

	page, err := f.m.DelegationAuditLogs(ctx, AuditLogFilter{SessionID: &s.Session.ID}, DelegationPaging[ids.AdminAuditLogID]{})
	if err != nil || page.Total != 2 || len(page.Logs) != 2 || page.Logs[0].ID != published || page.Paging.PageSize != 20 {
		t.Fatalf("時間線（新到舊）= %+v, %v", page, err)
	}
	if page, _ := f.m.DelegationAuditLogs(ctx, AuditLogFilter{SessionID: &s.Session.ID, Action: model.AuditProductPublish}, DelegationPaging[ids.AdminAuditLogID]{}); page.Total != 1 {
		t.Fatalf("篩選動作 = %+v", page)
	}
	if page, _ := f.m.DelegationAuditLogs(ctx, AuditLogFilter{AdminID: &other}, DelegationPaging[ids.AdminAuditLogID]{}); page.Total != 1 || page.Logs[0].Actor.AdminID != other {
		t.Fatalf("跨 session 以管理員篩選 = %+v", page)
	}
	if page, _ := f.m.DelegationAuditLogs(ctx, AuditLogFilter{Result: model.AuditFailed}, DelegationPaging[ids.AdminAuditLogID]{PageSize: 1}); page.Total != 1 || len(page.Logs) != 1 {
		t.Fatalf("= %+v", page)
	}
	from := f.now.Add(time.Hour)
	if page, _ := f.m.DelegationAuditLogs(ctx, AuditLogFilter{From: &from}, DelegationPaging[ids.AdminAuditLogID]{}); page.Total != 0 {
		t.Fatalf("時間區間 = %+v", page)
	}
	for name, filter := range map[string]AuditLogFilter{
		"動作": {Action: "SHIP"}, "資源": {ResourceType: "sku"}, "結果": {Result: "DONE"}, "店家": {StoreID: ptr(ids.StoreID{})},
		"區間": {From: &from, To: ptr(f.now)},
	} {
		_, err := f.m.DelegationAuditLogs(ctx, filter, DelegationPaging[ids.AdminAuditLogID]{})
		if d, ok := DelegationDenialOf(err); !ok || d.Denial != DenialInvalidCommand {
			t.Errorf("%s = %v", name, err)
		}
	}
	missing := ids.New[ids.DelegationSessionID](uuid.NewV7)
	_, err = f.m.DelegationAuditLogs(ctx, AuditLogFilter{SessionID: &missing}, DelegationPaging[ids.AdminAuditLogID]{})
	wantDenial(t, err, DenialSessionNotFound)

	sum, err := f.m.DelegationSessionSummary(ctx, s.Session.ID)
	if err != nil || sum.OperationCount != 2 || sum.RiskOperationCount != 0 ||
		sum.FailedOperationCount != 0 || !slices.Equal(sum.ActionCounts, []ActionCount{{Action: model.AuditProductPublish, SucceededCount: 1}, {Action: AuditProductUpdate, SucceededCount: 1}}) || sum.AuditRetentionDays != 730 || sum.Session.Status != model.DelegationActive {
		t.Fatalf("摘要 = %+v, %v", sum, err)
	}
	insert := func(action, result string) error {
		_, err := f.db.Pool().Exec(ctx, `INSERT INTO delegation.admin_operation_audit_logs
			(id, session_id, actor_admin_id, actor_display_name, target_store_id, target_seller_account_id, target_store_name,
			 origin, capability, action, resource_type, result, request_id, correlation_id, risk_level,
			 created_at, failure_reason)
			VALUES ($1, $2, $3, 'x', $4, '00000000-0000-7000-800a-000000001092', 'x', 'INTERACTIVE', 'ORDERS_READ', $5, 'ORDER', $6, 'r', 'c', 'HIGH',
			        $7, CASE WHEN $6 = 'FAILED' THEN 'INTERNAL' END)`,
			uuid.NewV7(), s.Session.ID, admin, testStore, action, result, f.now)
		return err
	}
	for _, r := range []struct{ action, result string }{
		{"ORDER_READ", "SUCCEEDED"}, {"ORDER_READ", "FAILED"}, {"PRODUCT_DELETE", "FAILED"}, {"PRODUCT_PUBLISH", "SUCCEEDED"}, {"ORDER_PII_REVEAL", "SUCCEEDED"},
	} {
		if err := insert(r.action, r.result); err != nil {
			t.Fatal(err)
		}
	}
	sum, _ = f.m.DelegationSessionSummary(ctx, s.Session.ID)
	want := []ActionCount{
		{Action: model.AuditOrderPIIReveal, SucceededCount: 1},
		{Action: model.AuditProductPublish, SucceededCount: 2},
		{Action: AuditProductUpdate, SucceededCount: 1},
	}
	if sum.OperationCount != 4 || sum.FailedOperationCount != 1 || !slices.Equal(sum.ActionCounts, want) {
		t.Fatalf("= %+v", sum)
	}
	_, err = f.m.DelegationSessionSummary(ctx, missing)
	wantDenial(t, err, DenialSessionNotFound)
}

func TestListDelegationSessions(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	admin := f.delegationAdmin(t, "ops@hawkr.example", true)
	other := f.delegationAdmin(t, "other@hawkr.example", true)
	f.grant(t, admin, testStore)
	f.grant(t, admin, idfixture.OffsetStore(testStore, 1))
	a := f.start(t, startInput(admin, testStore, "ik-1"))
	f.now = f.now.Add(time.Second)
	b := f.start(t, startInput(other, idfixture.OffsetStore(testStore, 1), "ik-2"))
	if _, err := f.m.RevokeDelegation(ctx, RevokeDelegationInput{SessionID: a.Session.ID, AdminID: other, Reason: "中止"}); err != nil {
		t.Fatal(err)
	}

	page, err := f.m.DelegationSessions(ctx, DelegationSessionFilter{}, DelegationPaging[ids.DelegationSessionID]{})
	if err != nil || page.Total != 2 || page.Sessions[0].ID != b.Session.ID || page.Sessions[1].Status != DelegationRevoked ||
		*page.Sessions[1].RevokedByDisplayName != "other@hawkr.example" || page.Sessions[0].RevokedByDisplayName != nil {
		t.Fatalf("= %+v, %v", page, err)
	}
	if page, _ := f.m.DelegationSessions(ctx, DelegationSessionFilter{DisplayCode: b.Session.DisplayCode}, DelegationPaging[ids.DelegationSessionID]{}); page.Total != 1 {
		t.Fatalf("以代號 = %+v", page)
	}
	if page, _ := f.m.DelegationSessions(ctx, DelegationSessionFilter{StoreID: ptr(testStore)}, DelegationPaging[ids.DelegationSessionID]{}); page.Total != 1 || page.Sessions[0].ID != a.Session.ID {
		t.Fatalf("以店家 = %+v", page)
	}
	_, err = f.m.DelegationSessions(ctx, DelegationSessionFilter{DisplayCode: "OPS-123"}, DelegationPaging[ids.DelegationSessionID]{})
	wantDenial(t, err, DenialInvalidCommand)
}

func TestMissingRevokerDoesNotBreakSessionReads(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	admin := f.delegationAdmin(t, "ops@hawkr.example", true)
	revoker := f.delegationAdmin(t, "revoker@hawkr.example", true)
	f.grant(t, admin, testStore)
	s := f.start(t, startInput(admin, testStore, "ik-1"))
	if _, err := f.m.RevokeDelegation(ctx, RevokeDelegationInput{SessionID: s.Session.ID, AdminID: revoker, Reason: "中止"}); err != nil {
		t.Fatal(err)
	}
	f.deleteAdmin(t, revoker)
	summary, err := f.m.DelegationSessionSummary(ctx, s.Session.ID)
	if err != nil || summary.Session.RevokedByDisplayName != nil {
		t.Fatalf("摘要 = %+v, %v", summary, err)
	}
	page, err := f.m.DelegationSessions(ctx, DelegationSessionFilter{}, DelegationPaging[ids.DelegationSessionID]{})
	if err != nil || page.Total != 1 || page.Sessions[0].RevokedByDisplayName != nil {
		t.Fatalf("清單 = %+v, %v", page, err)
	}
}

func (f *fixture) history(t *testing.T, admin ids.AdminID, storeID ids.StoreID) AuthorizationHistoryPage {
	t.Helper()
	h, err := f.m.DelegationAuthorizationHistory(context.Background(), DelegationAuthorizationHistoryInput{AdminID: admin, StoreID: storeID, Paging: DelegationPaging[ids.DelegationAuditLogID]{}})
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func change(admin ids.AdminID, storeID ids.StoreID, key string, caps ...Capability) DelegationAuthorizationChange {
	return DelegationAuthorizationChange{
		AdminID: admin, StoreID: storeID, Source: model.AuthorizationContract, SourceReference: "CT-2026-0927",
		Capabilities: caps, OperationReason: "合約簽署", RequestID: "req", CorrelationID: "corr",
	}
}

func TestGrantAndReinstateUseOneRow(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	admin := f.delegationAdmin(t, "ops@hawkr.example", true)
	first, err := f.m.GrantDelegationAuthorization(ctx, change(admin, testStore, "g1", model.CapabilityProductsRead, CapabilityProductsWrite))
	if err != nil || first.Outcome != model.GrantCreated || !first.Authorization.Effective || first.Authorization.ApprovedByDisplayName != "ops@hawkr.example" {
		t.Fatalf("開通 = %+v, %v", first, err)
	}
	_, err = f.m.GrantDelegationAuthorization(ctx, change(admin, testStore, "g2", model.CapabilityPostsRead))
	wantDenial(t, err, DenialAuthorizationAlreadyActive)
	if p, _ := f.m.DelegationAuthorizationOfStore(ctx, admin, testStore); !p.Exists || !slices.Equal(p.Authorization.Capabilities, first.Authorization.Capabilities) {
		t.Fatalf("= %+v", p)
	}

	f.now = f.now.Add(time.Minute)
	if _, err := f.m.RevokeDelegationAuthorization(ctx, DelegationAuthorizationRevocation{AdminID: admin, StoreID: testStore, Reason: "合約到期"}); err != nil {
		t.Fatal(err)
	}
	f.now = f.now.Add(time.Minute)
	second, err := f.m.GrantDelegationAuthorization(ctx, change(admin, testStore, "g3", model.CapabilityPostsRead))
	if err != nil || second.Outcome != model.GrantReinstated || second.Authorization.ID != first.Authorization.ID ||
		second.Authorization.RevokedAt != nil || second.Authorization.RevokeReason != nil || !second.Authorization.EffectiveFrom.Equal(f.now) {
		t.Fatalf("重新開通是同一列、撤回的欄位清空、生效時間重設：%+v, %v", second, err)
	}
	h := f.history(t, admin, testStore)
	actions := []model.AuthorizationAction{}
	for _, e := range h.Entries {
		actions = append(actions, e.Action)
	}
	if !slices.Equal(actions, []model.AuthorizationAction{model.AuthorizationReinstate, model.AuthorizationRevoke, model.AuthorizationGrant}) {
		t.Fatalf("歷史 = %v", actions)
	}
	if h.Entries[2].CapabilitiesBefore != nil || !slices.Equal(h.Entries[0].CapabilitiesBefore, []Capability{model.CapabilityProductsRead, CapabilityProductsWrite}) ||
		h.Entries[1].Source != nil || *h.Entries[0].Source != model.AuthorizationContract || h.Entries[0].ActorDisplayName != "ops@hawkr.example" {
		t.Fatalf("歷史 = %+v", h.Entries)
	}
}

func TestMissingApproverDoesNotRollBackAuthorizationWrites(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	approver := f.delegationAdmin(t, "approver@hawkr.example", true)
	governor := f.delegationAdmin(t, "governor@hawkr.example", true)
	f.grant(t, approver, testStore)
	f.deleteAdmin(t, approver)
	updated, err := f.m.UpdateDelegationAuthorization(ctx, change(governor, testStore, "update", model.CapabilityPostsRead))
	if err != nil || updated.ApprovedByDisplayName != "" {
		t.Fatalf("更新 = %+v, %v", updated, err)
	}
	page, err := f.m.DelegationAuthorizations(ctx, ListDelegationAuthorizationsInput{AdminID: governor})
	if err != nil || page.Total != 1 || page.Authorizations[0].ApprovedByDisplayName != "" {
		t.Fatalf("清單 = %+v, %v", page, err)
	}
	if got := f.count(t, `SELECT count(*) FROM delegation.delegation_authorization_audit_logs WHERE target_store_id = $1`, testStore); got != 2 {
		t.Fatalf("治理歷史 %d 列，預期 2", got)
	}
}

func TestRevokingAnAlreadyRevokedAuthorizationChangesNothing(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	admin := f.delegationAdmin(t, "ops@hawkr.example", true)
	if _, err := f.m.GrantDelegationAuthorization(ctx, change(admin, testStore, "", model.CapabilityProductsRead)); err != nil {
		t.Fatal(err)
	}
	f.now = f.now.Add(time.Minute)
	upd := change(admin, testStore, "", model.CapabilityOrdersRead, model.CapabilityPostsRead)
	updated, err := f.m.UpdateDelegationAuthorization(ctx, upd)
	if err != nil || !sameCapabilitySet(updated.Capabilities, upd.Capabilities) {
		t.Fatalf("調整 = %+v, %v", updated, err)
	}
	h := f.history(t, admin, testStore)
	if h.Total != 2 || !sameCapabilitySet(h.Entries[0].CapabilitiesBefore, []Capability{model.CapabilityProductsRead}) {
		t.Fatalf("歷史 = %+v", h)
	}
	f.now = f.now.Add(time.Minute)
	r1, err := f.m.RevokeDelegationAuthorization(ctx, DelegationAuthorizationRevocation{AdminID: admin, StoreID: testStore, Reason: "合約到期"})
	if err != nil || r1.AlreadyRevoked || r1.RevokedSessions == nil || len(r1.RevokedSessions) != 0 {
		t.Fatalf("撤回 = %+v, %v", r1, err)
	}
	f.now = f.now.Add(time.Minute)
	r2, err := f.m.RevokeDelegationAuthorization(ctx, DelegationAuthorizationRevocation{AdminID: admin, StoreID: testStore, Reason: "另一個理由"})
	if err != nil || !r2.AlreadyRevoked || !r2.Authorization.RevokedAt.Equal(*r1.Authorization.RevokedAt) || *r2.Authorization.RevokeReason != "合約到期" ||
		*r2.Authorization.RevokedByDisplayName != "ops@hawkr.example" {
		t.Fatalf("第二次撤回 = %+v, %v", r2, err)
	}
	if h := f.history(t, admin, testStore); h.Total != 3 {
		t.Fatalf("歷史 %d 列", h.Total)
	}
}

func TestUpdateTellsMissingFromRevoked(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	admin := f.delegationAdmin(t, "ops@hawkr.example", true)
	_, err := f.m.UpdateDelegationAuthorization(ctx, change(admin, testStore, "", model.CapabilityPostsRead))
	wantDenial(t, err, DenialAuthorizationNotFound)
	f.grant(t, admin, testStore)
	past := f.now.Add(-time.Hour)
	in := change(admin, testStore, "", model.CapabilityPostsRead)
	in.EffectiveUntil = &past
	_, err = f.m.UpdateDelegationAuthorization(ctx, in)
	wantDenial(t, err, DenialInvalidCommand)
	if _, err := f.m.RevokeDelegationAuthorization(ctx, DelegationAuthorizationRevocation{AdminID: admin, StoreID: testStore, Reason: "撤回"}); err != nil {
		t.Fatal(err)
	}
	_, err = f.m.UpdateDelegationAuthorization(ctx, change(admin, testStore, "", model.CapabilityPostsRead))
	wantDenial(t, err, DenialAuthorizationRevoked)
}

func TestRevokingTheAuthorizationEndsRunningSessions(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	admin := f.delegationAdmin(t, "ops@hawkr.example", true)
	governor := f.delegationAdmin(t, "governor@hawkr.example", true)
	f.grant(t, admin, testStore)
	live := f.start(t, startInput(admin, testStore, "ik-1"))
	if p, _ := f.m.DelegationAuthorizationOfStore(ctx, governor, testStore); p.ActiveSessions != 1 {
		t.Fatalf("= %+v", p)
	}
	f.now = f.now.Add(90 * time.Second)
	out, err := f.m.RevokeDelegationAuthorization(ctx, DelegationAuthorizationRevocation{AdminID: governor, StoreID: testStore, Reason: "賣家終止合作"})
	if err != nil || len(out.RevokedSessions) != 1 || out.RevokedSessions[0] != live.Session.ID {
		t.Fatalf("= %+v, %v", out, err)
	}
	s, _ := f.resolve(ctx, live, false)
	if s.Status != DelegationRevoked || *s.RevokeReason != "authorization_revoked" || *s.RevokedByAdminID != governor || s.EndedAt == nil {
		t.Fatalf("連帶撤銷 = %+v", s)
	}
	if n := f.count(t, `SELECT count(*) FROM delegation.delegation_authorization_audit_logs
		WHERE target_store_id = $1 AND action = 'REVOKE' AND created_at = $2`, testStore, *s.RevokedAt); n != 1 {
		t.Fatal("撤回的歷史與 session 的 revoked_at 要是同一個時刻")
	}
	if p, _ := f.m.DelegationAuthorizationOfStore(ctx, governor, testStore); p.ActiveSessions != 0 || !p.Exists || p.Authorization.Effective {
		t.Fatalf("= %+v", p)
	}
}

func TestAuthorizationAndItsHistoryCommitTogether(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	admin := f.delegationAdmin(t, "ops@hawkr.example", true)
	for _, ddl := range []string{
		`CREATE FUNCTION delegation.refuse_history() RETURNS trigger LANGUAGE plpgsql AS $$
		 BEGIN RAISE EXCEPTION 'audit insert refused by test'; END $$`,
		`CREATE TRIGGER refuse_history BEFORE INSERT ON delegation.delegation_authorization_audit_logs
		 FOR EACH ROW EXECUTE FUNCTION delegation.refuse_history()`,
	} {
		if _, err := f.db.Pool().Exec(ctx, ddl); err != nil {
			t.Fatal(err)
		}
	}
	_, err := f.m.GrantDelegationAuthorization(ctx, change(admin, testStore, "g1", model.CapabilityPostsRead))
	if err == nil || !strings.Contains(err.Error(), "audit insert refused by test") {
		t.Fatalf("= %v", err)
	}
	if n := f.count(t, `SELECT count(*) FROM delegation.seller_delegation_authorizations`); n != 0 {
		t.Fatal("歷史寫不進去時授權不得留下")
	}
}

func TestGovernanceNeedsAnAdminIdentity(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	_, err := f.m.DelegationAuthorizations(ctx, ListDelegationAuthorizationsInput{AdminID: idfixture.Admin(0), Filter: DelegationAuthorizationFilter{}, Paging: DelegationPaging[ids.DelegationAuthorizationID]{}})
	wantDenial(t, err, DenialAdminRequired)
}

func TestGrantNeedsAStoreThatExists(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	admin := f.delegationAdmin(t, "ops@hawkr.example", true)
	f.storeFn = missingFn
	_, err := f.m.GrantDelegationAuthorization(ctx, change(admin, testStore, "", model.CapabilityPostsRead))
	wantDenial(t, err, DenialStoreNotDelegable)
	f.storeFn = fixedFn(seller.Closed, false)
	_, err = f.m.GrantDelegationAuthorization(ctx, change(admin, testStore, "", model.CapabilityPostsRead))
	wantDenial(t, err, DenialStoreClosed)
	if d, _ := DelegationDenialOf(err); d == nil {
		t.Fatalf("開通授權對已關閉的店家：%v", err)
	}
	wantMessage(t, err, seller.StoreActionUnavailableText(seller.StoreReasonStoreClosed, seller.StoreActionDelegate).String())
	f.storeFn = downFn
	_, err = f.m.GrantDelegationAuthorization(ctx, change(admin, testStore, "", model.CapabilityPostsRead))
	wantSellerError(t, err)
	f.storeFn = liveFn
	past := f.now
	in := change(admin, testStore, "", model.CapabilityPostsRead)
	in.EffectiveUntil = &past
	_, err = f.m.GrantDelegationAuthorization(ctx, in)
	wantDenial(t, err, DenialInvalidCommand)
	_, err = f.m.DelegationAuthorizationHistory(ctx, DelegationAuthorizationHistoryInput{AdminID: admin, StoreID: testStore, Paging: DelegationPaging[ids.DelegationAuditLogID]{}})
	wantDenial(t, err, DenialAuthorizationNotFound)
	if p, err := f.m.DelegationAuthorizationOfStore(ctx, admin, testStore); err != nil || p.Exists {
		t.Fatalf("沒有開通不是錯誤：%+v, %v", p, err)
	}
}

func TestStatusFilterIsATotalPartition(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	admin := f.delegationAdmin(t, "ops@hawkr.example", true)
	f.grant(t, admin, testStore)
	f.grant(t, admin, idfixture.OffsetStore(testStore, 1))
	until := f.now.Add(time.Hour)
	in := change(admin, idfixture.OffsetStore(testStore, 2), "", model.CapabilityPostsRead)
	in.EffectiveUntil = &until
	if _, err := f.m.GrantDelegationAuthorization(ctx, in); err != nil {
		t.Fatal(err)
	}
	if _, err := f.m.RevokeDelegationAuthorization(ctx, DelegationAuthorizationRevocation{AdminID: admin, StoreID: idfixture.OffsetStore(testStore, 1), Reason: "撤回"}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.Pool().Exec(ctx, `INSERT INTO delegation.seller_delegation_authorizations
		(id, target_store_id, source, source_reference, granted_capabilities, effective_from, approved_by_admin_id, approved_at)
		VALUES ($1, $2, 'TICKET', 'TICKET-2026-1', '{POSTS_READ}', $3, $4, $3)`, uuid.NewV7(), idfixture.OffsetStore(testStore, 3), f.now.Add(24*time.Hour), admin); err != nil {
		t.Fatal(err)
	}
	f.now = until
	list := func(s AuthorizationStatusFilter) DelegationAuthorizationPage {
		p, err := f.m.DelegationAuthorizations(ctx, ListDelegationAuthorizationsInput{AdminID: admin, Filter: DelegationAuthorizationFilter{Status: s}, Paging: DelegationPaging[ids.DelegationAuthorizationID]{}})
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	all, effective, ineffective := list(model.AuthorizationAny), list(model.AuthorizationEffective), list(model.AuthorizationIneffective)
	if all.Total != 4 || effective.Total != 1 || ineffective.Total != 3 || effective.Authorizations[0].StoreID != testStore {
		t.Fatalf("全部 %d、有效 %d、無效 %d", all.Total, effective.Total, ineffective.Total)
	}
	for _, a := range all.Authorizations {
		if a.Effective != (a.StoreID == testStore) {
			t.Errorf("店家 %s 的 Effective = %v 與篩選不一致", a.StoreID, a.Effective)
		}
	}
	_, err := f.m.DelegationAuthorizations(ctx, ListDelegationAuthorizationsInput{AdminID: admin, Filter: DelegationAuthorizationFilter{Status: "active"}, Paging: DelegationPaging[ids.DelegationAuthorizationID]{}})
	wantDenial(t, err, DenialInvalidCommand)
	if p, _ := f.m.DelegationAuthorizations(ctx, ListDelegationAuthorizationsInput{AdminID: admin, Filter: DelegationAuthorizationFilter{StoreID: ptr(idfixture.OffsetStore(testStore, 1))}, Paging: DelegationPaging[ids.DelegationAuthorizationID]{}}); p.Total != 1 {
		t.Fatalf("以店家 = %+v", p)
	}
}

func TestDelegationCodeValuesMatchTheChecks(t *testing.T) {
	f := setup(t)
	quoted := regexp.MustCompile(`'([^']+)'`)
	var reasons []string
	for _, o := range model.DelegationReasonOptions() {
		reasons = append(reasons, string(o.Code))
	}
	cases := []struct {
		constraint string
		want       []string
	}{
		{"delegated_operation_sessions_status_check", []string{string(model.DelegationActive), string(DelegationRevoked)}},
		{"delegated_operation_sessions_reason_code_check", reasons},
		{"delegated_operation_sessions_capabilities_check", fromCapabilities(model.Capabilities())},
		{"seller_delegation_authorizations_capabilities_check", fromCapabilities(model.Capabilities())},
		{"admin_operation_audit_logs_capability_check", fromCapabilities(model.Capabilities())},
		{"admin_operation_audit_logs_result_check", []string{string(model.AuditSucceeded), string(model.AuditFailed), string(model.AuditReplayed)}},
		{"admin_operation_audit_logs_origin_check", []string{string(model.AuditInteractive), string(model.AuditScheduled)}},
		{"admin_operation_audit_logs_resource_type_check", []string{string(model.ResourceStorefront), string(ResourceProduct), string(model.ResourcePost), string(model.ResourceOrder), string(model.ResourceMedia)}},
		{"admin_operation_audit_logs_risk_level_check", []string{string(model.RiskLow), string(RiskMedium), string(model.RiskHigh)}},
		{"seller_delegation_authorizations_source_check", []string{string(model.AuthorizationContract), string(model.AuthorizationTicket), string(model.AuthorizationPlatformPolicy)}},
		{"admin_operation_audit_logs_action_check", auditActionStrings()},
		{"delegation_authorization_audit_logs_action_check", []string{string(model.AuthorizationGrant), string(model.AuthorizationReinstate), string(model.AuthorizationUpdate), string(model.AuthorizationRevoke)}},
	}
	for _, c := range cases {
		var def string
		if err := f.db.Pool().QueryRow(context.Background(),
			`SELECT pg_get_constraintdef(oid) FROM pg_constraint WHERE conname = $1`, c.constraint).Scan(&def); err != nil {
			t.Fatalf("%s：%v", c.constraint, err)
		}
		var got []string
		for _, m := range quoted.FindAllStringSubmatch(def, -1) {
			if !slices.Contains(got, m[1]) {
				got = append(got, m[1])
			}
		}
		slices.Sort(got)
		want := slices.Clone(c.want)
		slices.Sort(want)
		if !slices.Equal(got, want) {
			t.Errorf("%s 允許 %v，Go 的值域是 %v", c.constraint, got, want)
		}
	}
}

func auditActionStrings() []string {
	var out []string
	for _, a := range model.AuditActions() {
		out = append(out, string(a))
	}
	return out
}

func sanctionsOf(suspended bool) *seller.Sanctions {
	if !suspended {
		return seller.NoSanctions()
	}
	ground := seller.RiskFraud
	return seller.SanctionedBy(seller.EffectiveRestriction{Kind: seller.RestrictionSuspended, SourceID: ids.New[ids.MeasureID](uuid.NewV7), Basis: "RISK", RiskGround: &ground})
}

func TestIncompleteCapabilitySetsAreRejectedAtGrantUpdateAndStart(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	admin := f.delegationAdmin(t, "ops@hawkr.example", true)
	change := func(caps ...Capability) DelegationAuthorizationChange {
		return DelegationAuthorizationChange{
			AdminID: admin, StoreID: testStore, Source: model.AuthorizationContract, SourceReference: "CT-1",
			Capabilities: caps, OperationReason: "signed",
		}
	}
	label, _ := uitext.Staff().DelegationCapability(string(model.CapabilityProductsRead))
	wantInvalid := func(what string, err error) {
		t.Helper()
		if err == nil || apperr.KindOf(err) != apperr.KindInvalidInput || !strings.Contains(errsentence.Of(err), label.String()) {
			t.Fatalf("%s: err = %v", what, err)
		}
	}
	_, err := f.m.GrantDelegationAuthorization(ctx, change(CapabilityProductsWrite))
	wantInvalid("grant", err)
	f.grant(t, admin, testStore, model.CapabilityProductsRead, CapabilityProductsWrite)
	_, err = f.m.UpdateDelegationAuthorization(ctx, change(CapabilityProductsWrite))
	wantInvalid("update", err)
	_, err = f.m.StartDelegation(ctx, startInput(admin, testStore, "ik-1", CapabilityProductsWrite))
	wantInvalid("start", err)
	if _, err := f.m.StartDelegation(ctx, startInput(admin, testStore, "ik-2", model.CapabilityProductsRead, CapabilityProductsWrite)); err != nil {
		t.Fatal(err)
	}
}

func TestPlatformPolicyCannotGrantRefundsOnAnyWritePath(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	admin := f.delegationAdmin(t, "ops@hawkr.example", true)
	change := func(source model.AuthorizationSource, caps ...Capability) DelegationAuthorizationChange {
		return DelegationAuthorizationChange{
			AdminID: admin, StoreID: testStore, Source: source, SourceReference: "CT-2026-1",
			Capabilities: caps, OperationReason: "signed",
		}
	}
	read, refund := model.CapabilityOrdersRead, CapabilityOrdersRefund
	wantDenied := func(what string, err error) {
		t.Helper()
		if d, ok := model.DelegationDenialOf(err); !ok || d.Denial != model.DenialInvalidCommand {
			t.Fatalf("%s: err = %v", what, err)
		}
	}
	stored := func(source model.AuthorizationSource, caps ...Capability) {
		t.Helper()
		var gotSource string
		var gotCaps []string
		if err := f.db.Pool().QueryRow(ctx, `SELECT source, granted_capabilities FROM delegation.seller_delegation_authorizations
			WHERE target_store_id = $1`, testStore).Scan(&gotSource, &gotCaps); err != nil {
			t.Fatal(err)
		}
		if gotSource != string(source) || !slices.Equal(gotCaps, model.FromCapabilities(caps)) {
			t.Fatalf("stored grant = %s %v, want %s %v", gotSource, gotCaps, source, caps)
		}
	}

	_, err := f.m.GrantDelegationAuthorization(ctx, change(model.AuthorizationPlatformPolicy, read, refund))
	wantDenied("grant", err)
	if _, err := f.m.GrantDelegationAuthorization(ctx, change(model.AuthorizationPlatformPolicy, read)); err != nil {
		t.Fatal(err)
	}
	_, err = f.m.UpdateDelegationAuthorization(ctx, change(model.AuthorizationPlatformPolicy, read, refund))
	wantDenied("add the capability", err)
	stored(model.AuthorizationPlatformPolicy, read)
	for _, source := range []model.AuthorizationSource{model.AuthorizationContract, model.AuthorizationTicket} {
		if _, err := f.m.UpdateDelegationAuthorization(ctx, change(source, read, refund)); err != nil {
			t.Fatal(err)
		}
		stored(source, read, refund)
	}
	_, err = f.m.UpdateDelegationAuthorization(ctx, change(model.AuthorizationPlatformPolicy, read, refund))
	wantDenied("change the source", err)
	stored(model.AuthorizationTicket, read, refund)

	if _, err := f.m.RevokeDelegationAuthorization(ctx, DelegationAuthorizationRevocation{AdminID: admin, StoreID: testStore, Reason: "合約終止"}); err != nil {
		t.Fatal(err)
	}
	_, err = f.m.GrantDelegationAuthorization(ctx, change(model.AuthorizationPlatformPolicy, read, refund))
	wantDenied("reinstate", err)
}

func TestAuthorizationDowngradeDeniesTheRemovedCapabilityOnAnActiveSession(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	admin := f.delegationAdmin(t, "ops@hawkr.example", true)
	f.grant(t, admin, testStore, model.CapabilityProductsRead, CapabilityProductsWrite)
	live := f.start(t, startInput(admin, testStore, "ik-d92"))

	resolve := func() DelegationSession {
		t.Helper()
		s, err := f.resolve(ctx, live, false)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	if s := resolve(); !sameCapabilitySet(s.Capabilities, []Capability{model.CapabilityProductsRead, CapabilityProductsWrite}) {
		t.Fatalf("降級前的有效能力 = %v", s.Capabilities)
	}
	caller := func(c Capability) DelegatedCaller {
		return DelegatedCaller{Session: resolve(), Method: DelegatedMethod{Capability: c, Action: AuditProductUpdate, Resource: ResourceProduct}}
	}
	if err := f.m.AuthorizeDelegated(ctx, caller(CapabilityProductsWrite)); err != nil {
		t.Fatal(err)
	}

	if _, err := f.m.UpdateDelegationAuthorization(ctx, change(admin, testStore, "", model.CapabilityProductsRead)); err != nil {
		t.Fatal(err)
	}
	s := resolve()
	if s.Status != DelegationActive || !sameCapabilitySet(s.Capabilities, []Capability{model.CapabilityProductsRead}) {
		t.Fatalf("降級後 = %v %v", s.Status, s.Capabilities)
	}
	wantDenial(t, f.m.AuthorizeDelegated(ctx, caller(CapabilityProductsWrite)), DenialCapabilityDenied)
	if err := f.m.AuthorizeDelegated(ctx, caller(model.CapabilityProductsRead)); err != nil {
		t.Fatal(err)
	}

	if _, err := f.m.UpdateDelegationAuthorization(ctx, change(admin, testStore, "", model.CapabilityProductsRead, CapabilityProductsWrite, model.CapabilityPostsRead)); err != nil {
		t.Fatal(err)
	}
	if s := resolve(); !sameCapabilitySet(s.Capabilities, []Capability{model.CapabilityProductsRead, CapabilityProductsWrite}) {
		t.Fatalf("調高授權不能讓進行中的工作階段多出能力：%v", s.Capabilities)
	}
}
