//go:build integration

package notification

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/httpapi/httpapitest"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"

	"connectrpc.com/connect"
	"google.golang.org/genproto/googleapis/rpc/errdetails"

	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/notification/v1/notificationv1connect"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

var pg *testdb.Server

func TestMain(m *testing.M) { testdb.Main(m, &pg) }

type fakeStores struct{ stores map[ids.AccountID]ids.StoreID }

func (f fakeStores) ActingStore(_ context.Context, accountID ids.AccountID, c seller.Capability) (seller.Store, error) {
	if c != seller.CapNotification {
		return seller.Store{}, errors.New("通知只該要求 CapNotification")
	}
	id, ok := f.stores[accountID]
	if !ok {
		return seller.Store{}, apperr.DeveloperOnly(apperr.KindNotFound, "no store")
	}
	return seller.Store{StoreID: id}, nil
}

func (fakeStores) CurrentStore(context.Context, ids.AccountID) (seller.Store, error) {
	return seller.Store{}, errors.New("this package resolves the acting store, not the current one")
}

var (
	epoch      = time.Date(2026, 11, 24, 0, 0, 0, 0, time.UTC)
	suspendID  = "0190a000-0000-7000-8000-000000000001"
	paramsSusp = `{"account_id":"00000000-0000-7000-800a-000000000007","measure_id":"` + suspendID + `","kind":"ACCOUNT_SUSPENSION","category":"SPAM","occurred_at":"2026-11-23T04:30:00Z"}`
	paramsLift = `{"account_id":"00000000-0000-7000-800a-000000000007","measure_id":"` + suspendID + `","kind":"ACCOUNT_SUSPENSION","cause":"REVOKED","occurred_at":"2026-11-23T04:30:00Z"}`
)

type stack struct {
	db     *db.DB
	client notificationv1connect.NotificationAppServiceClient
	now    time.Time
}

func setup(t *testing.T) *stack {
	t.Helper()
	d := pg.NewDB(t, httpapitest.Migrations()...)
	s := &stack{db: d, now: epoch}
	log := slog.New(slog.DiscardHandler)
	s.exec(t, `INSERT INTO identity.accounts (id) SELECT ('00000000-0000-7000-800a-' || lpad(to_hex(g), 12, '0'))::uuid FROM generate_series(1, 100) g`)
	m := httpapitest.New(t, d, events.NewBus(), httpapitest.Options{Now: func() time.Time { return s.now }, Logger: log}).Notification
	images, err := rpc.NewImages("https://media.example.com")
	if err != nil {
		t.Fatal(err)
	}
	app, err := NewApp(m, rpc.NewCaller(nil, fakeStores{stores: map[ids.AccountID]ids.StoreID{idfixture.Account(9): idfixture.Store(90), idfixture.Account(10): idfixture.Store(100)}}), images, log)
	if err != nil {
		t.Fatal(err)
	}
	path, h := notificationv1connect.NewNotificationAppServiceHandler(app, connect.WithInterceptors(rpc.NewAccessInterceptor(testAccess), rpc.NewInterceptor(log)))
	mux := http.NewServeMux()
	mux.Handle(path, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch kind, id, _ := cutPrincipal(r.Header.Get("X-Test-Principal")); kind {
		case "account":
			r = r.WithContext(rpc.WithPrincipal(r.Context(), identity.Principal{Kind: identity.PrincipalAccount, AccountID: ids.From[ids.AccountID](uuid.MustParse(id))}))
		case "admin":
			r = r.WithContext(rpc.WithPrincipal(r.Context(), identity.Principal{Kind: identity.PrincipalAdmin, AdminID: idfixture.Admin(adminNumber(t, id))}))
		}
		h.ServeHTTP(w, r)
	}))
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	s.client = notificationv1connect.NewNotificationAppServiceClient(srv.Client(), srv.URL)
	return s
}

func adminNumber(t *testing.T, v string) int64 {
	n, err := strconv.ParseInt(v, 10, 64)
	if err != nil {
		t.Error(err)
	}
	return n
}

func cutPrincipal(v string) (kind, value string, ok bool) {
	for i := range len(v) {
		if v[i] == ':' {
			return v[:i], v[i+1:], true
		}
	}
	return "", "", false
}

func as[T any](req *connect.Request[T], account ids.AccountID, lang ...string) *connect.Request[T] {
	req.Header().Set("X-Test-Principal", "account:"+account.String())
	if len(lang) > 0 {
		req.Header().Set("Accept-Language", lang[0])
	}
	return req
}

func (s *stack) exec(t *testing.T, sql string, args ...any) {
	t.Helper()
	if _, err := s.db.Pool().Exec(t.Context(), sql, args...); err != nil {
		t.Fatal(err)
	}
}

func (s *stack) count(t *testing.T, sql string, args ...any) int {
	t.Helper()
	var n int
	if err := s.db.Pool().QueryRow(t.Context(), sql, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func (s *stack) item(t *testing.T, account ids.AccountID, audience string, storeID ids.StoreID, typ, params string, updated int, readAt *time.Time) string {
	t.Helper()
	id := uuid.NewV7()
	var store *ids.StoreID
	if !storeID.IsZero() {
		store = &storeID
	}
	at := epoch.Add(time.Duration(updated) * time.Minute)
	var announcementID *ids.AnnouncementID
	if audience == "STORE" {
		aid := ids.New[ids.AnnouncementID](uuid.NewV7)
		s.exec(t, `INSERT INTO notification.announcements (id, audiences, title, body, admin_id, created_at)
			VALUES ($1, ARRAY['STORE'], 'Store notice', 'Store body', '00000000-0000-7000-8000-000000000001', $2)`, aid, at)
		typ, params, announcementID = "announcement", `{"announcement_id":"`+aid.String()+`"}`, &aid
	}
	s.exec(t, `INSERT INTO notification.inbox_items (id, account_id, audience, store_id, type, params, occurred_at, read_at, created_at, updated_at, announcement_id)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $7, $7, $9)`, id, account, audience, store, typ, params, at, readAt, announcementID)
	return id.String()
}

func errCode(t *testing.T, err error, code connect.Code) *connect.Error {
	t.Helper()
	var ce *connect.Error
	if !errors.As(err, &ce) || ce.Code() != code {
		t.Fatalf("錯誤 = %v，預期 %v", err, code)
	}
	return ce
}

func wantCode(t *testing.T, err error, code connect.Code) {
	t.Helper()
	_ = errCode(t, err, code)
}

func invalidField(t *testing.T, err error) string {
	t.Helper()
	ce := errCode(t, err, connect.CodeInvalidArgument)
	for _, d := range ce.Details() {
		v, derr := d.Value()
		if derr != nil {
			t.Fatal(derr)
		}
		if br, ok := v.(*errdetails.BadRequest); ok && len(br.GetFieldViolations()) > 0 {
			return br.GetFieldViolations()[0].GetField()
		}
	}
	t.Fatalf("invalid_argument 沒有指出欄位：%v", err)
	return ""
}
