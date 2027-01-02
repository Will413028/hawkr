//go:build integration

package sellerfixture

import (
	"bytes"
	"context"
	"encoding/base64"
	"image"
	"image/png"
	"io"
	"log/slog"
	"slices"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/media/mediatest"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/postaladdr"
)

func NewSellerAccount(t testing.TB, d *db.DB) ids.AccountID {
	t.Helper()
	ctx := context.Background()
	var id ids.AccountID
	for range 3 {
		if err := d.Conn(ctx).QueryRow(ctx, "INSERT INTO identity.accounts (id, self_entered_email) VALUES ($1, 'seller@example.com') RETURNING id", uuid.NewV7()).Scan(&id); err != nil {
			t.Fatal(err)
		}
	}
	if err := CreateBuyer(ctx, d, id); err != nil {
		t.Fatal(err)
	}
	return id
}

func CreateBuyer(ctx context.Context, d *db.DB, accountID ids.AccountID) error {
	return enrollment(d, time.Now).OnAccountCreated(ctx, AccountCreated(accountID, "賣家"))
}

func enrollment(d *db.DB, now func() time.Time) *buyer.Enrollment {
	return buyer.NewEnrollment(buyer.EnrollmentDeps{DB: d, Now: now, NewID: uuid.NewV7, Logger: discardLogger()})
}

func ValidApply(accountID ids.AccountID) seller.ApplyInput {
	return seller.ApplyInput{
		AccountID: accountID, StoreName: " 範例小農 ", ContactPhone: "+886 912-345-678",
		Address: &postaladdr.Address{RegionCode: "TW", AdministrativeArea: "63000", Locality: "63000050", Lines: []string{"測試路一號"}}, AcceptedAgreements: seller.CurrentApplyAcceptances(),
	}
}

func SetContact(t testing.TB, d *db.DB, storeID ids.StoreID) {
	t.Helper()
	if _, err := d.Conn(context.Background()).Exec(context.Background(),
		"UPDATE seller.stores SET contact_name = '王小明', contact_mobile = '0912345678', support_email = 'owner@example.com' WHERE store_id = $1", storeID); err != nil {
		t.Fatal(err)
	}
}

func NewMediaProbe(t testing.TB, d *db.DB, now func() time.Time) *MediaProbe {
	t.Helper()
	ring, err := media.ParseKeyring("k1:" + base64.StdEncoding.EncodeToString(make([]byte, 32)))
	if err != nil {
		t.Fatal(err)
	}
	return &MediaProbe{Module: media.New(media.Deps{
		DB: d, Jobs: jobs.NewDiscard(), Store: mediatest.NewMemoryStore().ObjectStore(), Keyring: ring, NewID: uuid.NewV7,
		Now: now, Logger: slog.New(slog.DiscardHandler),
	})}
}

type MediaProbe struct {
	*media.Module
	mu          sync.Mutex
	reads       int
	failRead    error
	failConfirm map[string]error
}

func (p *MediaProbe) Confirm(ctx context.Context, uploader media.Uploader, token string, want media.Visibility) (media.ConfirmedAsset, error) {
	p.mu.Lock()
	fail := p.failConfirm[token]
	p.mu.Unlock()
	if fail != nil {
		return media.ConfirmedAsset{}, fail
	}
	return p.Module.Confirm(ctx, uploader, token, want)
}

func (p *MediaProbe) SetFailConfirm(token string, err error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.failConfirm == nil {
		p.failConfirm = map[string]error{}
	}
	p.failConfirm[token] = err
}

func (p *MediaProbe) ReadSecure(ctx context.Context, assetID ids.AssetID) (io.ReadCloser, string, error) {
	p.mu.Lock()
	p.reads++
	fail := p.failRead
	p.mu.Unlock()
	if fail != nil {
		return nil, "", fail
	}
	return p.Module.ReadSecure(ctx, assetID)
}

func (p *MediaProbe) SetFailRead(err error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.failRead = err
}

func (p *MediaProbe) Reads() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.reads
}

func EvidencePDF(name string) []byte { return []byte("%PDF-1.4 " + name) }

func (p *MediaProbe) StagePublic(t testing.TB, d *db.DB, uploader media.Uploader) (string, ids.AssetID) {
	t.Helper()
	var body bytes.Buffer
	if err := png.Encode(&body, image.NewNRGBA(image.Rect(0, 0, 4, 4))); err != nil {
		t.Fatal(err)
	}
	put, err := p.PutPublic(context.Background(), uploader, bytes.NewReader(body.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	return put.Token, AssetIDOfToken(t, d, put.Token)
}

func (p *MediaProbe) StageSecure(t testing.TB, d *db.DB, uploader media.Uploader, data []byte) (string, ids.AssetID) {
	t.Helper()
	put, err := p.PutSecure(context.Background(), uploader, bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	return put.Token, AssetIDOfToken(t, d, put.Token)
}

func AssetIDOfToken(t testing.TB, d *db.DB, token string) ids.AssetID {
	t.Helper()
	var assetID ids.AssetID
	if err := d.Conn(context.Background()).QueryRow(context.Background(),
		"SELECT asset_id FROM media.staged_uploads WHERE token_hash = sha256($1::bytea)", token).Scan(&assetID); err != nil {
		t.Fatal(err)
	}
	return assetID
}

func ActiveEvidenceAssets(t testing.TB, d *db.DB, query string, inquiryID ids.CaseInquiryID) int {
	t.Helper()
	rows, err := d.Conn(context.Background()).Query(context.Background(), query, inquiryID)
	if err != nil {
		t.Fatal(err)
	}
	assetIDs, err := pgx.CollectRows(rows, pgx.RowTo[ids.AssetID])
	if err != nil {
		t.Fatal(err)
	}
	return len(slices.DeleteFunc(assetIDs, func(id ids.AssetID) bool {
		st, err := media.AssetStateOf(context.Background(), d, id)
		if err != nil {
			t.Fatal(err)
		}
		return st != media.AssetActive
	}))
}
