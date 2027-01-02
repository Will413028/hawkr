//go:build integration

package identity_test

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	. "github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"

	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/adminperm"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/migrate"
	"github.com/Will413028/hawkr/backend/internal/platform/reveal"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

var pg *testdb.Server

func TestMain(m *testing.M) { testdb.Main(m, &pg) }

func token(issuer, sub string) string {
	b, _ := json.Marshal(map[string]string{"iss": issuer, "sub": sub})
	return "e30." + base64.RawURLEncoding.EncodeToString(b) + ".sig"
}

type fakeAdmin struct {
	issuer string
	users  map[string]AdminIdentity
}

func (a *fakeAdmin) Issuer() string { return a.issuer }

func (a *fakeAdmin) Verify(_ context.Context, tok string) (AdminIdentity, error) {
	var claims struct{ Iss, Sub string }
	parts := strings.Split(tok, ".")
	if len(parts) != 3 {
		return AdminIdentity{}, ErrInvalidToken
	}
	raw, _ := base64.RawURLEncoding.DecodeString(parts[1])
	if json.Unmarshal(raw, &claims) != nil || claims.Iss != a.issuer || claims.Sub == "bad" {
		return AdminIdentity{}, ErrInvalidToken
	}
	u, ok := a.users[claims.Sub]
	if !ok {
		return AdminIdentity{}, ErrInvalidToken
	}
	u.Subject = claims.Sub
	return u, nil
}

const adminIssuer = "https://team.cloudflareaccess.test"

type fixture struct {
	m          *Module
	deps       Deps
	db         *db.DB
	now        time.Time
	emails     map[string]string
	admins     *fakeAdmin
	deleted    []AccountDeleted
	suspended  []AccountSuspended
	erasableMu sync.Mutex
	erasable   []AccountErasable
	createdMu  sync.Mutex
	sessionSeq atomic.Int64
	created    []AccountCreated
}

func setup(t *testing.T) *fixture {
	t.Helper()
	d := pg.NewDB(t, testdb.Jobs(), testdb.Migrations(migrate.Module{Name: "identity", Dir: Migrations()}, migrate.Module{Name: adminaudit.Schema, Dir: adminaudit.Migrations()}, migrate.Module{Name: preservation.Schema, Dir: preservation.Migrations()}))
	f := &fixture{
		db:     d,
		now:    time.Date(2026, 9, 27, 12, 0, 0, 0, time.UTC),
		emails: map[string]string{},
		admins: &fakeAdmin{issuer: adminIssuer, users: map[string]AdminIdentity{}},
	}
	bus := events.NewBus()
	jc, err := jobs.NewInsertOnly(d, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	events.Subscribe(bus, func(_ context.Context, e AccountErasable) error {
		f.erasableMu.Lock()
		defer f.erasableMu.Unlock()
		f.erasable = append(f.erasable, e)
		return nil
	})
	events.Subscribe(bus, func(ctx context.Context, e AccountSuspended) error {
		if _, ok := db.TxFrom(ctx); !ok {
			return errors.New("事件不在 transaction 內")
		}
		f.suspended = append(f.suspended, e)
		return nil
	})
	events.Subscribe(bus, func(_ context.Context, e AccountDeleted) error {
		f.deleted = append(f.deleted, e)
		return nil
	})
	events.Subscribe(bus, func(_ context.Context, e AccountCreated) error {
		f.createdMu.Lock()
		defer f.createdMu.Unlock()
		f.created = append(f.created, e)
		return nil
	})
	f.deps = Deps{
		NewID:        uuid.NewV7,
		Preservation: preservation.New(preservation.Deps{DB: d, Now: func() time.Time { return f.now }}),
		DB:           d,
		Events:       bus,
		Jobs:         jc,
		Providers: Providers{
			Admin: VerifierOf(f.admins),
		},
		Now:    func() time.Time { return f.now },
		Logger: slog.New(slog.DiscardHandler),
	}
	f.m = New(f.deps)
	return f
}

func wantKind(t *testing.T, err error, want apperr.Kind) {
	t.Helper()
	if got := apperr.KindOf(err); got != want || err == nil {
		t.Fatalf("err = %v（分類 %v），預期分類 %v", err, got, want)
	}
}

func wantReason(t *testing.T, err error, want apperr.Reason) {
	t.Helper()
	var ae *apperr.Error
	if !errors.As(err, &ae) || ae.Reason != want {
		t.Fatalf("err = %v，預期原因 %s", err, want)
	}
}

func (f *fixture) account(t *testing.T, user string) ids.AccountID {
	t.Helper()
	var email *string
	if e := f.emails[user]; e != "" {
		email = &e
	}
	var id ids.AccountID
	if err := f.db.Pool().QueryRow(context.Background(),
		`INSERT INTO identity.accounts (id, email, created_at, updated_at) VALUES ($3, $1, $2, $2) RETURNING id`, email, f.now, uuid.NewV7()).Scan(&id); err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.Pool().Exec(context.Background(),
		`INSERT INTO identity.account_identities (provider, subject, account_id, created_at, updated_at) VALUES ('GOOGLE', $1, $2, $3, $3)`,
		user, id, f.now); err != nil {
		t.Fatal(err)
	}
	return id
}

func (f *fixture) sessionToken(t *testing.T, accountID ids.AccountID) string {
	t.Helper()
	tok := fmt.Sprintf("%043d", f.sessionSeq.Add(1))
	hash := sha256.Sum256([]byte(tok))
	if _, err := f.db.Pool().Exec(context.Background(),
		`INSERT INTO identity.sessions (token_hash, account_id, client, created_at, last_used_at, absolute_expires_at, auth_time)
		 VALUES ($1, $2, 'APP', $3, $3, $3::timestamptz + interval '90 days', $3)`, hash[:], accountID, f.now); err != nil {
		t.Fatal(err)
	}
	return tok
}

func (f *fixture) authenticate(t *testing.T, user string) (Authenticated, error) {
	t.Helper()
	var id ids.AccountID
	err := f.db.Pool().QueryRow(context.Background(), `SELECT account_id FROM identity.account_identities WHERE provider = 'GOOGLE' AND subject = $1`, user).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		id = f.account(t, user)
	} else if err != nil {
		t.Fatal(err)
	}
	return f.m.Authenticate(context.Background(), f.sessionToken(t, id))
}

func (f *fixture) count(t *testing.T, query string, args ...any) int {
	t.Helper()
	var n int
	if err := f.db.Pool().QueryRow(context.Background(), query, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func (f *fixture) jobKinds(t *testing.T) []string {
	t.Helper()
	rows, err := f.db.Pool().Query(context.Background(), `SELECT kind FROM river.river_job ORDER BY id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var k string
		if err := rows.Scan(&k); err != nil {
			t.Fatal(err)
		}
		out = append(out, k)
	}
	return out
}

func TestAuthenticationErrors(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	for name, tok := range map[string]string{
		"沒有 token":      "",
		"不是 session":    "opaque",
		"長度對但不存在":       strings.Repeat("A", 43),
		"JWT 形式的 token": token("https://customers.example.test", "user_1"),
		"後台的無效 token":   token(adminIssuer, "bad"),
	} {
		_, err := f.m.Authenticate(ctx, tok)
		if apperr.KindOf(err) != apperr.KindUnauthenticated {
			t.Errorf("%s：err = %v，預期 unauthenticated", name, err)
		}
	}
	if n := f.count(t, `SELECT count(*) FROM identity.accounts`); n != 0 {
		t.Fatalf("失敗時建了 %d 個帳號", n)
	}
}

func TestSuspendedAccountStillAuthenticatesAndCarriesTheSuspensionTime(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	id := f.account(t, "user_1")
	if a, err := f.authenticate(t, "user_1"); err != nil || a.SuspendedAt != nil {
		t.Fatalf("未停權的帳號 = %+v, %v", a, err)
	}
	in := SuspendInput{MeasureID: ids.New[ids.MeasureID](uuid.New), AccountID: id, At: f.now}
	for range 2 {
		if err := f.m.SuspendAccount(ctx, in); err != nil {
			t.Fatal(err)
		}
	}
	other := f.account(t, "user_2")
	if _, ok, err := f.m.CurrentSuspension(ctx, other); err != nil || ok {
		t.Fatalf("別的帳號的 CurrentSuspension = %v, %v，預期沒有停權", ok, err)
	}
	a, err := f.authenticate(t, "user_1")
	if err != nil || a.Principal.AccountID != id || a.Principal.Kind != PrincipalAccount || a.SuspendedAt == nil || !a.SuspendedAt.Equal(f.now) {
		t.Fatalf("停權的帳號 = %+v, %v，預期認證成功並帶停權時間 %v", a, err, f.now)
	}
	if kinds := f.jobKinds(t); len(kinds) != 0 {
		t.Fatalf("停權排了 job：%v，停權不排任何 job", kinds)
	}
	if err := f.m.UnsuspendAccount(ctx, id, in.MeasureID, f.now); err != nil {
		t.Fatalf("UnsuspendAccount = %v", err)
	}
	if a, err := f.authenticate(t, "user_1"); err != nil || a.SuspendedAt != nil {
		t.Fatalf("解除後 = %+v, %v，預期停權時間清除", a, err)
	}
}

func TestDeletionLeavesATombstoneAndKeepsTheLoginIdentity(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	f.emails["user_1"] = "alice@example.com"
	id := f.account(t, "user_1")
	for range 2 {
		if err := f.m.DeleteAccount(ctx, id); err != nil {
			t.Fatal(err)
		}
	}
	if len(f.deleted) != 1 || f.deleted[0].AccountID != id {
		t.Fatalf("AccountDeleted = %+v", f.deleted)
	}
	acc, err := f.m.Account(ctx, id)
	if err != nil || !acc.Deleted || acc.Email != "" || len(acc.Roles) != 0 {
		t.Fatalf("墓碑 = %+v, %v", acc, err)
	}
	_, err = f.authenticate(t, "user_1")
	wantKind(t, err, apperr.KindUnauthenticated)
	if n := f.count(t, `SELECT count(*) FROM identity.accounts`); n != 1 {
		t.Fatalf("帳號數 = %d", n)
	}
	if n := f.count(t, `SELECT count(*) FROM identity.account_identities WHERE provider = 'GOOGLE' AND subject = 'user_1' AND account_id = $1`, id); n != 1 {
		t.Fatalf("登入身分的墓碑 = %d 列", n)
	}
	if kinds := f.jobKinds(t); len(kinds) != 1 || kinds[0] != "identity.release_erasure" {
		t.Fatalf("刪除要只排一個放行清除 job：%v", kinds)
	}
	wantKind(t, f.m.DeleteAccount(ctx, idfixture.Account(999)), apperr.KindNotFound)
}

func TestRemoveRole(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	id := f.account(t, "user_1")

	for range 2 {
		if err := f.m.GrantRole(ctx, GrantRoleInput{AccountID: id, Role: RoleSeller}); err != nil {
			t.Fatal(err)
		}
	}
	a, _ := f.m.Account(ctx, id)
	if !slices.Equal(a.Roles, []Role{RoleSeller}) {
		t.Fatalf("角色 = %v", a.Roles)
	}
	if got, err := f.authenticate(t, "user_1"); err != nil || !slices.Equal(got.Principal.Roles, []Role{RoleSeller}) {
		t.Fatalf("認證的角色 = %+v, %v", got, err)
	}
	for range 2 {
		if err := f.m.RemoveRole(ctx, RemoveRoleInput{AccountID: id, Role: RoleSeller}); err != nil {
			t.Fatal(err)
		}
	}
	if got, err := f.authenticate(t, "user_1"); err != nil || len(got.Principal.Roles) != 0 {
		t.Fatalf("認證的角色 = %+v, %v", got, err)
	}
	if a, _ := f.m.Account(ctx, id); a.Deleted || len(a.Roles) != 0 || len(f.deleted) != 0 {
		t.Fatalf("帳號 = %+v，AccountDeleted %d 次", a, len(f.deleted))
	}
	wantKind(t, f.m.GrantRole(ctx, GrantRoleInput{AccountID: id, Role: "BUYER"}), apperr.KindInvalidInput)
	wantKind(t, f.m.RemoveRole(ctx, RemoveRoleInput{AccountID: id, Role: "BUYER"}), apperr.KindInvalidInput)
	if err := f.m.DeleteAccount(ctx, id); err != nil {
		t.Fatal(err)
	}
	if err := f.m.RemoveRole(ctx, RemoveRoleInput{AccountID: id, Role: RoleSeller}); err != nil {
		t.Fatal(err)
	}
	if len(f.deleted) != 1 {
		t.Fatalf("AccountDeleted 發了 %d 次", len(f.deleted))
	}
	wantKind(t, f.m.RemoveRole(ctx, RemoveRoleInput{AccountID: idfixture.Account(999), Role: RoleSeller}), apperr.KindNotFound)
	wantKind(t, f.m.GrantRole(ctx, GrantRoleInput{AccountID: id, Role: RoleSeller}), apperr.KindNotFound)
}

func TestAdminsAreCreatedForAccessSubjects(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	f.admins.users["user_ops"] = AdminIdentity{Email: "ops@gmail.com"}
	a, err := f.m.Authenticate(ctx, token(adminIssuer, "user_ops"))
	if err != nil || a.Principal.Kind != PrincipalAdmin || len(f.created) != 0 {
		t.Fatalf("= %+v, %v", a, err)
	}
	got, err := f.m.Admin(ctx, a.Principal.AdminID)
	want := Admin{ID: a.Principal.AdminID, Email: "ops@gmail.com"}
	if err != nil || got != want {
		t.Fatalf("管理員 = %+v, %v", got, err)
	}
	if again, err := f.m.Authenticate(ctx, token(adminIssuer, "user_ops")); err != nil || again.Principal.AdminID != a.Principal.AdminID {
		t.Fatalf("第二次 = %+v, %v", again, err)
	}
	if n := f.count(t, `SELECT count(*) FROM identity.admins`); n != 1 {
		t.Fatalf("管理員數 = %d", n)
	}
	f.account(t, "user_ops")
	if got, err := f.authenticate(t, "user_ops"); err != nil || got.Principal.Kind != PrincipalAccount {
		t.Fatalf("顧客的 token = %+v, %v", got, err)
	}
	_, err = f.m.Admin(ctx, idfixture.Admin(999))
	wantKind(t, err, apperr.KindNotFound)
}

func TestCodeValueChecksMatchTheGoTypes(t *testing.T) {
	t.Parallel()
	f := setup(t)
	quoted := regexp.MustCompile(`'([^']+)'`)
	cases := []struct {
		constraint string
		want       []string
	}{
		{"account_roles_role_check", []string{string(RoleSeller)}},
		{"account_identities_provider_check", providerValues()},
		{"login_flows_provider_check", providerValues()},
		{"sessions_client_check", clientValues()},
		{"admin_roles_role_check", adminRoleValues()},
		{"admin_role_events_role_check", adminRoleValues()},
		{"admin_role_events_action_check", []string{string(AdminRoleActionGrant), string(AdminRoleActionRevoke)}},
		{"admin_role_events_source_check", []string{string(AdminRoleSourceCLI)}},
		{"accounts_preferred_locale_check", localeValues()},
	}
	if len(cases[0].want) != len(Roles()) {
		t.Fatal("Roles() 與測試的值域不一致")
	}
	for _, c := range cases {
		var def string
		if err := f.db.Pool().QueryRow(context.Background(),
			`SELECT pg_get_constraintdef(oid) FROM pg_constraint WHERE conname = $1`, c.constraint).Scan(&def); err != nil {
			t.Fatalf("%s：%v", c.constraint, err)
		}
		var got []string
		for _, m := range quoted.FindAllStringSubmatch(def, -1) {
			got = append(got, m[1])
		}
		slices.Sort(got)
		slices.Sort(c.want)
		if !slices.Equal(got, c.want) {
			t.Errorf("%s 允許 %v，Go 的值域是 %v（%s）", c.constraint, got, c.want, strings.TrimSpace(def))
		}
	}
}

func localeValues() []string {
	var out []string
	for _, l := range PreferredLocales() {
		out = append(out, string(l))
	}
	return out
}

func providerValues() []string {
	var out []string
	for _, p := range LoginProviders() {
		out = append(out, string(p))
	}
	return out
}

func clientValues() []string {
	var out []string
	for _, c := range ClientKinds() {
		out = append(out, string(c))
	}
	return out
}

func adminRoleValues() []string {
	var out []string
	for _, r := range adminperm.Roles() {
		out = append(out, string(r))
	}
	return out
}

func TestListAdminsPagesNewestFirst(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	var idList []ids.AdminID
	for i := range 3 {
		var id ids.AdminID
		if err := f.db.Conn(ctx).QueryRow(ctx, `INSERT INTO identity.admins (id, access_subject, email, created_at, updated_at) VALUES (uuidv7(), $1, $2, $3, $3) RETURNING id`,
			"admin_"+strconv.Itoa(i), "admin"+strconv.Itoa(i)+"@example.test", f.now.Add(time.Duration(i)*time.Minute)).Scan(&id); err != nil {
			t.Fatal(err)
		}
		idList = append(idList, id)
	}
	first, err := f.m.ListAdmins(ctx, ListAdminsInput{Size: 2})
	if err != nil || len(first.Admins) != 2 || first.Admins[0].ID != idList[2] || first.Admins[1].ID != idList[1] || first.Next == nil {
		t.Fatalf("first page = %+v, %v", first, err)
	}
	last, err := f.m.ListAdmins(ctx, ListAdminsInput{After: first.Next, Size: 2})
	if err != nil || len(last.Admins) != 1 || last.Admins[0].ID != idList[0] || last.Admins[0].Email != "admin0@example.test" || last.Next != nil {
		t.Fatalf("last page = %+v, %v", last, err)
	}
	if _, err := f.m.ListAdmins(ctx, ListAdminsInput{Size: -1}); err == nil {
		t.Fatal("negative page size was accepted")
	}
}

func TestListAccounts(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	var idList []ids.AccountID
	for i, email := range []string{"a_1@example.com", "b@example.com", "c@example.com"} {
		user := "user_" + strconv.Itoa(i)
		f.emails[user] = email
		idList = append(idList, f.account(t, user))
		f.now = f.now.Add(time.Minute)
	}
	if err := f.m.GrantRole(ctx, GrantRoleInput{AccountID: idList[1], Role: RoleSeller}); err != nil {
		t.Fatal(err)
	}
	if err := f.m.DeleteAccount(ctx, idList[2]); err != nil {
		t.Fatal(err)
	}

	page, err := f.m.ListAccounts(ctx, ListAccountsInput{Filter: AccountFilter{}, After: nil, Size: 1})
	if err != nil || len(page.Accounts) != 1 || page.Accounts[0].ID != idList[1] || page.Next == nil || page.Total != 2 {
		t.Fatalf("第一頁 = %+v, %v（刪除的帳號不列，新到舊）", page, err)
	}
	page, err = f.m.ListAccounts(ctx, ListAccountsInput{Filter: AccountFilter{}, After: page.Next, Size: 1})
	if err != nil || len(page.Accounts) != 1 || page.Accounts[0].ID != idList[0] || page.Next != nil {
		t.Fatalf("第二頁 = %+v, %v", page, err)
	}
	page, err = f.m.ListAccounts(ctx, ListAccountsInput{Filter: AccountFilter{Role: RoleSeller}, After: nil, Size: 0})
	if err != nil || len(page.Accounts) != 1 || page.Accounts[0].ID != idList[1] || page.Total != 1 ||
		!slices.Equal(page.Accounts[0].Roles, []Role{RoleSeller}) {
		t.Fatalf("賣家 = %+v, %v", page, err)
	}
	for _, partial := range []string{"a_1", "b@example.com", "example.com", "0"} {
		page, err = f.m.ListAccounts(ctx, ListAccountsInput{Filter: AccountFilter{Query: partial}, After: nil, Size: 0})
		if err != nil || len(page.Accounts) != 0 || page.Total != 0 || page.Next != nil {
			t.Fatalf("query 只比對帳號 ID，%q 卻得到 %+v, %v", partial, page, err)
		}
	}
	_, err = f.m.ListAccounts(ctx, ListAccountsInput{Filter: AccountFilter{}, After: nil, Size: -1})
	wantKind(t, err, apperr.KindInvalidInput)
}

func TestListAccountsByExactEmail(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	var idList []ids.AccountID
	for i, email := range []string{"Shop@Example.com", "myshop@example.com", "x_y@example.com", "xzy@example.com"} {
		user := "user_" + strconv.Itoa(i)
		f.emails[user] = email
		idList = append(idList, f.account(t, user))
		f.now = f.now.Add(time.Minute)
	}
	list := func(email string) AccountPage {
		t.Helper()
		page, err := f.m.ListAccounts(ctx, ListAccountsInput{Filter: AccountFilter{Email: email}, After: nil, Size: 0})
		if err != nil {
			t.Fatal(err)
		}
		return page
	}
	if page := list("  shop@EXAMPLE.com "); len(page.Accounts) != 1 || page.Accounts[0].ID != idList[0] || page.Total != 1 {
		t.Fatalf("完全相符 = %+v", page)
	}
	if page := list("x_y@example.com"); len(page.Accounts) != 1 || page.Accounts[0].ID != idList[2] || page.Total != 1 {
		t.Fatalf("含底線 = %+v", page)
	}
	for _, partial := range []string{"shop@example", "hop@example.com", "example.com", "nobody@example.com"} {
		if page := list(partial); len(page.Accounts) != 0 || page.Total != 0 {
			t.Fatalf("%q 不是完全相符，卻命中 %+v", partial, page)
		}
	}
	if page := list(""); page.Total != 4 {
		t.Fatalf("空 email 應列出全部 = %+v", page)
	}
	page, err := f.m.ListAccounts(ctx, ListAccountsInput{Filter: AccountFilter{Email: "shop@example.com", Role: RoleSeller}, After: nil, Size: 0})
	if err != nil || len(page.Accounts) != 0 {
		t.Fatalf("沒有賣家角色的帳號不該命中 = %+v, %v", page, err)
	}
}

func TestListAccountsByID(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	f.emails["user_1"] = "x@example.com"
	id := f.account(t, "user_1")
	q := id.String()
	page, err := f.m.ListAccounts(ctx, ListAccountsInput{Filter: AccountFilter{Query: " " + q + " "}, After: nil, Size: 0})
	if err != nil || len(page.Accounts) != 1 || page.Accounts[0].ID != id || page.Total != 1 {
		t.Fatalf("搜尋 ID = %+v, %v", page, err)
	}
	page, err = f.m.ListAccounts(ctx, ListAccountsInput{Filter: AccountFilter{Query: q + "9"}, After: nil, Size: 0})
	if err != nil || len(page.Accounts) != 0 || page.Total != 0 {
		t.Fatalf("ID 只比對完全相符 = %+v, %v", page, err)
	}
}

func TestListAccountsOfABuyerOwnerIncludesADeletedAccount(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	f.emails["user_1"] = "x@example.com"
	f.emails["user_2"] = "y@example.com"
	gone, other := f.account(t, "user_1"), f.account(t, "user_2")
	if err := f.m.DeleteAccount(ctx, gone); err != nil {
		t.Fatal(err)
	}
	for _, owner := range []ids.AccountID{gone, other} {
		page, err := f.m.ListAccounts(ctx, ListAccountsInput{Filter: AccountFilter{Owner: owner}})
		if err != nil || len(page.Accounts) != 1 || page.Accounts[0].ID != owner || page.Total != 1 {
			t.Fatalf("owner %s = %+v, %v", owner, page, err)
		}
	}
	page, err := f.m.ListAccounts(ctx, ListAccountsInput{Filter: AccountFilter{Owner: gone, Query: other.String()}})
	if err != nil || len(page.Accounts) != 0 || page.Total != 0 {
		t.Fatalf("owner and query must both match = %+v, %v", page, err)
	}
}

func TestAdminRevealEmailWritesOneRecordWithoutTheEmailOrReturnsNothing(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	f.emails["user_1"] = "owner@example.com"
	id := f.account(t, "user_1")
	audit := adminaudit.New(f.db, time.Now)
	actor := adminaudit.Actor{AdminID: idfixture.Admin(9), Action: "reveal"}
	grounds := reveal.ContactGrounds{Reason: reveal.ContactReasonUserSupport, CaseReference: "HK-2026-1"}
	records := func() []adminaudit.Record {
		t.Helper()
		got, err := audit.List(ctx, adminaudit.Filter{TargetType: "account"})
		if err != nil {
			t.Fatal(err)
		}
		return got
	}

	email, err := f.m.AdminRevealEmail(ctx, actor, id, reveal.ContactGrounds{})
	wantKind(t, err, apperr.KindInvalidInput)
	if email != "" || len(records()) != 0 {
		t.Fatalf("沒有理由卻得到 %q，紀錄 %v", email, records())
	}

	email, err = f.m.AdminRevealEmail(ctx, actor, id, grounds)
	if err != nil || email != "owner@example.com" {
		t.Fatalf("reveal = %q, %v", email, err)
	}
	got := records()
	if len(got) != 1 || got[0].TargetID != id.String() || got[0].AdminID != idfixture.Admin(9) {
		t.Fatalf("records = %+v", got)
	}
	if detail := string(got[0].Detail); !strings.Contains(detail, "USER_SUPPORT") || !strings.Contains(detail, "HK-2026-1") || strings.Contains(detail, "owner") {
		t.Fatalf("detail = %s", detail)
	}

	email, err = f.m.AdminRevealEmail(ctx, adminaudit.Actor{Action: "reveal"}, id, grounds)
	if err == nil || email != "" {
		t.Fatalf("稽核寫不進去卻回了 %q, %v", email, err)
	}

	if err := f.m.DeleteAccount(ctx, id); err != nil {
		t.Fatal(err)
	}
	_, err = f.m.AdminRevealEmail(ctx, actor, id, grounds)
	wantKind(t, err, apperr.KindNotFound)
	if len(records()) != 1 {
		t.Fatalf("records = %+v", records())
	}
}

func TestDevAuth(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	dev, err := NewDevAuth(nil)
	if err != nil {
		t.Fatal(err)
	}
	f.deps.Providers.Admin = dev.Admins()
	f.m = New(f.deps)

	id, buyer, err := f.m.DevNewSession(ctx)
	if err != nil {
		t.Fatal(err)
	}
	a, err := f.m.Authenticate(ctx, buyer)
	if err != nil || a.Principal.Kind != PrincipalAccount || a.Principal.AccountID != id {
		t.Fatalf("dev 的帳號 = %+v, %v", a, err)
	}
	if again, err := f.m.DevSession(ctx, id); err != nil || again == buyer {
		t.Fatalf("同一個 dev 帳號再建一個 session 要是新的 token：%v", err)
	}
	if n := f.count(t, `SELECT count(*) FROM identity.accounts`); n != 1 {
		t.Fatalf("帳號數 = %d", n)
	}
	if n := f.count(t, `SELECT count(*) FROM identity.account_identities`); n != 0 {
		t.Fatalf("dev 帳號不該有登入身分：%d 列", n)
	}
	_, err = f.m.DevSession(ctx, idfixture.OffsetAccount(id, 1000))
	wantKind(t, err, apperr.KindNotFound)
	admin, _ := dev.AdminToken("dev_ops")
	if adm, err := f.m.Authenticate(ctx, admin); err != nil || adm.Principal.Kind != PrincipalAdmin {
		t.Fatalf("dev 的管理員 = %+v, %v", adm, err)
	}
	if err := f.m.DeleteAccount(ctx, a.Principal.AccountID); err != nil {
		t.Fatal(err)
	}
	_, err = f.m.DevSession(ctx, id)
	wantKind(t, err, apperr.KindUnauthenticated)
	if n := f.count(t, `SELECT count(*) FROM identity.accounts`); n != 1 {
		t.Fatalf("已刪除的 dev 使用者又建了帳號：帳號數 = %d", n)
	}
}

func TestDeletionPendingRefusesGrantRole(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	id := f.account(t, "user_1")
	if a, _ := f.m.Account(ctx, id); a.Lifecycle != LifecycleActive {
		t.Fatalf("lifecycle = %s", a.Lifecycle)
	}
	for range 2 {
		if err := f.m.BeginDeletion(ctx, id); err != nil {
			t.Fatal(err)
		}
	}
	if a, _ := f.m.Account(ctx, id); a.Lifecycle != LifecyclePendingDeletion || a.Deleted {
		t.Fatalf("account = %+v", a)
	}
	wantKind(t, f.m.GrantRole(ctx, GrantRoleInput{AccountID: id, Role: RoleSeller}), apperr.KindFailedPrecondition)
	if a, _ := f.m.Account(ctx, id); len(a.Roles) != 0 {
		t.Fatalf("roles = %v", a.Roles)
	}
	if _, err := f.authenticate(t, "user_1"); err != nil {
		t.Fatalf("pending account must still authenticate: %v", err)
	}
	if err := f.m.DeleteAccount(ctx, id); err != nil {
		t.Fatal(err)
	}
	if a, _ := f.m.Account(ctx, id); a.Lifecycle != LifecycleDeleted || !a.Deleted {
		t.Fatalf("account = %+v", a)
	}
	if n := f.count(t, `SELECT count(*) FROM identity.accounts WHERE deletion_pending_at IS NOT NULL`); n != 0 {
		t.Fatalf("pending left on a tombstone: %d", n)
	}
	wantKind(t, f.m.BeginDeletion(ctx, id), apperr.KindNotFound)
	if _, err := f.db.Pool().Exec(ctx, `UPDATE identity.accounts SET deletion_pending_at = now() WHERE id = $1`, id); err == nil {
		t.Fatal("DB accepted a pending tombstone")
	}
}
