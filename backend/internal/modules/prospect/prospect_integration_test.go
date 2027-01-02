//go:build integration

package prospect_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	goimage "image"
	"image/png"
	"log/slog"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/media/mediatest"
	. "github.com/Will413028/hawkr/backend/internal/modules/prospect"
	"github.com/Will413028/hawkr/backend/internal/modules/prospect/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/bizcalendar"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/inbox"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/migrate"
	"github.com/Will413028/hawkr/backend/internal/platform/postaladdr"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
	"github.com/Will413028/hawkr/backend/internal/testkit/sellerfixture"
)

var pg *testdb.Server

func TestMain(m *testing.M) { testdb.Main(m, &pg) }

type fixture struct {
	db      *db.DB
	module  *Module
	sellers *seller.Module
	media   *media.Module
	now     time.Time
}

func setup(t *testing.T) *fixture {
	t.Helper()
	d := pg.NewDB(t, testdb.Jobs(), testdb.Migrations(
		migrate.Module{Name: inbox.Schema, Dir: inbox.Migrations()}, sellerfixture.IdentityMigration(), sellerfixture.PaymentMigration(), sellerfixture.MediaMigration(),
		sellerfixture.PreservationMigration(), migrate.Module{Name: adminaudit.Schema, Dir: adminaudit.Migrations()},
		migrate.Module{Name: bizcalendar.Schema, Dir: bizcalendar.Migrations()},
		sellerfixture.BuyerMigration(), migrate.Module{Name: "seller", Dir: seller.Migrations()}, migrate.Module{Name: "prospect", Dir: Migrations()},
	))
	f := &fixture{db: d, now: time.Date(2026, 10, 1, 4, 0, 0, 0, time.UTC)}
	clock := func() time.Time { return f.now }
	sellers, err := sellerfixture.NewModule(d, clock)
	must(t, err)
	ring, err := media.ParseKeyring("k1:" + base64.StdEncoding.EncodeToString(make([]byte, 32)))
	must(t, err)
	f.sellers = sellers
	f.media = media.New(media.Deps{
		DB: d, Jobs: jobs.NewDiscard(), Store: mediatest.NewMemoryStore().ObjectStore(), Keyring: ring, NewID: uuid.NewV7,
		Now: clock, Logger: slog.New(slog.DiscardHandler),
	})
	f.module = New(Deps{DB: d, Stores: f.sellers, Media: f.media, NewID: uuid.NewV7, Now: clock})
	return f
}

type failingRetire struct {
	Media
	err error
}

func (m failingRetire) MarkDeleted(context.Context, []ids.AssetID) error { return m.err }

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func ptr[T any](v T) *T { return &v }

func (f *fixture) count(t *testing.T, query string, args ...any) int64 {
	t.Helper()
	var n int64
	must(t, f.db.Conn(context.Background()).QueryRow(context.Background(), query, args...).Scan(&n))
	return n
}

func (f *fixture) open(t *testing.T) (ids.AccountID, seller.Store) {
	t.Helper()
	ctx := context.Background()
	accountID := sellerfixture.NewSellerAccount(t, f.db)
	s, err := f.sellers.Apply(ctx, validApply(accountID))
	must(t, err)
	return accountID, s
}

func validApply(accountID ids.AccountID) seller.ApplyInput {
	return seller.ApplyInput{
		AccountID: accountID, StoreName: " 範例小農 ", ContactPhone: "+886 912-345-678",
		Address: &postaladdr.Address{RegionCode: "TW", AdministrativeArea: "63000", Locality: "63000050", Lines: []string{"測試路一號"}}, AcceptedAgreements: seller.CurrentApplyAcceptances(),
	}
}

func (f *fixture) insertApplication(t *testing.T, storeID ids.StoreID, taxID, status string) {
	t.Helper()
	_, err := f.db.Conn(context.Background()).Exec(context.Background(), `INSERT INTO seller.kyc_applications (application_id, store_id, status, submission_seq, seller_type, company_name, tax_id, created_at, updated_at)
		VALUES (gen_random_uuid(), $1, $2::text, CASE WHEN $2::text IN ('DRAFT', 'CANCELLED') THEN 0 ELSE 1 END, 'COMPANY', '測試公司', $3, $4, $4)`, storeID, status, taxID, f.now)
	must(t, err)
}

func (f *fixture) assetIDOfToken(t *testing.T, token string) ids.AssetID {
	t.Helper()
	var assetID ids.AssetID
	must(t, f.db.Conn(context.Background()).QueryRow(context.Background(), "SELECT asset_id FROM media.staged_uploads WHERE token_hash = sha256($1::bytea)", token).Scan(&assetID))
	return assetID
}

func (f *fixture) stagePublic(t *testing.T, uploader media.Uploader) (string, ids.AssetID) {
	t.Helper()
	var body bytes.Buffer
	must(t, png.Encode(&body, goimage.NewNRGBA(goimage.Rect(0, 0, 4, 4))))
	put, err := f.media.PutPublic(context.Background(), uploader, bytes.NewReader(body.Bytes()))
	must(t, err)
	return put.Token, f.assetIDOfToken(t, put.Token)
}

func (f *fixture) stageSecure(t *testing.T, uploader media.Uploader, data []byte) (string, ids.AssetID) {
	t.Helper()
	put, err := f.media.PutSecure(context.Background(), uploader, bytes.NewReader(data), int64(len(data)))
	must(t, err)
	return put.Token, f.assetIDOfToken(t, put.Token)
}

func evidencePDF(name string) []byte { return []byte("%PDF-1.4 " + name) }

func (f *fixture) assetState(t *testing.T, assetID ids.AssetID) string {
	t.Helper()
	st, err := media.AssetStateOf(context.Background(), f.db, assetID)
	must(t, err)
	return string(st)
}

func (f *fixture) wantAsset(t *testing.T, assetID ids.AssetID, want string) {
	t.Helper()
	if got := f.assetState(t, assetID); got != want {
		t.Fatalf("資產 %s state=%s，預期 %s", assetID, got, want)
	}
}

func (f *fixture) objectKey(t *testing.T, assetID ids.AssetID) string {
	t.Helper()
	var key string
	must(t, f.db.Conn(context.Background()).QueryRow(context.Background(), "SELECT object_key FROM media.assets WHERE id=$1", assetID).Scan(&key))
	return key
}

var prospectAdmin = idfixture.Admin(9001)

func (f *fixture) newProspect(t *testing.T, name string, mutate func(*CreateProspectInput)) Prospect {
	t.Helper()
	in := CreateProspectInput{AdminID: prospectAdmin, Fields: ProspectFields{DisplayName: name, VendorType: VendorBusiness}}
	if mutate != nil {
		mutate(&in)
	}
	p, err := f.module.CreateProspect(context.Background(), in)
	must(t, err)
	return p
}

func contactList(email, phone, website, social string) []ContactPoint {
	var out []ContactPoint
	for _, c := range []ContactPoint{{Kind: ContactEmail, Value: email}, {Kind: ContactPhone, Value: phone}, {Kind: ContactWebsite, Value: website}, {Kind: ContactSocial, Value: social}} {
		if c.Value != "" {
			c.Primary = true
			out = append(out, c)
		}
	}
	return out
}

func withContact(email, phone, website, social string) func(*CreateProspectInput) {
	return func(in *CreateProspectInput) { in.Contacts = contactList(email, phone, website, social) }
}

func text(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func contactsOf(p Prospect) []string {
	out := make([]string, 0, len(p.Contacts))
	for _, c := range p.Contacts {
		s := string(c.Kind) + ":" + c.Value
		if c.Primary {
			s += "*"
		}
		out = append(out, s)
	}
	slices.Sort(out)
	return out
}

func (f *fixture) matchKeys(t *testing.T, id ids.ProspectID) []string {
	t.Helper()
	ctx := context.Background()
	rows, err := f.db.Conn(ctx).Query(ctx, "SELECT match_key FROM prospect.prospect_contacts WHERE prospect_id = $1 AND match_key IS NOT NULL ORDER BY match_key", id)
	must(t, err)
	defer rows.Close()
	var keys []string
	for rows.Next() {
		var k string
		must(t, rows.Scan(&k))
		keys = append(keys, k)
	}
	must(t, rows.Err())
	return keys
}

func (f *fixture) prospectRow(t *testing.T, id ids.ProspectID) Prospect {
	t.Helper()
	p, err := f.module.Prospect(context.Background(), id)
	must(t, err)
	return p
}

func (f *fixture) archive(t *testing.T, id ids.ProspectID) Prospect {
	t.Helper()
	p, err := f.module.ArchiveProspect(context.Background(), ArchiveProspectInput{ProspectID: id, AdminID: prospectAdmin, ExpectedVersion: f.prospectRow(t, id).Version})
	must(t, err)
	return p
}

func (f *fixture) merge(t *testing.T, winner, loser ids.ProspectID) Prospect {
	t.Helper()
	p, err := f.module.MergeProspects(context.Background(), f.mergeInput(t, winner, loser))
	must(t, err)
	return p
}

func (f *fixture) mergeInput(t *testing.T, winner, loser ids.ProspectID) MergeProspectsInput {
	t.Helper()
	return MergeProspectsInput{WinnerID: winner, LoserID: loser, AdminID: prospectAdmin, WinnerVersion: f.prospectRow(t, winner).Version, LoserVersion: f.prospectRow(t, loser).Version}
}

func (f *fixture) restore(t *testing.T, id ids.ProspectID, confirmed ...ids.ProspectID) (Prospect, error) {
	t.Helper()
	return f.module.RestoreProspect(context.Background(), RestoreProspectInput{ProspectID: id, AdminID: prospectAdmin, ConfirmedDistinct: confirmed})
}

func (f *fixture) distinctPairs(t *testing.T) [][2]ids.ProspectID {
	t.Helper()
	ctx := context.Background()
	rows, err := f.db.Conn(ctx).Query(ctx, "SELECT low_prospect_id, high_prospect_id FROM prospect.prospect_distinct_pairs ORDER BY 1, 2")
	must(t, err)
	defer rows.Close()
	var out [][2]ids.ProspectID
	for rows.Next() {
		var p [2]ids.ProspectID
		must(t, rows.Scan(&p[0], &p[1]))
		out = append(out, p)
	}
	must(t, rows.Err())
	return out
}

func (f *fixture) duplicatePairs(t *testing.T) [][2]ids.ProspectID {
	t.Helper()
	var pairs [][2]ids.ProspectID
	var after *DuplicateCursor
	for pages := 0; ; pages++ {
		page, err := f.module.DuplicateProspects(context.Background(), 1, after)
		must(t, err)
		if len(page.Items) > 1 {
			t.Fatalf("page size 1 returned %d", len(page.Items))
		}
		for _, p := range page.Items {
			pairs = append(pairs, [2]ids.ProspectID{p.Left.ID, p.Right.ID})
		}
		if page.Next == nil {
			return pairs
		}
		if pages > 20 {
			t.Fatal("pagination does not terminate")
		}
		after = page.Next
	}
}

func (f *fixture) insertContact(t *testing.T, prospectID ids.ProspectID, kind, value, matchKey string, primary bool) {
	t.Helper()
	ctx := context.Background()
	_, err := f.db.Conn(ctx).Exec(ctx, `INSERT INTO prospect.prospect_contacts (prospect_id, kind, value, match_key, is_primary) VALUES ($1, $2, $3, NULLIF($4, ''), $5)`, prospectID, kind, value, matchKey, primary)
	must(t, err)
}

func wantUniqueViolation(t *testing.T, err error, constraint string) {
	t.Helper()
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "23505" || pgErr.ConstraintName != constraint {
		t.Fatalf("direct insert: %v, want unique violation of %s", err, constraint)
	}
}

func wantKind(t *testing.T, err error, kind apperr.Kind) {
	t.Helper()
	if apperr.KindOf(err) != kind {
		t.Fatalf("err=%v, want kind %v", err, kind)
	}
}

func wantMatchFound(t *testing.T, err error, ids ...ids.ProspectID) {
	t.Helper()
	labels := make([]string, len(ids))
	for i, id := range ids {
		labels[i] = id.String()
	}
	var ae *apperr.Error
	if !errors.As(err, &ae) || ae.Kind() != apperr.KindFailedPrecondition || ae.Reason != apperr.ReasonProspectMatchFound ||
		ae.Metadata["prospectIds"] != strings.Join(labels, ",") {
		t.Fatalf("err=%v, want a match with prospects %v", err, ids)
	}
}

func (f *fixture) prospectCount(t *testing.T) int64 {
	return f.count(t, "SELECT count(*) FROM prospect.prospects")
}

func TestCreateProspectNormalizesKeysAndStoresDisplayValues(t *testing.T) {
	t.Parallel()
	f := setup(t)
	p := f.newProspect(t, " 範例小農 ", func(in *CreateProspectInput) {
		withContact(" Hello@Example.COM ", "+886-2-1234-5678", "https://www.example.com/shop?a=1", "https://www.threads.com/@dailyfarm")(in)
		in.Fields.TaxID = text("12345678")
		in.CategoryIDs = []string{"fruit", " veg ", "fruit"}
	})
	if p.DisplayName != "範例小農" || p.Status != ProspectStatusActive || p.OutreachStatus != OutreachNotContacted || p.Version != 1 || *p.CreatedByAdminID != prospectAdmin || *p.UpdatedByAdminID != prospectAdmin {
		t.Fatalf("prospect=%+v", p)
	}
	wantContacts := []string{"EMAIL:Hello@Example.COM*", "PHONE:+886-2-1234-5678*", "SOCIAL:https://www.threads.com/@dailyfarm*", "WEBSITE:https://www.example.com/shop?a=1*"}
	if got := contactsOf(p); !slices.Equal(got, wantContacts) {
		t.Fatalf("contacts=%v, want %v", got, wantContacts)
	}
	wantKeys := []string{"DOMAIN:example.com", "EMAIL:hello@example.com", "PHONE:0212345678", "SOCIAL:threads:dailyfarm"}
	if got := f.matchKeys(t, p.ID); !slices.Equal(got, wantKeys) {
		t.Fatalf("keys=%v, want %v", got, wantKeys)
	}
	if !slices.Equal(p.CategoryIDs, []string{"fruit", "veg"}) {
		t.Fatalf("categories=%v", p.CategoryIDs)
	}
}

func TestPlaceholderContactsNeverMatch(t *testing.T) {
	t.Parallel()
	f := setup(t)
	for i := range 3 {
		p := f.newProspect(t, "業者"+strconv.Itoa(i), withContact("待確認", "待確認", "N/A", "-"))
		if len(p.Contacts) != 4 || len(f.matchKeys(t, p.ID)) != 0 {
			t.Fatalf("contacts=%v keys=%v", contactsOf(p), f.matchKeys(t, p.ID))
		}
	}
	if pairs := f.duplicatePairs(t); len(pairs) != 0 {
		t.Fatalf("placeholders produced duplicate pairs: %v", pairs)
	}
}

func TestSharedPlatformWebsitesAreNotMatchKeys(t *testing.T) {
	t.Parallel()
	f := setup(t)
	a := f.newProspect(t, "甲", withContact("", "", "https://linktr.ee/a", ""))
	b := f.newProspect(t, "乙", withContact("", "", "https://linktr.ee/b", ""))
	c := f.newProspect(t, "丙", withContact("", "", "https://www.pinkoi.com/store/c", ""))
	d := f.newProspect(t, "丁", withContact("", "", "https://www.pinkoi.com/store/d", ""))
	for _, p := range []Prospect{a, b, c, d} {
		if len(p.Contacts) != 1 || len(f.matchKeys(t, p.ID)) != 0 {
			t.Fatalf("prospect %s contacts=%v keys=%v", p.ID, contactsOf(p), f.matchKeys(t, p.ID))
		}
	}
	if pairs := f.duplicatePairs(t); len(pairs) != 0 {
		t.Fatalf("pairs=%v", pairs)
	}
	matches, err := f.module.PreviewProspect(context.Background(), ProspectPreviewInput{DisplayName: "新的", Contacts: contactList("", "", "https://linktr.ee/a", "")})
	must(t, err)
	if len(matches) != 0 {
		t.Fatalf("preview=%+v", matches)
	}
}

func TestTaxIDIsUniqueAmongLiveProspects(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	first := f.newProspect(t, "甲", func(in *CreateProspectInput) { in.Fields.TaxID = text("12345678") })
	_, err := f.module.CreateProspect(ctx, CreateProspectInput{AdminID: prospectAdmin, Fields: ProspectFields{DisplayName: "乙", VendorType: VendorBusiness, TaxID: text("12345678")}})
	wantKind(t, err, apperr.KindAlreadyExists)
	_, err = f.db.Conn(ctx).Exec(ctx, `INSERT INTO prospect.prospects (prospect_id, display_name, vendor_type, tax_id, created_at, updated_at) VALUES (uuidv7(), '丙', 'BUSINESS', '12345678', now(), now())`)
	wantUniqueViolation(t, err, "prospects_tax_id")
	if _, err := f.module.CreateProspect(ctx, CreateProspectInput{AdminID: prospectAdmin, Fields: ProspectFields{DisplayName: "丁", VendorType: VendorBusiness, TaxID: text("1234567")}}); apperr.KindOf(err) != apperr.KindInvalidInput {
		t.Fatalf("bad format: %v", err)
	}
	other := f.newProspect(t, "戊", nil)
	_, err = f.module.UpdateProspect(ctx, UpdateProspectInput{ProspectID: other.ID, ExpectedVersion: other.Version, AdminID: prospectAdmin, TaxID: ptr("12345678"), ConfirmedDistinct: []ids.ProspectID{first.ID}})
	wantKind(t, err, apperr.KindFailedPrecondition)
	f.archive(t, first.ID)
	f.newProspect(t, "乙", func(in *CreateProspectInput) { in.Fields.TaxID = text("12345678") })
}

func TestSharedContactKeyNeedsConfirmationThenIsRemembered(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	holder := f.newProspect(t, "甲", withContact("Sales@Example.com", "02-1234-5678", "https://www.example.com", ""))
	before := f.prospectCount(t)
	for name, contacts := range map[string][]ContactPoint{
		"email 大小寫": contactList(" SALES@example.COM", "", "", ""),
		"電話 886 國碼": contactList("", "+886 2 1234 5678", "", ""),
		"同網域":       contactList("", "", "http://example.com/about", ""),
	} {
		_, err := f.module.CreateProspect(ctx, CreateProspectInput{AdminID: prospectAdmin, Fields: ProspectFields{DisplayName: "丙 " + name, VendorType: VendorBusiness}, Contacts: contacts})
		wantMatchFound(t, err, holder.ID)
		matches, err := f.module.PreviewProspect(ctx, ProspectPreviewInput{DisplayName: "完全不同的名稱", Contacts: contacts})
		must(t, err)
		if len(matches) != 1 || matches[0].Prospect.ID != holder.ID || matches[0].Tier != MatchContact {
			t.Fatalf("%s: preview=%+v", name, matches)
		}
	}
	if n := f.prospectCount(t); n != before || len(f.distinctPairs(t)) != 0 {
		t.Fatalf("a rejected create wrote something: prospects %d -> %d pairs=%v", before, n, f.distinctPairs(t))
	}
	stranger := f.newProspect(t, "路人", nil)
	_, err := f.module.CreateProspect(ctx, CreateProspectInput{AdminID: prospectAdmin, Fields: ProspectFields{DisplayName: "乙", VendorType: VendorBusiness}, Contacts: contactList("sales@example.com", "", "", ""), ConfirmedDistinct: []ids.ProspectID{stranger.ID}})
	wantMatchFound(t, err, holder.ID)
	second, err := f.module.CreateProspect(ctx, CreateProspectInput{AdminID: prospectAdmin, Fields: ProspectFields{DisplayName: "乙", VendorType: VendorBusiness}, Contacts: contactList("sales@example.com", "", "", ""), ConfirmedDistinct: []ids.ProspectID{holder.ID, stranger.ID}})
	must(t, err)
	if got := f.distinctPairs(t); !slices.Equal(got, [][2]ids.ProspectID{{holder.ID, second.ID}}) {
		t.Fatalf("pairs=%v", got)
	}
	var admin ids.AdminID
	must(t, f.db.Conn(ctx).QueryRow(ctx, "SELECT confirmed_by_admin_id FROM prospect.prospect_distinct_pairs").Scan(&admin))
	if admin != prospectAdmin {
		t.Fatalf("confirmed by %s", admin)
	}
	if pairs := f.duplicatePairs(t); len(pairs) != 0 {
		t.Fatalf("a confirmed pair is still listed: %v", pairs)
	}
	_, err = f.module.CreateProspect(ctx, CreateProspectInput{AdminID: prospectAdmin, Fields: ProspectFields{DisplayName: "丁", VendorType: VendorBusiness}, Contacts: contactList("SALES@example.com", "", "", ""), ConfirmedDistinct: []ids.ProspectID{holder.ID}})
	wantMatchFound(t, err, holder.ID, second.ID)
	f.newProspect(t, "丁", func(in *CreateProspectInput) {
		withContact("SALES@example.com", "", "", "")(in)
		in.ConfirmedDistinct = []ids.ProspectID{second.ID, holder.ID}
	})
	loose := f.newProspect(t, "戊", nil)
	f.insertContact(t, loose.ID, "EMAIL", "sales@example.com", "EMAIL:sales@example.com", true)
}

func TestDuplicatesAreUnresolvedPairsBySameNameOrSharedKey(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	a := f.newProspect(t, "好農場", nil)
	b := f.newProspect(t, " 好農場 ", nil)
	c := f.newProspect(t, "好農場", nil)
	f.newProspect(t, "別的名字", nil)
	matches, err := f.module.PreviewProspect(ctx, ProspectPreviewInput{DisplayName: "好農場"})
	must(t, err)
	if len(matches) != 3 || matches[0].Tier != MatchName {
		t.Fatalf("preview=%+v", matches)
	}
	e := f.newProspect(t, "東", withContact("shared@example.com", "", "", ""))
	g := f.newProspect(t, "西", nil)
	f.insertContact(t, g.ID, "EMAIL", "Shared@Example.com", "EMAIL:shared@example.com", true)
	want := [][2]ids.ProspectID{{a.ID, b.ID}, {a.ID, c.ID}, {b.ID, c.ID}, {e.ID, g.ID}}
	if got := f.duplicatePairs(t); !slices.Equal(got, want) {
		t.Fatalf("pairs=%v, want %v", got, want)
	}
	h := f.newProspect(t, "雙重", withContact("both@example.com", "", "", ""))
	i := f.newProspect(t, "雙重", nil)
	f.insertContact(t, i.ID, "EMAIL", "both@example.com", "EMAIL:both@example.com", true)
	reasons := map[[2]ids.ProspectID][]MatchReason{}
	for after := (*DuplicateCursor)(nil); ; {
		page, err := f.module.DuplicateProspects(ctx, 2, after)
		must(t, err)
		for _, p := range page.Items {
			reasons[[2]ids.ProspectID{p.Left.ID, p.Right.ID}] = p.MatchedOn
		}
		if page.Next == nil {
			break
		}
		after = page.Next
	}
	for pair, on := range map[[2]ids.ProspectID][]MatchReason{{a.ID, b.ID}: {ReasonName}, {e.ID, g.ID}: {ReasonEmail}, {h.ID, i.ID}: {ReasonEmail, ReasonName}} {
		if !slices.Equal(reasons[pair], on) {
			t.Fatalf("pair %v matched_on=%v, want %v", pair, reasons[pair], on)
		}
	}
	f.archive(t, h.ID)
	f.archive(t, i.ID)
	_, err = f.db.Conn(ctx).Exec(ctx, "INSERT INTO prospect.prospect_distinct_pairs VALUES ($1, $2, $3, now())", a.ID, b.ID, prospectAdmin)
	must(t, err)
	_, err = f.module.UpdateProspect(ctx, UpdateProspectInput{ProspectID: e.ID, ExpectedVersion: e.Version, AdminID: prospectAdmin, Contacts: &[]ContactPoint{{Kind: ContactEmail, Value: "shared@example.com", Primary: true}, {Kind: ContactPhone, Value: "02-1111-2222", Primary: true}}})
	wantMatchFound(t, err, g.ID)
	_, err = f.module.UpdateProspect(ctx, UpdateProspectInput{ProspectID: e.ID, ExpectedVersion: e.Version, AdminID: prospectAdmin, Contacts: &[]ContactPoint{{Kind: ContactEmail, Value: "shared@example.com", Primary: true}, {Kind: ContactPhone, Value: "02-1111-2222", Primary: true}}, ConfirmedDistinct: []ids.ProspectID{g.ID}})
	must(t, err)
	if got, want := f.duplicatePairs(t), [][2]ids.ProspectID{{a.ID, c.ID}, {b.ID, c.ID}}; !slices.Equal(got, want) {
		t.Fatalf("pairs=%v, want %v", got, want)
	}
	f.archive(t, c.ID)
	if got := f.duplicatePairs(t); len(got) != 0 {
		t.Fatalf("pairs=%v", got)
	}
}

func TestUpdateProspectReplacesTheContactListAndKeepsOmittedFields(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	p := f.newProspect(t, "甲", func(in *CreateProspectInput) {
		withContact("old@example.com", "02-1111-2222", "", "")(in)
		in.Fields.Category, in.Fields.ProductSummary = text("水果"), text("芒果")
	})
	same, err := f.module.UpdateProspect(ctx, UpdateProspectInput{ProspectID: p.ID, ExpectedVersion: p.Version, AdminID: idfixture.Admin(9002), Region: ptr("台南")})
	must(t, err)
	if got := contactsOf(same); !slices.Equal(got, []string{"EMAIL:old@example.com*", "PHONE:02-1111-2222*"}) || *same.Category != "水果" || *same.Region != "台南" || *same.UpdatedByAdminID != idfixture.Admin(9002) || *same.CreatedByAdminID != prospectAdmin {
		t.Fatalf("same=%+v", same)
	}
	updated, err := f.module.UpdateProspect(ctx, UpdateProspectInput{ProspectID: p.ID, ExpectedVersion: same.Version, AdminID: prospectAdmin, Contacts: &[]ContactPoint{
		{Kind: ContactEmail, Value: "New@Example.com", Primary: true}, {Kind: ContactEmail, Value: "old@example.com", Primary: false}, {Kind: ContactPhone, Value: "02-1111-2222", Primary: false},
	}})
	must(t, err)
	if updated.Version != same.Version+1 || !slices.Equal(contactsOf(updated), []string{"EMAIL:New@Example.com*", "EMAIL:old@example.com", "PHONE:02-1111-2222*"}) {
		t.Fatalf("updated=%+v contacts=%v", updated, contactsOf(updated))
	}
	if got, want := f.matchKeys(t, p.ID), []string{"EMAIL:new@example.com", "EMAIL:old@example.com", "PHONE:0211112222"}; !slices.Equal(got, want) {
		t.Fatalf("keys=%v, want %v", got, want)
	}
	again, err := f.module.UpdateProspect(ctx, UpdateProspectInput{ProspectID: p.ID, ExpectedVersion: updated.Version, AdminID: prospectAdmin, Contacts: &[]ContactPoint{
		{Kind: ContactPhone, Value: "02-1111-2222", Primary: true}, {Kind: ContactEmail, Value: "old@example.com", Primary: false}, {Kind: ContactEmail, Value: " New@Example.com ", Primary: true},
	}})
	must(t, err)
	if again.Version != updated.Version || !again.UpdatedAt.Equal(updated.UpdatedAt) {
		t.Fatalf("an unchanged contact list wrote the row: %+v", again)
	}
	for name, bad := range map[string][]ContactPoint{
		"沒有主要的": {{Kind: ContactEmail, Value: "a@example.com", Primary: false}, {Kind: ContactEmail, Value: "b@example.com", Primary: false}},
		"兩個主要的": {{Kind: ContactEmail, Value: "a@example.com", Primary: true}, {Kind: ContactEmail, Value: "b@example.com", Primary: true}},
		"空白的值":  {{Kind: ContactPhone, Value: "  ", Primary: true}},
	} {
		_, err = f.module.UpdateProspect(ctx, UpdateProspectInput{ProspectID: p.ID, ExpectedVersion: updated.Version, AdminID: prospectAdmin, Contacts: &bad})
		if apperr.KindOf(err) != apperr.KindInvalidInput {
			t.Fatalf("%s: err=%v", name, err)
		}
	}
	cleared, err := f.module.UpdateProspect(ctx, UpdateProspectInput{ProspectID: p.ID, ExpectedVersion: updated.Version, AdminID: prospectAdmin, Contacts: &[]ContactPoint{}})
	must(t, err)
	if len(cleared.Contacts) != 0 || len(f.matchKeys(t, p.ID)) != 0 || cleared.Version != updated.Version+1 {
		t.Fatalf("cleared=%+v keys=%v", cleared, f.matchKeys(t, p.ID))
	}
	f.newProspect(t, "乙", withContact("old@example.com", "", "", ""))
}

func TestUpdateProspectContactMatchNeedsConfirmation(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	taken := f.newProspect(t, "甲", withContact("taken@example.com", "", "", ""))
	p := f.newProspect(t, "乙", withContact("mine@example.com", "", "", ""))
	in := UpdateProspectInput{ProspectID: p.ID, ExpectedVersion: p.Version, AdminID: prospectAdmin, DisplayName: ptr("改名"), Contacts: &[]ContactPoint{{Kind: ContactEmail, Value: "Taken@example.com", Primary: true}}}
	_, err := f.module.UpdateProspect(ctx, in)
	wantMatchFound(t, err, taken.ID)
	after := f.prospectRow(t, p.ID)
	if after.Version != p.Version || after.DisplayName != "乙" || !slices.Equal(contactsOf(after), []string{"EMAIL:mine@example.com*"}) || len(f.distinctPairs(t)) != 0 {
		t.Fatalf("after=%+v pairs=%v", after, f.distinctPairs(t))
	}
	in.ConfirmedDistinct = []ids.ProspectID{taken.ID}
	moved, err := f.module.UpdateProspect(ctx, in)
	must(t, err)
	if moved.Version != p.Version+1 || moved.DisplayName != "改名" || !slices.Equal(contactsOf(moved), []string{"EMAIL:Taken@example.com*"}) {
		t.Fatalf("moved=%+v", moved)
	}
	if got := f.distinctPairs(t); !slices.Equal(got, [][2]ids.ProspectID{{taken.ID, p.ID}}) {
		t.Fatalf("pairs=%v", got)
	}
	next, err := f.module.UpdateProspect(ctx, UpdateProspectInput{ProspectID: p.ID, ExpectedVersion: moved.Version, AdminID: prospectAdmin, Contacts: &[]ContactPoint{{Kind: ContactEmail, Value: "Taken@example.com", Primary: true}, {Kind: ContactPhone, Value: "02-1111-2222", Primary: true}}})
	must(t, err)
	third := f.newProspect(t, "丙", nil)
	f.insertContact(t, third.ID, "EMAIL", "taken@example.com", "EMAIL:taken@example.com", true)
	_, err = f.module.UpdateProspect(ctx, UpdateProspectInput{ProspectID: p.ID, ExpectedVersion: next.Version, AdminID: prospectAdmin, ProductSummary: ptr("摘要")})
	must(t, err)
}

func TestUpdateProspectOptimisticLock(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	p := f.newProspect(t, "甲", nil)
	_, err := f.module.UpdateProspect(ctx, UpdateProspectInput{ProspectID: p.ID, AdminID: prospectAdmin, DisplayName: ptr("新")})
	wantKind(t, err, apperr.KindInvalidInput)
	same, err := f.module.UpdateProspect(ctx, UpdateProspectInput{ProspectID: p.ID, ExpectedVersion: p.Version, AdminID: prospectAdmin, DisplayName: ptr("甲")})
	must(t, err)
	if same.Version != p.Version || !same.UpdatedAt.Equal(p.UpdatedAt) {
		t.Fatalf("no-op update changed the row: %+v", same)
	}
	_, err = f.module.UpdateProspect(ctx, UpdateProspectInput{ProspectID: p.ID, ExpectedVersion: p.Version, AdminID: prospectAdmin, DisplayName: ptr("乙")})
	must(t, err)
	_, err = f.module.UpdateProspect(ctx, UpdateProspectInput{ProspectID: p.ID, ExpectedVersion: p.Version, AdminID: prospectAdmin, DisplayName: ptr("丙")})
	wantKind(t, err, apperr.KindVersionConflict)
	_, err = f.module.UpdateProspect(ctx, UpdateProspectInput{ProspectID: p.ID, ExpectedVersion: p.Version, AdminID: prospectAdmin, DisplayName: ptr("乙")})
	wantKind(t, err, apperr.KindVersionConflict)
	_, err = f.module.UpdateProspect(ctx, UpdateProspectInput{ProspectID: p.ID, ExpectedVersion: p.Version + 1, AdminID: prospectAdmin, OutreachStatus: ptr(OutreachConverted)})
	wantKind(t, err, apperr.KindInvalidInput)
}

func TestArchiveNeedsTheCurrentVersionAndYieldsTaxIDAndMatching(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	a := f.newProspect(t, "甲", func(in *CreateProspectInput) {
		withContact("shared@example.com", "", "", "")(in)
		in.Fields.TaxID = text("11111111")
	})
	_, err := f.module.ArchiveProspect(ctx, ArchiveProspectInput{ProspectID: a.ID, AdminID: prospectAdmin})
	wantKind(t, err, apperr.KindInvalidInput)
	edited, err := f.module.UpdateProspect(ctx, UpdateProspectInput{ProspectID: a.ID, ExpectedVersion: a.Version, AdminID: prospectAdmin, Region: ptr("台北")})
	must(t, err)
	_, err = f.module.ArchiveProspect(ctx, ArchiveProspectInput{ProspectID: a.ID, AdminID: prospectAdmin, ExpectedVersion: a.Version})
	wantKind(t, err, apperr.KindVersionConflict)
	if got := f.prospectRow(t, a.ID); got.Status != ProspectStatusActive || got.Version != edited.Version {
		t.Fatalf("stale archive wrote: %+v", got)
	}
	archived, err := f.module.ArchiveProspect(ctx, ArchiveProspectInput{ProspectID: a.ID, AdminID: prospectAdmin, ExpectedVersion: edited.Version})
	must(t, err)
	if archived.Status != ProspectStatusArchived || archived.Version != edited.Version+1 || !slices.Equal(contactsOf(archived), []string{"EMAIL:shared@example.com*"}) {
		t.Fatalf("archived=%+v", archived)
	}
	again, err := f.module.ArchiveProspect(ctx, ArchiveProspectInput{ProspectID: a.ID, AdminID: prospectAdmin, ExpectedVersion: archived.Version})
	must(t, err)
	if again.Version != archived.Version {
		t.Fatalf("archive is not idempotent: %+v", again)
	}
	b := f.newProspect(t, "乙", func(in *CreateProspectInput) {
		withContact("shared@example.com", "", "", "")(in)
		in.Fields.TaxID = text("11111111")
	})
	_, err = f.restore(t, a.ID)
	wantKind(t, err, apperr.KindFailedPrecondition)
	if _, err = f.restore(t, a.ID, b.ID); apperr.KindOf(err) != apperr.KindFailedPrecondition {
		t.Fatalf("confirming cannot override a tax id clash: %v", err)
	}
	var held *apperr.Error
	if errors.As(err, &held) && held.Reason == apperr.ReasonProspectMatchFound {
		t.Fatalf("a tax id clash is not a match: %v", err)
	}
	if got := f.prospectRow(t, a.ID); got.Status != ProspectStatusArchived || len(f.distinctPairs(t)) != 0 {
		t.Fatalf("failed restore changed the row: %+v pairs=%v", got, f.distinctPairs(t))
	}
	_, err = f.module.UpdateProspect(ctx, UpdateProspectInput{ProspectID: b.ID, ExpectedVersion: b.Version, AdminID: prospectAdmin, TaxID: ptr("")})
	must(t, err)
	_, err = f.restore(t, a.ID)
	wantMatchFound(t, err, b.ID)
	if got := f.prospectRow(t, a.ID); got.Status != ProspectStatusArchived {
		t.Fatalf("failed restore changed the row: %+v", got)
	}
	restored, err := f.restore(t, a.ID, b.ID)
	must(t, err)
	if restored.Status != ProspectStatusActive || restored.Version != archived.Version+1 || !slices.Equal(f.distinctPairs(t)[0][:], []ids.ProspectID{a.ID, b.ID}) {
		t.Fatalf("restored=%+v pairs=%v", restored, f.distinctPairs(t))
	}
	resent, err := f.restore(t, a.ID)
	must(t, err)
	if resent.Version != restored.Version {
		t.Fatalf("restore is not idempotent: %+v", resent)
	}
}

func TestWritesRequireAnActiveProspect(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	p := f.newProspect(t, "甲", nil)
	archived := f.archive(t, p.ID)
	_, err := f.module.UpdateProspect(ctx, UpdateProspectInput{ProspectID: p.ID, ExpectedVersion: archived.Version, AdminID: prospectAdmin, DisplayName: ptr("新")})
	wantKind(t, err, apperr.KindFailedPrecondition)
	_, err = f.module.UpdateProspect(ctx, UpdateProspectInput{ProspectID: p.ID, ExpectedVersion: archived.Version, AdminID: prospectAdmin, Logo: &ProspectImageUpload{StagedToken: "t"}})
	wantKind(t, err, apperr.KindFailedPrecondition)
	_, err = f.module.ConvertProspect(ctx, ConvertProspectInput{ProspectID: p.ID, StoreID: idfixture.Store(1), AdminID: prospectAdmin, ExpectedVersion: archived.Version})
	wantKind(t, err, apperr.KindFailedPrecondition)
	_, err = f.module.Prospect(ctx, ids.New[ids.ProspectID](uuid.NewV7))
	wantKind(t, err, apperr.KindNotFound)
}

func TestMergeUnionsContactsAndRepointsDistinctPairs(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	winner := f.newProspect(t, "贏家", func(in *CreateProspectInput) {
		withContact("w@example.com", "02-1111-1111", "", "")(in)
		in.CategoryIDs = []string{"fruit"}
	})
	loser := f.newProspect(t, "輸家", func(in *CreateProspectInput) {
		in.Contacts = []ContactPoint{
			{Kind: ContactEmail, Value: "W@example.com", Primary: false}, {Kind: ContactEmail, Value: "l@example.com", Primary: true}, {Kind: ContactEmail, Value: "l2@example.com", Primary: false},
			{Kind: ContactPhone, Value: "+886-2-3333-4444", Primary: true}, {Kind: ContactWebsite, Value: "https://www.loser.tw", Primary: true},
		}
		in.CategoryIDs = []string{"fruit", "veg"}
		in.ConfirmedDistinct = []ids.ProspectID{winner.ID}
	})
	other := f.newProspect(t, "旁人", nil)
	third := f.newProspect(t, "第三人", nil)
	for _, pair := range [][2]ids.ProspectID{{winner.ID, other.ID}, {loser.ID, other.ID}, {loser.ID, third.ID}} {
		_, err := f.db.Conn(ctx).Exec(ctx, "INSERT INTO prospect.prospect_distinct_pairs VALUES (LEAST($1::uuid, $2), GREATEST($1::uuid, $2), $3, now())", pair[0], pair[1], prospectAdmin)
		must(t, err)
	}
	merged := f.merge(t, winner.ID, loser.ID)
	want := []string{
		"EMAIL:l2@example.com", "EMAIL:l@example.com", "EMAIL:w@example.com*", "PHONE:+886-2-3333-4444", "PHONE:02-1111-1111*", "WEBSITE:https://www.loser.tw*",
	}
	if merged.ID != winner.ID || merged.Version != winner.Version+1 || !slices.Equal(contactsOf(merged), want) || !slices.Equal(merged.CategoryIDs, []string{"fruit", "veg"}) {
		t.Fatalf("merged=%+v contacts=%v", merged, contactsOf(merged))
	}
	gone := f.prospectRow(t, loser.ID)
	if gone.Status != ProspectStatusArchived || gone.MergedInto == nil || *gone.MergedInto != winner.ID || len(gone.Contacts) != 0 || len(gone.CategoryIDs) != 0 {
		t.Fatalf("loser=%+v", gone)
	}
	if got, want := f.distinctPairs(t), [][2]ids.ProspectID{{winner.ID, other.ID}, {winner.ID, third.ID}}; !slices.Equal(got, want) {
		t.Fatalf("pairs=%v, want %v", got, want)
	}
	_, err := f.module.CreateProspect(ctx, CreateProspectInput{AdminID: prospectAdmin, Fields: ProspectFields{DisplayName: "再匯入", VendorType: VendorBusiness}, Contacts: contactList("L@example.com", "", "", "")})
	wantMatchFound(t, err, winner.ID)
	matches, err := f.module.PreviewProspect(ctx, ProspectPreviewInput{Contacts: contactList("l@example.com", "+886-2-3333-4444", "", "")})
	must(t, err)
	if len(matches) != 1 || matches[0].Prospect.ID != winner.ID || !slices.Equal(matches[0].MatchedOn, []MatchReason{ReasonEmail, ReasonPhone}) {
		t.Fatalf("preview=%+v", matches)
	}
	_, err = f.restore(t, loser.ID)
	wantKind(t, err, apperr.KindFailedPrecondition)
	_, err = f.module.MergeProspects(ctx, f.mergeInput(t, winner.ID, loser.ID))
	wantKind(t, err, apperr.KindFailedPrecondition)
	_, err = f.module.MergeProspects(ctx, MergeProspectsInput{WinnerID: winner.ID, LoserID: winner.ID, AdminID: prospectAdmin, WinnerVersion: 1, LoserVersion: 1})
	wantKind(t, err, apperr.KindInvalidInput)
	updated, err := f.module.UpdateProspect(ctx, UpdateProspectInput{ProspectID: winner.ID, ExpectedVersion: merged.Version, AdminID: prospectAdmin, Contacts: &[]ContactPoint{
		{Kind: ContactEmail, Value: "w@example.com", Primary: true}, {Kind: ContactEmail, Value: "l@example.com", Primary: false}, {Kind: ContactPhone, Value: "02-1111-1111", Primary: true}, {Kind: ContactWebsite, Value: "https://www.loser.tw", Primary: true},
	}})
	must(t, err)
	if got, want := contactsOf(updated), []string{"EMAIL:l@example.com", "EMAIL:w@example.com*", "PHONE:02-1111-1111*", "WEBSITE:https://www.loser.tw*"}; !slices.Equal(got, want) {
		t.Fatalf("after removing the inherited ones: %v", got)
	}
	if got, want := f.matchKeys(t, winner.ID), []string{"DOMAIN:loser.tw", "EMAIL:l@example.com", "EMAIL:w@example.com", "PHONE:0211111111"}; !slices.Equal(got, want) {
		t.Fatalf("keys=%v, want %v", got, want)
	}
}

func TestMergeKeepsExactlyOnePrimaryPerKind(t *testing.T) {
	t.Parallel()
	f := setup(t)
	winner := f.newProspect(t, "贏家", withContact("w@example.com", "", "", ""))
	loser := f.newProspect(t, "輸家", func(in *CreateProspectInput) {
		in.Contacts = []ContactPoint{{Kind: ContactPhone, Value: "02-1", Primary: false}, {Kind: ContactPhone, Value: "02-2", Primary: true}, {Kind: ContactPhone, Value: "02-3", Primary: false}, {Kind: ContactSocial, Value: "https://www.facebook.com/lp", Primary: true}}
	})
	merged := f.merge(t, winner.ID, loser.ID)
	want := []string{"EMAIL:w@example.com*", "PHONE:02-1", "PHONE:02-2*", "PHONE:02-3", "SOCIAL:https://www.facebook.com/lp*"}
	if got := contactsOf(merged); !slices.Equal(got, want) {
		t.Fatalf("contacts=%v, want %v", got, want)
	}
	if n := f.count(t, `SELECT count(*) FROM (SELECT prospect_id, kind FROM prospect.prospect_contacts GROUP BY 1, 2 HAVING count(*) FILTER (WHERE is_primary) <> 1) x`); n != 0 {
		t.Fatalf("%d (prospect, kind) groups without exactly one primary", n)
	}
}

func TestStaleVersionsRejectMergeConvertAndArchiveWithoutWriting(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	winner := f.newProspect(t, "贏家", withContact("w@example.com", "", "", ""))
	loser := f.newProspect(t, "輸家", withContact("l@example.com", "", "", ""))
	_, err := f.module.UpdateProspect(ctx, UpdateProspectInput{ProspectID: loser.ID, ExpectedVersion: loser.Version, AdminID: prospectAdmin, Region: ptr("花蓮")})
	must(t, err)
	in := MergeProspectsInput{WinnerID: winner.ID, LoserID: loser.ID, AdminID: prospectAdmin, WinnerVersion: winner.Version, LoserVersion: loser.Version}
	_, err = f.module.MergeProspects(ctx, in)
	wantKind(t, err, apperr.KindVersionConflict)
	fresh := in
	fresh.LoserVersion = f.prospectRow(t, loser.ID).Version
	fresh.WinnerVersion = winner.Version + 1
	_, err = f.module.MergeProspects(ctx, fresh)
	wantKind(t, err, apperr.KindVersionConflict)
	for _, bad := range []MergeProspectsInput{{WinnerID: winner.ID, LoserID: loser.ID, AdminID: prospectAdmin, WinnerVersion: winner.Version}, {WinnerID: winner.ID, LoserID: loser.ID, AdminID: prospectAdmin, LoserVersion: loser.Version}} {
		_, err = f.module.MergeProspects(ctx, bad)
		wantKind(t, err, apperr.KindInvalidInput)
	}
	_, s := f.open(t)
	_, err = f.module.ConvertProspect(ctx, ConvertProspectInput{ProspectID: loser.ID, StoreID: s.StoreID, AdminID: prospectAdmin, ExpectedVersion: loser.Version})
	wantKind(t, err, apperr.KindVersionConflict)
	_, err = f.module.ConvertProspect(ctx, ConvertProspectInput{ProspectID: loser.ID, StoreID: s.StoreID, AdminID: prospectAdmin})
	wantKind(t, err, apperr.KindInvalidInput)
	_, err = f.module.ArchiveProspect(ctx, ArchiveProspectInput{ProspectID: loser.ID, AdminID: prospectAdmin, ExpectedVersion: loser.Version})
	wantKind(t, err, apperr.KindVersionConflict)
	w, l := f.prospectRow(t, winner.ID), f.prospectRow(t, loser.ID)
	if w.Version != winner.Version || w.Status != ProspectStatusActive || l.Version != loser.Version+1 || l.Status != ProspectStatusActive || l.MergedInto != nil || l.ConvertedStore != nil ||
		!slices.Equal(contactsOf(w), []string{"EMAIL:w@example.com*"}) || !slices.Equal(contactsOf(l), []string{"EMAIL:l@example.com*"}) {
		t.Fatalf("a stale request wrote something: winner=%+v loser=%+v", w, l)
	}
	f.merge(t, winner.ID, loser.ID)
}

func TestConcurrentProspectUpdatesConflict(t *testing.T) {
	t.Parallel()
	f := setup(t)
	p := f.newProspect(t, "甲", nil)
	var wg sync.WaitGroup
	results := make([]error, 2)
	for i := range results {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, results[i] = f.module.UpdateProspect(context.Background(), UpdateProspectInput{
				ProspectID: p.ID, ExpectedVersion: p.Version, AdminID: prospectAdmin, ProductSummary: ptr("摘要 " + strconv.Itoa(i)),
			})
		}()
	}
	wg.Wait()
	ok, conflicts := 0, 0
	for _, err := range results {
		switch {
		case err == nil:
			ok++
		case apperr.KindOf(err) == apperr.KindVersionConflict:
			conflicts++
		}
	}
	if ok != 1 || conflicts != 1 {
		t.Fatalf("results=%v", results)
	}
	if got := f.prospectRow(t, p.ID); got.Version != p.Version+1 {
		t.Fatalf("version=%d", got.Version)
	}
}

func TestMergeTaxIDAndPathCompression(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	empty := f.newProspect(t, "沒統編的贏家", nil)
	withTax := f.newProspect(t, "有統編", func(in *CreateProspectInput) { in.Fields.TaxID = text("22222222") })
	merged, err := f.module.MergeProspects(ctx, f.mergeInput(t, empty.ID, withTax.ID))
	must(t, err)
	if merged.TaxID == nil || *merged.TaxID != "22222222" || merged.Version != empty.Version+1 {
		t.Fatalf("tax id was not carried: %+v", merged)
	}
	if got := f.prospectRow(t, withTax.ID); got.TaxID != nil {
		t.Fatalf("loser kept its tax id: %+v", got)
	}
	has := f.newProspect(t, "贏家有統編", func(in *CreateProspectInput) { in.Fields.TaxID = text("33333333") })
	loserTax := f.newProspect(t, "輸家有統編", func(in *CreateProspectInput) { in.Fields.TaxID = text("44444444") })
	merged, err = f.module.MergeProspects(ctx, f.mergeInput(t, has.ID, loserTax.ID))
	must(t, err)
	if *merged.TaxID != "33333333" {
		t.Fatalf("winner's tax id was overwritten: %+v", merged)
	}
	f.newProspect(t, "拿走 4444", func(in *CreateProspectInput) { in.Fields.TaxID = text("44444444") })
	top := f.newProspect(t, "top", nil)
	mid := f.newProspect(t, "mid", nil)
	absorbed := f.newProspect(t, "absorbed", nil)
	_, err = f.module.MergeProspects(ctx, f.mergeInput(t, mid.ID, absorbed.ID))
	must(t, err)
	_, err = f.module.MergeProspects(ctx, f.mergeInput(t, top.ID, mid.ID))
	must(t, err)
	for _, id := range []ids.ProspectID{mid.ID, absorbed.ID} {
		if got := f.prospectRow(t, id); got.MergedInto == nil || *got.MergedInto != top.ID {
			t.Fatalf("prospect %s merged_into=%v, want %s", id, got.MergedInto, top.ID)
		}
	}
}

func (f *fixture) stageProspectImage(t *testing.T) (string, ids.AssetID) {
	t.Helper()
	return f.stagePublic(t, media.Uploader{AdminID: prospectAdmin})
}

func TestProspectImagesAreConfirmedWithTheProspectAndUseVersion(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	p := f.newProspect(t, "甲", nil)
	oneToken, one := f.stageProspectImage(t)
	coverToken, cover := f.stageProspectImage(t)
	updated, err := f.module.UpdateProspect(ctx, UpdateProspectInput{
		ProspectID: p.ID, ExpectedVersion: p.Version, AdminID: prospectAdmin, ProductSummary: ptr("芒果"),
		Contacts: &[]ContactPoint{{Kind: ContactEmail, Value: "a@example.com", Primary: true}},
		Logo:     &ProspectImageUpload{StagedToken: oneToken, SourceURL: "https://source.example/a"},
		Cover:    &ProspectImageUpload{StagedToken: coverToken},
	})
	must(t, err)
	if updated.Version != p.Version+1 || updated.LogoKey == nil || *updated.LogoKey != f.objectKey(t, one) || *updated.LogoSourceURL != "https://source.example/a" ||
		updated.CoverKey == nil || *updated.CoverKey != f.objectKey(t, cover) || updated.CoverSourceURL != nil || *updated.ProductSummary != "芒果" || len(updated.Contacts) != 1 {
		t.Fatalf("updated=%+v", updated)
	}
	f.wantAsset(t, one, "ACTIVE")
	f.wantAsset(t, cover, "ACTIVE")
	twoToken, two := f.stageProspectImage(t)
	again, err := f.module.UpdateProspect(ctx, UpdateProspectInput{ProspectID: p.ID, ExpectedVersion: updated.Version, AdminID: prospectAdmin, Logo: &ProspectImageUpload{StagedToken: twoToken}})
	must(t, err)
	if again.LogoSourceURL != nil || again.CoverKey == nil || *again.CoverKey != *updated.CoverKey {
		t.Fatalf("again=%+v", again)
	}
	f.wantAsset(t, two, "ACTIVE")
	f.wantAsset(t, one, "DELETING")
	f.wantAsset(t, cover, "ACTIVE")
	_, err = f.module.UpdateProspect(ctx, UpdateProspectInput{ProspectID: p.ID, ExpectedVersion: again.Version, AdminID: prospectAdmin, Logo: &ProspectImageUpload{StagedToken: oneToken}})
	wantKind(t, err, apperr.KindInvalidInput)
}

func TestProspectImageUploadValidation(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	p := f.newProspect(t, "甲", nil)
	for name, up := range map[string]ProspectImageUpload{
		"http":       {StagedToken: "t", SourceURL: "http://source.example/a"},
		"javascript": {StagedToken: "t", SourceURL: "javascript:alert(1)"},
		"沒有主機":       {StagedToken: "t", SourceURL: "https://"},
		"空白的 token":  {StagedToken: "  "},
	} {
		_, err := f.module.UpdateProspect(ctx, UpdateProspectInput{ProspectID: p.ID, ExpectedVersion: p.Version, AdminID: prospectAdmin, Cover: &up})
		if apperr.KindOf(err) != apperr.KindInvalidInput {
			t.Fatalf("%s: err=%v", name, err)
		}
	}
	okToken, ok := f.stageProspectImage(t)
	got, err := f.module.UpdateProspect(ctx, UpdateProspectInput{ProspectID: p.ID, ExpectedVersion: p.Version, AdminID: prospectAdmin, Cover: &ProspectImageUpload{StagedToken: okToken, SourceURL: " https://source.example/b "}})
	must(t, err)
	if got.CoverSourceURL == nil || *got.CoverSourceURL != "https://source.example/b" {
		t.Fatalf("got=%+v", got)
	}
	f.wantAsset(t, ok, "ACTIVE")
}

func TestProspectImagesMustBePublicAssets(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	p := f.newProspect(t, "甲", nil)
	token, asset := f.stageSecure(t, media.Uploader{AdminID: prospectAdmin}, evidencePDF("logo"))
	_, err := f.module.UpdateProspect(ctx, UpdateProspectInput{ProspectID: p.ID, ExpectedVersion: p.Version, AdminID: prospectAdmin, Logo: &ProspectImageUpload{StagedToken: token}})
	wantKind(t, err, apperr.KindInvalidInput)
	f.wantAsset(t, asset, "STAGED")
	if got := f.prospectRow(t, p.ID); got.LogoKey != nil || got.Version != p.Version {
		t.Fatalf("寫入了：%+v", got)
	}
}

func TestRejectedProspectUpdateDoesNotConsumeTheStagedToken(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	taken := f.newProspect(t, "甲", func(in *CreateProspectInput) {
		withContact("taken@example.com", "", "", "")(in)
		in.Fields.TaxID = text("12345678")
	})
	p := f.newProspect(t, "乙", nil)
	logoToken, logoAsset := f.stageProspectImage(t)
	logo := &ProspectImageUpload{StagedToken: logoToken}
	for name, c := range map[string]struct {
		in   UpdateProspectInput
		want apperr.Kind
	}{
		"過期的版本":  {UpdateProspectInput{ExpectedVersion: p.Version + 5}, apperr.KindVersionConflict},
		"不合法的欄位": {UpdateProspectInput{ExpectedVersion: p.Version, DisplayName: ptr("  ")}, apperr.KindInvalidInput},
		"撞到比對鍵":  {UpdateProspectInput{ExpectedVersion: p.Version, Contacts: &[]ContactPoint{{Kind: ContactEmail, Value: "Taken@example.com", Primary: true}}}, apperr.KindFailedPrecondition},
		"撞到統編":   {UpdateProspectInput{ExpectedVersion: p.Version, TaxID: ptr("12345678")}, apperr.KindFailedPrecondition},
	} {
		c.in.ProspectID, c.in.AdminID, c.in.Logo = p.ID, prospectAdmin, logo
		_, err := f.module.UpdateProspect(ctx, c.in)
		wantKind(t, err, c.want)
		if state := f.assetState(t, logoAsset); state != "STAGED" {
			t.Fatalf("%s: token confirmed by a rejected request: %s", name, state)
		}
	}
	if got := f.prospectRow(t, p.ID); got.Version != p.Version || got.LogoKey != nil {
		t.Fatalf("a rejected request wrote: %+v", got)
	}
	updated, err := f.module.UpdateProspect(ctx, UpdateProspectInput{
		ProspectID: p.ID, ExpectedVersion: p.Version, AdminID: prospectAdmin, Logo: logo,
		Contacts: &[]ContactPoint{{Kind: ContactEmail, Value: "Taken@example.com", Primary: true}}, ConfirmedDistinct: []ids.ProspectID{taken.ID},
	})
	must(t, err)
	f.wantAsset(t, logoAsset, "ACTIVE")
	if updated.LogoKey == nil || updated.Version != p.Version+1 || len(updated.Contacts) != 1 {
		t.Fatalf("retry: prospect=%+v", updated)
	}
}

func TestProspectImageWriteLosesToAConcurrentEdit(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	p := f.newProspect(t, "甲", nil)
	token, asset := f.stageProspectImage(t)
	_, err := f.module.UpdateProspect(ctx, UpdateProspectInput{ProspectID: p.ID, ExpectedVersion: p.Version, AdminID: idfixture.Admin(9002), Region: ptr("宜蘭")})
	must(t, err)
	_, err = f.module.UpdateProspect(ctx, UpdateProspectInput{ProspectID: p.ID, ExpectedVersion: p.Version, AdminID: prospectAdmin, ProductSummary: ptr("摘要"), Logo: &ProspectImageUpload{StagedToken: token}})
	wantKind(t, err, apperr.KindVersionConflict)
	got := f.prospectRow(t, p.ID)
	if got.Version != p.Version+1 || got.LogoKey != nil || got.ProductSummary != nil || *got.Region != "宜蘭" {
		t.Fatalf("got=%+v", got)
	}
	f.wantAsset(t, asset, "STAGED")
}

func TestArchiveAndMergeMarkImagesDeleted(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	withImages := func(name string) (Prospect, []ids.AssetID, []string) {
		p := f.newProspect(t, name, nil)
		logoToken, logo := f.stageProspectImage(t)
		coverToken, cover := f.stageProspectImage(t)
		p, err := f.module.UpdateProspect(ctx, UpdateProspectInput{ProspectID: p.ID, ExpectedVersion: p.Version, AdminID: prospectAdmin, Logo: &ProspectImageUpload{StagedToken: logoToken}, Cover: &ProspectImageUpload{StagedToken: coverToken}})
		must(t, err)
		f.wantAsset(t, logo, "ACTIVE")
		f.wantAsset(t, cover, "ACTIVE")
		return p, []ids.AssetID{logo, cover}, []string{logoToken, coverToken}
	}
	archivedSource, archivedAssets, archivedTokens := withImages("封存")
	archived, err := f.module.ArchiveProspect(ctx, ArchiveProspectInput{ProspectID: archivedSource.ID, AdminID: prospectAdmin, ExpectedVersion: archivedSource.Version})
	must(t, err)
	if archived.LogoKey != nil || archived.CoverKey != nil {
		t.Fatalf("archived prospect still points at images: %+v", archived)
	}
	for _, id := range archivedAssets {
		f.wantAsset(t, id, "DELETING")
	}
	newToken, newAsset := f.stageProspectImage(t)
	restored, err := f.restore(t, archived.ID)
	must(t, err)
	changed, err := f.module.UpdateProspect(ctx, UpdateProspectInput{ProspectID: archived.ID, ExpectedVersion: restored.Version, AdminID: prospectAdmin, Logo: &ProspectImageUpload{StagedToken: newToken}})
	must(t, err)
	f.wantAsset(t, newAsset, "ACTIVE")
	_, err = f.module.UpdateProspect(ctx, UpdateProspectInput{ProspectID: archived.ID, ExpectedVersion: changed.Version, AdminID: prospectAdmin, Logo: &ProspectImageUpload{StagedToken: archivedTokens[0]}})
	wantKind(t, err, apperr.KindInvalidInput)
	winner := f.newProspect(t, "贏家", nil)
	loser, loserAssets, _ := withImages("輸家")
	_, err = f.module.MergeProspects(ctx, f.mergeInput(t, winner.ID, loser.ID))
	must(t, err)
	for _, id := range loserAssets {
		f.wantAsset(t, id, "DELETING")
	}
	if got := f.prospectRow(t, loser.ID); got.LogoKey != nil || got.CoverKey != nil {
		t.Fatalf("merged loser still points at images: %+v", got)
	}
}

func TestConvertProspectToStore(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	accountID, s := f.open(t)
	p := f.newProspect(t, "甲", withContact("conv@example.com", "", "", ""))
	converted, err := f.module.ConvertProspect(ctx, ConvertProspectInput{ProspectID: p.ID, StoreID: s.StoreID, AdminID: prospectAdmin, ExpectedVersion: p.Version})
	must(t, err)
	if converted.Status != ProspectStatusConverted || converted.OutreachStatus != OutreachConverted || converted.ConvertedStore == nil || *converted.ConvertedStore != s.StoreID ||
		converted.ConvertedAt == nil || !converted.ConvertedAt.Equal(f.now) || converted.Version != p.Version+1 {
		t.Fatalf("converted=%+v", converted)
	}
	_, other := f.open(t)
	_, err = f.module.ConvertProspect(ctx, ConvertProspectInput{ProspectID: p.ID, StoreID: other.StoreID, AdminID: prospectAdmin, ExpectedVersion: converted.Version})
	wantKind(t, err, apperr.KindFailedPrecondition)
	if got := f.prospectRow(t, p.ID); *got.ConvertedStore != s.StoreID {
		t.Fatalf("second conversion overwrote converted_store_id: %+v", got)
	}
	q := f.newProspect(t, "乙", nil)
	_, err = f.module.ConvertProspect(ctx, ConvertProspectInput{ProspectID: q.ID, StoreID: s.StoreID, AdminID: prospectAdmin, ExpectedVersion: q.Version})
	wantKind(t, err, apperr.KindAlreadyExists)
	_, err = f.module.ConvertProspect(ctx, ConvertProspectInput{ProspectID: q.ID, StoreID: ids.New[ids.StoreID](uuid.NewV7), AdminID: prospectAdmin, ExpectedVersion: q.Version})
	wantKind(t, err, apperr.KindNotFound)
	_, err = sellerfixture.Close(ctx, f.db, f.sellers, accountID)
	must(t, err)
	_, err = f.module.ConvertProspect(ctx, ConvertProspectInput{ProspectID: q.ID, StoreID: s.StoreID, AdminID: prospectAdmin, ExpectedVersion: q.Version})
	wantKind(t, err, apperr.KindNotFound)
	if got := f.prospectRow(t, q.ID); got.Status != ProspectStatusActive {
		t.Fatalf("failed conversion changed the prospect: %+v", got)
	}
	_, err = f.module.ArchiveProspect(ctx, ArchiveProspectInput{ProspectID: p.ID, AdminID: prospectAdmin, ExpectedVersion: converted.Version})
	wantKind(t, err, apperr.KindFailedPrecondition)
	_, err = f.module.CreateProspect(ctx, CreateProspectInput{AdminID: prospectAdmin, Fields: ProspectFields{DisplayName: "丙", VendorType: VendorBusiness}, Contacts: contactList("conv@example.com", "", "", "")})
	wantMatchFound(t, err, p.ID)
}

func TestConcurrentConversionOfOneProspectSucceedsOnce(t *testing.T) {
	t.Parallel()
	f := setup(t)
	_, a := f.open(t)
	_, b := f.open(t)
	p := f.newProspect(t, "甲", nil)
	var wg sync.WaitGroup
	results := make([]error, 2)
	for i, store := range []ids.StoreID{a.StoreID, b.StoreID} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, results[i] = f.module.ConvertProspect(context.Background(), ConvertProspectInput{ProspectID: p.ID, StoreID: store, AdminID: prospectAdmin, ExpectedVersion: p.Version})
		}()
	}
	wg.Wait()
	if (results[0] == nil) == (results[1] == nil) {
		t.Fatalf("results=%v", results)
	}
}

func TestTaxIDMatchesAreKeyedByStoreID(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	insertApplication := func(storeID ids.StoreID, taxID string, status string) { f.insertApplication(t, storeID, taxID, status) }
	accountID, oldStint := f.open(t)
	insertApplication(oldStint.StoreID, "55555555", "DRAFT")
	_, err := sellerfixture.Close(ctx, f.db, f.sellers, accountID)
	must(t, err)
	newStint, err := f.sellers.Apply(ctx, validApply(accountID))
	must(t, err)
	insertApplication(newStint.StoreID, "66666666", "DRAFT")
	_, third := f.open(t)
	insertApplication(third.StoreID, "77777777", "CANCELLED")
	oldOne := f.newProspect(t, "舊 stint 的統編", func(in *CreateProspectInput) { in.Fields.TaxID = text("55555555") })
	newOne := f.newProspect(t, "新 stint 的統編", func(in *CreateProspectInput) { in.Fields.TaxID = text("66666666") })
	thirdOne := f.newProspect(t, "第三家", func(in *CreateProspectInput) { in.Fields.TaxID = text("77777777") })
	f.newProspect(t, "沒有申請", func(in *CreateProspectInput) { in.Fields.TaxID = text("88888888") })
	page, err := f.module.ProspectTaxIDMatches(ctx, 1, nil)
	must(t, err)
	if len(page.Items) != 1 || page.Next == nil {
		t.Fatalf("first page=%+v", page)
	}
	rest, err := f.module.ProspectTaxIDMatches(ctx, 10, page.Next)
	must(t, err)
	all := slices.Concat(page.Items, rest.Items)
	if len(all) != 2 || rest.Next != nil {
		t.Fatalf("matches=%+v", all)
	}
	for i, want := range []struct {
		prospect Prospect
		store    ids.StoreID
		status   seller.KYCStatus
	}{{newOne, newStint.StoreID, seller.KYCStatusDraft}, {thirdOne, third.StoreID, seller.KYCStatusCancelled}} {
		if all[i].Prospect.ID != want.prospect.ID || all[i].StoreID != want.store || all[i].KYCStatus != want.status || *all[i].CompanyName != "測試公司" {
			t.Fatalf("match %d=%+v, want prospect %s store %s", i, all[i], want.prospect.ID, want.store)
		}
	}
	for _, m := range all {
		if m.Prospect.ID == oldOne.ID || m.StoreID == oldStint.StoreID {
			t.Fatalf("matched the closed stint: %+v", m)
		}
	}
	_, err = f.module.ConvertProspect(ctx, ConvertProspectInput{ProspectID: newOne.ID, StoreID: newStint.StoreID, AdminID: prospectAdmin, ExpectedVersion: newOne.Version})
	must(t, err)
	page, err = f.module.ProspectTaxIDMatches(ctx, 10, nil)
	must(t, err)
	if len(page.Items) != 1 || page.Items[0].Prospect.ID != thirdOne.ID {
		t.Fatalf("after conversion=%+v", page.Items)
	}
}

func TestTaxIDMatchesExcludeStoresClaimedByAnotherProspect(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	_, s := f.open(t)
	_, err := f.db.Conn(ctx).Exec(ctx, `INSERT INTO seller.kyc_applications (application_id, store_id, status, seller_type, company_name, tax_id, created_at, updated_at)
		VALUES (gen_random_uuid(), $1, 'DRAFT', 'COMPANY', '測試公司', '55555555', $2, $2)`, s.StoreID, f.now)
	must(t, err)
	byTaxID := f.newProspect(t, "統編對得上", func(in *CreateProspectInput) { in.Fields.TaxID = text("55555555") })
	claimer := f.newProspect(t, "手動認領的", nil)
	page, err := f.module.ProspectTaxIDMatches(ctx, 10, nil)
	must(t, err)
	if len(page.Items) != 1 || page.Items[0].Prospect.ID != byTaxID.ID || page.Items[0].StoreID != s.StoreID {
		t.Fatalf("before the claim: %+v", page.Items)
	}
	_, err = f.module.ConvertProspect(ctx, ConvertProspectInput{ProspectID: claimer.ID, StoreID: s.StoreID, AdminID: prospectAdmin, ExpectedVersion: claimer.Version})
	must(t, err)
	page, err = f.module.ProspectTaxIDMatches(ctx, 10, nil)
	must(t, err)
	if len(page.Items) != 0 {
		t.Fatalf("a store claimed by another prospect is still listed: %+v", page.Items)
	}
}

func TestArchiveIsANoOpOnAnArchivedProspectAndWorksAgainAfterRestore(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	a := f.newProspect(t, "甲", nil)
	got, err := f.module.ArchiveProspect(ctx, ArchiveProspectInput{ProspectID: a.ID, AdminID: prospectAdmin, ExpectedVersion: a.Version})
	must(t, err)
	again, err := f.module.ArchiveProspect(ctx, ArchiveProspectInput{ProspectID: a.ID, AdminID: prospectAdmin, ExpectedVersion: got.Version})
	must(t, err)
	restored, err := f.restore(t, a.ID)
	must(t, err)
	if got.Status != ProspectStatusArchived || again.Version != got.Version {
		t.Fatalf("got=%+v again=%+v", got, again)
	}
	second, err := f.module.ArchiveProspect(ctx, ArchiveProspectInput{ProspectID: a.ID, AdminID: prospectAdmin, ExpectedVersion: restored.Version})
	must(t, err)
	if second.Status != ProspectStatusArchived || second.Version != restored.Version+1 {
		t.Fatalf("second=%+v", second)
	}
}

func TestArchiveAndMergeRollBackWhenTheImagesCannotBeRetired(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	withLogo := func(name string) Prospect {
		p := f.newProspect(t, name, nil)
		token, _ := f.stageProspectImage(t)
		p, err := f.module.UpdateProspect(ctx, UpdateProspectInput{ProspectID: p.ID, ExpectedVersion: p.Version, AdminID: prospectAdmin, Logo: &ProspectImageUpload{StagedToken: token}})
		must(t, err)
		return p
	}
	archived, loser, winner := withLogo("封存"), withLogo("輸家"), f.newProspect(t, "贏家", nil)
	reject := errors.New("reject")
	failing := NewForTest(Ports{DB: f.db, Stores: f.sellers, Media: failingRetire{f.media, reject}, NewID: uuid.NewV7, Now: func() time.Time { return f.now }})
	if _, err := failing.ArchiveProspect(ctx, ArchiveProspectInput{ProspectID: archived.ID, AdminID: prospectAdmin, ExpectedVersion: archived.Version}); !errors.Is(err, reject) {
		t.Fatalf("archive err=%v", err)
	}
	if got := f.prospectRow(t, archived.ID); got.Status != ProspectStatusActive || got.Version != archived.Version || got.LogoKey == nil {
		t.Fatalf("archive survived the rollback: %+v", got)
	}
	if _, err := failing.MergeProspects(ctx, f.mergeInput(t, winner.ID, loser.ID)); !errors.Is(err, reject) {
		t.Fatalf("merge err=%v", err)
	}
	if got := f.prospectRow(t, loser.ID); got.Status != ProspectStatusActive || got.MergedInto != nil {
		t.Fatalf("merge survived the rollback: %+v", got)
	}
	if got := f.prospectRow(t, winner.ID); got.Version != winner.Version {
		t.Fatalf("winner changed: %+v", got)
	}
}

func TestTaxIDMatchesPageAcrossBatches(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	type pair struct {
		prospect ids.ProspectID
		store    ids.StoreID
	}
	var want []pair
	for i := range 9 {
		taxID := fmt.Sprintf("3000000%d", i)
		p := f.newProspect(t, "業者"+strconv.Itoa(i), func(in *CreateProspectInput) { in.Fields.TaxID = text(taxID) })
		stores := 0
		switch i {
		case 0, 7:
			stores = 1
		case 8:
			stores = 3
		}
		for range stores {
			_, s := f.open(t)
			f.insertApplication(t, s.StoreID, taxID, "DRAFT")
			want = append(want, pair{p.ID, s.StoreID})
		}
	}
	for name, c := range map[string]struct{ batch, size int32 }{
		"一批只有一筆":     {1, 50},
		"頁小於同一業者的店數": {2, 2},
		"配對前有整批沒有配對": {2, 1},
		"批次剛好是名單數":   {9, 50},
	} {
		f.module.SetTaxIDBatch(c.batch)
		var got []pair
		var after *TaxIDMatchCursor
		for range 50 {
			page, err := f.module.ProspectTaxIDMatches(ctx, c.size, after)
			must(t, err)
			if len(page.Items) > int(c.size) || (page.Next != nil && len(page.Items) != int(c.size)) {
				t.Fatalf("%s: page=%d next=%+v", name, len(page.Items), page.Next)
			}
			for _, m := range page.Items {
				got = append(got, pair{m.Prospect.ID, m.StoreID})
			}
			if after = page.Next; after == nil {
				break
			}
		}
		if after != nil || !slices.Equal(got, want) {
			t.Fatalf("%s: got=%v want=%v next=%+v", name, got, want, after)
		}
	}
}

func TestProspectReturnsTheMarkedPrimaryContactAsEntered(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	p := f.newProspect(t, "多個 email", func(in *CreateProspectInput) {
		in.Contacts = []ContactPoint{{Kind: ContactEmail, Value: "a@example.com", Primary: false}, {Kind: ContactEmail, Value: "Main@Example.com", Primary: true}, {Kind: ContactEmail, Value: "z@example.com", Primary: false}}
	})
	wantPrimary := func(want string) {
		t.Helper()
		got, err := f.module.Prospect(ctx, p.ID)
		must(t, err)
		var primary []string
		for _, c := range got.Contacts {
			if c.Primary {
				primary = append(primary, c.Value)
			}
		}
		if !slices.Equal(primary, []string{want}) || got.Contacts[0].Value != want {
			t.Fatalf("contacts=%+v", got.Contacts)
		}
	}
	wantPrimary("Main@Example.com")
	_, err := f.module.UpdateProspect(ctx, UpdateProspectInput{ProspectID: p.ID, ExpectedVersion: p.Version, AdminID: prospectAdmin, Contacts: &[]ContactPoint{
		{Kind: ContactEmail, Value: "a@example.com", Primary: false}, {Kind: ContactEmail, Value: "Main@Example.com", Primary: false}, {Kind: ContactEmail, Value: "z@example.com", Primary: true},
	}})
	must(t, err)
	wantPrimary("z@example.com")
	_, err = f.module.Prospect(ctx, ids.New[ids.ProspectID](uuid.NewV7))
	wantKind(t, err, apperr.KindNotFound)
}

func TestListProspectsFiltersAndPaginates(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	var created []ids.ProspectID
	for i := range 5 {
		f.now = f.now.Add(time.Minute)
		p := f.newProspect(t, "業者"+strconv.Itoa(i), func(in *CreateProspectInput) {
			in.Fields.Category = text("水果")
			if i%2 == 0 {
				in.Fields.VendorType = VendorIndividual
				in.Fields.ProductSummary = text("含 100% 與 under_score")
			}
		})
		created = append(created, p.ID)
	}
	f.now = f.now.Add(time.Minute)
	_, err := f.module.ArchiveProspect(ctx, ArchiveProspectInput{ProspectID: created[4], AdminID: prospectAdmin, ExpectedVersion: 1})
	must(t, err)
	var got []ids.ProspectID
	var after *ProspectCursor
	for range 5 {
		page, err := f.module.Prospects(ctx, ProspectListInput{PageSize: 2, After: after})
		must(t, err)
		for _, p := range page.Items {
			got = append(got, p.ID)
		}
		if page.Next == nil {
			break
		}
		after = page.Next
	}
	if want := []ids.ProspectID{created[3], created[2], created[1], created[0]}; !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	archived := ProspectStatusArchived
	page, err := f.module.Prospects(ctx, ProspectListInput{Status: &archived})
	must(t, err)
	if len(page.Items) != 1 || page.Items[0].ID != created[4] {
		t.Fatalf("archived=%+v", page.Items)
	}
	individual := VendorIndividual
	page, err = f.module.Prospects(ctx, ProspectListInput{VendorType: &individual, Category: "水果"})
	must(t, err)
	if len(page.Items) != 2 {
		t.Fatalf("individuals=%d", len(page.Items))
	}
	for keyword, want := range map[string]int{"100%": 2, "under_score": 2, "業者1": 1, "%%": 0, "under_scor_": 0, "不存在": 0} {
		page, err = f.module.Prospects(ctx, ProspectListInput{Keyword: keyword})
		must(t, err)
		if len(page.Items) != want {
			t.Errorf("keyword %q: %d items, want %d", keyword, len(page.Items), want)
		}
	}
	bad := ProspectStatus("DELETED")
	if _, err := f.module.Prospects(ctx, ProspectListInput{Status: &bad}); apperr.KindOf(err) != apperr.KindInvalidInput {
		t.Fatalf("bad status: %v", err)
	}
}

func TestExactlyOnePrimaryContactPerKindIsEnforcedByTheDatabase(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	p := f.newProspect(t, "甲", withContact("a@example.com", "", "", ""))
	exec := func(query string, args ...any) error {
		_, err := f.db.Conn(ctx).Exec(ctx, query, args...)
		return err
	}
	err := exec(`INSERT INTO prospect.prospect_contacts (prospect_id, kind, value, is_primary) VALUES ($1, 'EMAIL', 'b@example.com', true)`, p.ID)
	wantUniqueViolation(t, err, "prospect_contacts_primary")
	var pgErr *pgconn.PgError
	err = exec(`INSERT INTO prospect.prospect_contacts (prospect_id, kind, value, is_primary) VALUES ($1, 'PHONE', '02-1', false)`, p.ID)
	if !errors.As(err, &pgErr) || pgErr.ConstraintName != "prospect_contacts_has_primary" {
		t.Fatalf("a kind with contacts but no primary: %v", err)
	}
	must(t, exec(`INSERT INTO prospect.prospect_contacts (prospect_id, kind, value, is_primary) VALUES ($1, 'EMAIL', 'b@example.com', false)`, p.ID))
	err = exec(`DELETE FROM prospect.prospect_contacts WHERE prospect_id = $1 AND value = 'a@example.com'`, p.ID)
	if !errors.As(err, &pgErr) || pgErr.ConstraintName != "prospect_contacts_has_primary" {
		t.Fatalf("deleting the primary but keeping the others: %v", err)
	}
	must(t, f.db.InTx(ctx, func(ctx context.Context) error {
		if _, err := f.db.Conn(ctx).Exec(ctx, `UPDATE prospect.prospect_contacts SET is_primary = false WHERE prospect_id = $1 AND value = 'a@example.com'`, p.ID); err != nil {
			return err
		}
		_, err := f.db.Conn(ctx).Exec(ctx, `UPDATE prospect.prospect_contacts SET is_primary = true WHERE prospect_id = $1 AND value = 'b@example.com'`, p.ID)
		return err
	}))
	if got := contactsOf(f.prospectRow(t, p.ID)); !slices.Equal(got, []string{"EMAIL:a@example.com", "EMAIL:b@example.com*"}) {
		t.Fatalf("contacts=%v", got)
	}
	other := f.newProspect(t, "乙", nil)
	err = exec(`INSERT INTO prospect.prospect_distinct_pairs VALUES ($1, $2, $3, now())`, other.ID, p.ID, prospectAdmin)
	if !errors.As(err, &pgErr) || pgErr.ConstraintName != "prospect_distinct_pairs_order_check" {
		t.Fatalf("a pair with the larger ID first: %v", err)
	}
}

func TestStaleEtagAfterArchiveMergeAndConvertConflicts(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	version := func(id ids.ProspectID) int64 { return f.prospectRow(t, id).Version }

	a := f.newProspect(t, "封存", nil)
	archiveIn := ArchiveProspectInput{ProspectID: a.ID, AdminID: prospectAdmin, ExpectedVersion: a.Version}
	first, err := f.module.ArchiveProspect(ctx, archiveIn)
	must(t, err)
	_, err = f.module.ArchiveProspect(ctx, archiveIn)
	wantKind(t, err, apperr.KindVersionConflict)
	if version(a.ID) != first.Version {
		t.Fatalf("stale archive wrote: version=%d", version(a.ID))
	}
	same, err := f.module.ArchiveProspect(ctx, ArchiveProspectInput{ProspectID: a.ID, AdminID: prospectAdmin, ExpectedVersion: first.Version})
	must(t, err)
	if same.Version != first.Version {
		t.Fatalf("archive at the current version: %+v", same)
	}
	_, err = f.restore(t, a.ID)
	must(t, err)
	_, err = f.module.ArchiveProspect(ctx, archiveIn)
	wantKind(t, err, apperr.KindVersionConflict)
	if got := f.prospectRow(t, a.ID); got.Status != ProspectStatusActive {
		t.Fatalf("stale archive wrote: %+v", got)
	}

	winner, loser := f.newProspect(t, "贏家", nil), f.newProspect(t, "輸家", nil)
	mergeIn := f.mergeInput(t, winner.ID, loser.ID)
	merged, err := f.module.MergeProspects(ctx, mergeIn)
	must(t, err)
	_, err = f.module.MergeProspects(ctx, mergeIn)
	wantKind(t, err, apperr.KindVersionConflict)
	if version(winner.ID) != merged.Version {
		t.Fatalf("stale merge wrote: version=%d", version(winner.ID))
	}
	_, err = f.module.UpdateProspect(ctx, UpdateProspectInput{ProspectID: winner.ID, ExpectedVersion: merged.Version, AdminID: prospectAdmin, Region: ptr("花蓮")})
	must(t, err)
	_, err = f.module.MergeProspects(ctx, mergeIn)
	wantKind(t, err, apperr.KindVersionConflict)
	other := f.newProspect(t, "別的贏家", nil)
	_, err = f.module.MergeProspects(ctx, MergeProspectsInput{WinnerID: other.ID, LoserID: loser.ID, AdminID: prospectAdmin, WinnerVersion: other.Version, LoserVersion: mergeIn.LoserVersion})
	wantKind(t, err, apperr.KindVersionConflict)
	if version(other.ID) != other.Version {
		t.Fatalf("stale merge wrote: version=%d", version(other.ID))
	}

	_, s := f.open(t)
	_, other2 := f.open(t)
	c := f.newProspect(t, "轉換", nil)
	convertIn := ConvertProspectInput{ProspectID: c.ID, StoreID: s.StoreID, AdminID: prospectAdmin, ExpectedVersion: c.Version}
	converted, err := f.module.ConvertProspect(ctx, convertIn)
	must(t, err)
	_, err = f.module.ConvertProspect(ctx, convertIn)
	wantKind(t, err, apperr.KindVersionConflict)
	if got := f.prospectRow(t, c.ID); got.Version != converted.Version || got.ConvertedStore == nil || *got.ConvertedStore != s.StoreID {
		t.Fatalf("stale convert wrote: %+v", got)
	}
	convertIn.ExpectedVersion = converted.Version
	_, err = f.module.ConvertProspect(ctx, convertIn)
	wantKind(t, err, apperr.KindFailedPrecondition)
	d := f.newProspect(t, "有人先改", nil)
	_, err = f.module.UpdateProspect(ctx, UpdateProspectInput{ProspectID: d.ID, ExpectedVersion: d.Version, AdminID: prospectAdmin, Region: ptr("宜蘭")})
	must(t, err)
	_, err = f.module.ConvertProspect(ctx, ConvertProspectInput{ProspectID: d.ID, StoreID: other2.StoreID, AdminID: prospectAdmin, ExpectedVersion: d.Version})
	wantKind(t, err, apperr.KindVersionConflict)
}

func TestCrossedDistinctConfirmationsDoNotDeadlock(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	for round := range 15 {
		a := f.newProspect(t, "甲"+strconv.Itoa(round), nil)
		b := f.newProspect(t, "乙"+strconv.Itoa(round), nil)
		key := "EMAIL:x" + strconv.Itoa(round) + "@example.com"
		f.insertContact(t, a.ID, "EMAIL", "x"+strconv.Itoa(round)+"@example.com", key, true)
		f.insertContact(t, b.ID, "EMAIL", "X"+strconv.Itoa(round)+"@example.com", key, true)
		var wg sync.WaitGroup
		results := make([]error, 2)
		for i, pair := range [][2]Prospect{{a, b}, {b, a}} {
			wg.Add(1)
			go func() {
				defer wg.Done()
				self, other := f.prospectRow(t, pair[0].ID), pair[1]
				contacts := append(slices.Clone(self.Contacts), ContactPoint{Kind: ContactPhone, Value: "02-" + strconv.Itoa(round+1000) + "-" + map[bool]string{true: "1", false: "2"}[pair[0].ID == a.ID], Primary: true})
				_, results[i] = f.module.UpdateProspect(ctx, UpdateProspectInput{ProspectID: self.ID, ExpectedVersion: self.Version, AdminID: prospectAdmin, Contacts: &contacts, ConfirmedDistinct: []ids.ProspectID{other.ID}})
			}()
		}
		wg.Wait()
		for i, err := range results {
			var pgErr *pgconn.PgError
			if err != nil || errors.As(err, &pgErr) {
				t.Fatalf("round %d side %d: %v", round, i, err)
			}
		}
		if got := f.distinctPairs(t); len(got) != round+1 {
			t.Fatalf("round %d pairs=%v", round, got)
		}
	}
}

func TestArchiveAndMergeClearImageSourceURLs(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	withSources := func(name string) Prospect {
		p := f.newProspect(t, name, nil)
		logoToken, _ := f.stageProspectImage(t)
		coverToken, _ := f.stageProspectImage(t)
		p, err := f.module.UpdateProspect(ctx, UpdateProspectInput{ProspectID: p.ID, ExpectedVersion: p.Version, AdminID: prospectAdmin,
			Logo: &ProspectImageUpload{StagedToken: logoToken, SourceURL: "https://source.example/l"}, Cover: &ProspectImageUpload{StagedToken: coverToken, SourceURL: "https://source.example/c"}})
		must(t, err)
		if p.LogoSourceURL == nil || p.CoverSourceURL == nil {
			t.Fatalf("setup: %+v", p)
		}
		return p
	}
	a := withSources("封存")
	archived := f.archive(t, a.ID)
	if archived.LogoSourceURL != nil || archived.CoverSourceURL != nil || archived.LogoKey != nil {
		t.Fatalf("archived=%+v", archived)
	}
	restored, err := f.restore(t, a.ID)
	must(t, err)
	if restored.LogoSourceURL != nil || restored.CoverSourceURL != nil {
		t.Fatalf("restored=%+v", restored)
	}
	loser := withSources("輸家")
	f.merge(t, f.newProspect(t, "贏家", nil).ID, loser.ID)
	if got := f.prospectRow(t, loser.ID); got.LogoSourceURL != nil || got.CoverSourceURL != nil {
		t.Fatalf("merged loser=%+v", got)
	}
	p := f.newProspect(t, "直接寫", nil)
	_, err = f.db.Conn(ctx).Exec(ctx, "UPDATE prospect.prospects SET cover_source_url = 'https://x.example' WHERE prospect_id = $1", p.ID)
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.ConstraintName != "prospects_source_urls_check" {
		t.Fatalf("a source URL without an image: %v", err)
	}
}

func TestMarkProspectsDistinctDismissesACandidatePair(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	a := f.newProspect(t, "好農場", nil)
	b := f.newProspect(t, "好農場", nil)
	e := f.newProspect(t, "東", withContact("shared@example.com", "", "", ""))
	g := f.newProspect(t, "西", nil)
	f.insertContact(t, g.ID, "EMAIL", "Shared@Example.com", "EMAIL:shared@example.com", true)
	if got, want := f.duplicatePairs(t), [][2]ids.ProspectID{{a.ID, b.ID}, {e.ID, g.ID}}; !slices.Equal(got, want) {
		t.Fatalf("pairs=%v, want %v", got, want)
	}
	mark := func(admin ids.AdminID, x, y ids.ProspectID) error {
		return f.module.MarkProspectsDistinct(ctx, MarkProspectsDistinctInput{FirstID: x, SecondID: y, AdminID: admin})
	}
	must(t, mark(prospectAdmin, b.ID, a.ID))
	must(t, mark(prospectAdmin, e.ID, g.ID))
	if got := f.duplicatePairs(t); len(got) != 0 {
		t.Fatalf("標記之後清單應該是空的：%v", got)
	}
	if got, want := f.distinctPairs(t), [][2]ids.ProspectID{{a.ID, b.ID}, {e.ID, g.ID}}; !slices.Equal(got, want) {
		t.Fatalf("pairs=%v, want %v", got, want)
	}
	var firstAdmin ids.AdminID
	var firstAt time.Time
	row := f.db.Conn(ctx).QueryRow(ctx, "SELECT confirmed_by_admin_id, confirmed_at FROM prospect.prospect_distinct_pairs WHERE low_prospect_id = $1", a.ID)
	must(t, row.Scan(&firstAdmin, &firstAt))
	must(t, mark(idfixture.Admin(9002), a.ID, b.ID))
	var admin2 ids.AdminID
	var at2 time.Time
	row = f.db.Conn(ctx).QueryRow(ctx, "SELECT confirmed_by_admin_id, confirmed_at FROM prospect.prospect_distinct_pairs WHERE low_prospect_id = $1", a.ID)
	must(t, row.Scan(&admin2, &at2))
	if firstAdmin != prospectAdmin || admin2 != firstAdmin || !at2.Equal(firstAt) || len(f.distinctPairs(t)) != 2 {
		t.Fatalf("重送改寫了第一次的紀錄：%s %v → %s %v", firstAdmin, firstAt, admin2, at2)
	}
	if _, err := f.module.UpdateProspect(ctx, UpdateProspectInput{ProspectID: e.ID, ExpectedVersion: e.Version, AdminID: prospectAdmin,
		Contacts: &[]ContactPoint{{Kind: ContactEmail, Value: "shared@example.com", Primary: true}, {Kind: ContactPhone, Value: "02-1111-2222", Primary: true}}}); err != nil {
		t.Fatalf("標記過的配對不該再擋：%v", err)
	}
	before := len(f.distinctPairs(t))
	wantKind(t, mark(prospectAdmin, a.ID, a.ID), apperr.KindInvalidInput)
	wantKind(t, mark(prospectAdmin, a.ID, ids.New[ids.ProspectID](uuid.NewV7)), apperr.KindNotFound)
	wantKind(t, mark(prospectAdmin, ids.ProspectID{}, a.ID), apperr.KindInvalidInput)
	wantKind(t, mark(idfixture.Admin(0), a.ID, e.ID), apperr.KindInvalidInput)
	archived := f.archive(t, g.ID)
	c := f.newProspect(t, "丙", nil)
	wantKind(t, mark(prospectAdmin, c.ID, archived.ID), apperr.KindFailedPrecondition)
	if got := len(f.distinctPairs(t)); got != before {
		t.Fatalf("被拒絕的標記不能寫入：%d → %d", before, got)
	}
}

func wantTaxIDHeld(t *testing.T, err error, kind apperr.Kind, holder ids.ProspectID, message string) {
	t.Helper()
	var ae *apperr.Error
	if !errors.As(err, &ae) || ae.Kind() != kind || ae.Reason != apperr.ReasonProspectTaxIDHeld ||
		ae.Metadata["prospectIds"] != holder.String() || ae.DeveloperMessage() != message {
		t.Fatalf("err=%v (kind=%v reason=%v metadata=%v), want %v PROSPECT_TAX_ID_HELD holder %s %q", err, apperr.KindOf(err), reasonOf(err), metadataOf(err), kind, holder, message)
	}
}

func reasonOf(err error) apperr.Reason {
	var ae *apperr.Error
	if errors.As(err, &ae) {
		return ae.Reason
	}
	return apperr.Reason{}
}

func metadataOf(err error) map[string]string {
	var ae *apperr.Error
	if errors.As(err, &ae) {
		return ae.Metadata
	}
	return nil
}

func (f *fixture) taxIDHolders(t *testing.T) (active, converted Prospect) {
	t.Helper()
	active = f.newProspect(t, "進行中的持有者", func(in *CreateProspectInput) { in.Fields.TaxID = text("12345678") })
	holder := f.newProspect(t, "已入駐的持有者", func(in *CreateProspectInput) { in.Fields.TaxID = text("87654321") })
	_, s := f.open(t)
	converted, err := f.module.ConvertProspect(context.Background(), ConvertProspectInput{ProspectID: holder.ID, StoreID: s.StoreID, AdminID: prospectAdmin, ExpectedVersion: holder.Version})
	must(t, err)
	return active, converted
}

func TestTaxIDHeldCarriesTheReasonHolderAndASentencePerOperationAndHolderStatus(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	active, converted := f.taxIDHolders(t)
	cases := []struct {
		name   string
		holder Prospect
		create string
		update string
		revive string
	}{
		{"進行中的持有者", active,
			"tax id is held by prospect %s", "tax id is held by prospect %s, merge them", "tax id is held by prospect %s, restoring is not needed if it is the same business"},
		{"已入駐的持有者", converted,
			"tax id is held by prospect %s", "tax id is held by converted prospect %s, archive this one if it is the same business", "tax id is held by prospect %s, restoring is not needed if it is the same business"},
	}
	for i, c := range cases {
		taxID := *c.holder.TaxID
		id := c.holder.ID
		_, err := f.module.CreateProspect(ctx, CreateProspectInput{AdminID: prospectAdmin, Fields: ProspectFields{DisplayName: "新的 " + c.name, VendorType: VendorBusiness, TaxID: &taxID}})
		wantTaxIDHeld(t, err, apperr.KindAlreadyExists, id, fmt.Sprintf(c.create, id))

		editing := f.newProspect(t, "修改 "+c.name, nil)
		_, err = f.module.UpdateProspect(ctx, UpdateProspectInput{ProspectID: editing.ID, ExpectedVersion: editing.Version, AdminID: prospectAdmin, TaxID: &taxID})
		wantTaxIDHeld(t, err, apperr.KindFailedPrecondition, id, fmt.Sprintf(c.update, id))
		if got := f.prospectRow(t, editing.ID); got.Version != editing.Version || got.TaxID != nil {
			t.Fatalf("%s: rejected update wrote: %+v", c.name, got)
		}

		reviving := f.newProspect(t, "還原 "+c.name, func(in *CreateProspectInput) { in.Fields.TaxID = text(fmt.Sprintf("0000000%d", i+1)) })
		f.archive(t, reviving.ID)
		_, err = f.db.Conn(ctx).Exec(ctx, `UPDATE prospect.prospects SET tax_id = $2 WHERE prospect_id = $1`, reviving.ID, taxID)
		must(t, err)
		_, err = f.restore(t, reviving.ID, id)
		wantTaxIDHeld(t, err, apperr.KindFailedPrecondition, id, fmt.Sprintf(c.revive, id))
		if got := f.prospectRow(t, reviving.ID); got.Status != ProspectStatusArchived {
			t.Fatalf("%s: rejected restore wrote: %+v", c.name, got)
		}
	}
}

func raceOnTaxID(t *testing.T, f *fixture, taxID string, op func() error) (holder ids.ProspectID, err error) {
	t.Helper()
	ctx := context.Background()
	inserted := make(chan ids.ProspectID)
	release := make(chan struct{})
	holderDone := make(chan error, 1)
	var releaseOnce sync.Once
	releaseHolder := func() { releaseOnce.Do(func() { close(release) }) }
	t.Cleanup(releaseHolder)
	go func() {
		holderDone <- f.db.InTx(ctx, func(ctx context.Context) error {
			if err := store.New(f.db.Conn(ctx)).LockProspectTaxID(ctx, taxID); err != nil {
				return err
			}
			var id ids.ProspectID
			if err := f.db.Conn(ctx).QueryRow(ctx, `INSERT INTO prospect.prospects (prospect_id, display_name, vendor_type, tax_id, created_at, updated_at) VALUES (uuidv7(), '並行的持有者', 'BUSINESS', $1, now(), now()) RETURNING prospect_id`, taxID).Scan(&id); err != nil {
				return err
			}
			inserted <- id
			<-release
			return nil
		})
	}()
	select {
	case holder = <-inserted:
	case err := <-holderDone:
		t.Fatalf("holder transaction: %v", err)
	}
	opDone := make(chan error, 1)
	go func() { opDone <- op() }()
	for f.count(t, `SELECT count(*) FROM pg_stat_activity WHERE wait_event_type = 'Lock' AND datname = current_database()`) == 0 {
		select {
		case err := <-opDone:
			t.Fatalf("op finished before it blocked on the holder: %v", err)
		case <-time.After(5 * time.Millisecond):
		}
	}
	if n := f.count(t, `SELECT count(*) FROM pg_stat_activity WHERE wait_event_type = 'Lock' AND wait_event = 'advisory' AND datname = current_database()`); n != 1 {
		t.Fatalf("op is waiting on something other than the tax ID advisory lock (advisory waiters: %d)", n)
	}
	releaseHolder()
	must(t, <-holderDone)
	return holder, <-opDone
}

func TestConcurrentTaxIDWritesQueueOnTheTaxIDLockAndTheSecondSeesTheHolder(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	t.Run("建立", func(t *testing.T) {
		t.Parallel()
		f := setup(t)
		holder, err := raceOnTaxID(t, f, "11112222", func() error {
			_, err := f.module.CreateProspect(ctx, CreateProspectInput{AdminID: prospectAdmin, Fields: ProspectFields{DisplayName: "建立", VendorType: VendorBusiness, TaxID: text("11112222")}})
			return err
		})
		wantTaxIDHeld(t, err, apperr.KindAlreadyExists, holder, fmt.Sprintf("tax id is held by prospect %s", holder))
		if n := f.count(t, `SELECT count(*) FROM prospect.prospects WHERE display_name = '建立'`); n != 0 {
			t.Fatalf("rejected create left %d rows", n)
		}
	})
	t.Run("修改", func(t *testing.T) {
		t.Parallel()
		f := setup(t)
		p := f.newProspect(t, "修改", nil)
		holder, err := raceOnTaxID(t, f, "11112222", func() error {
			_, err := f.module.UpdateProspect(ctx, UpdateProspectInput{ProspectID: p.ID, ExpectedVersion: p.Version, AdminID: prospectAdmin, TaxID: ptr("11112222")})
			return err
		})
		wantTaxIDHeld(t, err, apperr.KindFailedPrecondition, holder, fmt.Sprintf("tax id is held by prospect %s, merge them", holder))
		if got := f.prospectRow(t, p.ID); got.Version != p.Version || got.TaxID != nil {
			t.Fatalf("rejected update wrote: %+v", got)
		}
	})
	t.Run("還原", func(t *testing.T) {
		t.Parallel()
		f := setup(t)
		p := f.newProspect(t, "還原", func(in *CreateProspectInput) { in.Fields.TaxID = text("11112222") })
		archived := f.archive(t, p.ID)
		holder, err := raceOnTaxID(t, f, "11112222", func() error {
			_, err := f.restore(t, p.ID)
			return err
		})
		wantTaxIDHeld(t, err, apperr.KindFailedPrecondition, holder, fmt.Sprintf("tax id is held by prospect %s, restoring is not needed if it is the same business", holder))
		if got := f.prospectRow(t, p.ID); got.Status != ProspectStatusArchived || got.Version != archived.Version {
			t.Fatalf("rejected restore wrote: %+v", got)
		}
	})
}

func TestProspectsCreatedEarlierSortFirstEvenWithALaterID(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	base := f.now
	create := func(at time.Time, taxID string) Prospect {
		f.now = at
		p := f.newProspect(t, "同名商行", func(in *CreateProspectInput) { in.Fields.TaxID = text(taxID) })
		_, s := f.open(t)
		f.insertApplication(t, s.StoreID, taxID, "DRAFT")
		return p
	}
	later := create(base.Add(2*time.Hour), "40000001")
	earlier := create(base.Add(time.Hour), "40000002")
	earliest := create(base, "40000003")
	if later.ID.Compare(earlier.ID) >= 0 || earlier.ID.Compare(earliest.ID) >= 0 {
		t.Fatalf("ID 應依產生順序遞增：%s %s %s", later.ID, earlier.ID, earliest.ID)
	}
	want := []ids.ProspectID{earliest.ID, earlier.ID, later.ID}

	matches, err := f.module.PreviewProspect(ctx, ProspectPreviewInput{DisplayName: "同名商行"})
	must(t, err)
	var named []ids.ProspectID
	for _, m := range matches {
		named = append(named, m.Prospect.ID)
	}
	if !slices.Equal(named, want) {
		t.Fatalf("preview=%v want=%v", named, want)
	}

	f.module.SetTaxIDBatch(1)
	var taxed []ids.ProspectID
	var after *TaxIDMatchCursor
	for range 5 {
		page, err := f.module.ProspectTaxIDMatches(ctx, 1, after)
		must(t, err)
		for _, m := range page.Items {
			taxed = append(taxed, m.Prospect.ID)
		}
		if after = page.Next; after == nil {
			break
		}
	}
	if !slices.Equal(taxed, want) {
		t.Fatalf("taxID matches=%v want=%v", taxed, want)
	}

	wantPairs := [][2]ids.ProspectID{{earlier.ID, earliest.ID}, {later.ID, earliest.ID}, {later.ID, earlier.ID}}
	if pairs := f.duplicatePairs(t); !slices.Equal(pairs, wantPairs) {
		t.Fatalf("pairs=%v want=%v", pairs, wantPairs)
	}
}
