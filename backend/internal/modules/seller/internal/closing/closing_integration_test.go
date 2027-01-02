//go:build integration

package closing

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"
	"uuid"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/model"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/migrate"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

var pg *testdb.Server

func TestMain(m *testing.M) { testdb.Main(m, &pg) }

type accounts struct{}

func (accounts) LockAccount(context.Context, ids.AccountID) (bool, error)   { return false, nil }
func (accounts) RemoveRole(context.Context, identity.RemoveRoleInput) error { return nil }
func (accounts) GrantRole(context.Context, identity.GrantRoleInput) error   { return nil }
func (accounts) Account(_ context.Context, id ids.AccountID) (identity.Account, error) {
	return identity.Account{ID: id, Lifecycle: identity.LifecycleActive}, nil
}

type queue struct{ args []river.JobArgs }

func (q *queue) Enqueue(ctx context.Context, args river.JobArgs, _ *river.InsertOpts) error {
	if _, ok := db.TxFrom(ctx); !ok {
		return errors.New("enqueue outside transaction")
	}
	q.args = append(q.args, args)
	return nil
}

type payments struct{ closed []ids.StoreID }

func (p *payments) StoreClosed(ctx context.Context, storeID ids.StoreID, _ time.Time) error {
	if _, ok := db.TxFrom(ctx); !ok {
		return errors.New("store closed outside transaction")
	}
	p.closed = append(p.closed, storeID)
	return nil
}

func (p *payments) StoreReopened(context.Context, ids.StoreID) error {
	return errors.New("unexpected reopening")
}

func TestCloseKeepsTheImagesAndTheirAssets(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	d := pg.NewDB(t, testdb.Migrations(migrate.Module{Name: "seller", Dir: os.DirFS("../../db/migrations")}, migrate.Module{Name: preservation.Schema, Dir: preservation.Migrations()}))
	var accountID = idfixture.Account(900)
	logoAsset, coverAsset := uuid.NewV7(), uuid.NewV7()
	var storeID ids.StoreID
	if err := d.Conn(ctx).QueryRow(ctx, `INSERT INTO seller.stores (store_id, store_code, account_id, store_name, currency, logo_key, logo_asset_id, cover_key, cover_asset_id, created_at, updated_at)
		VALUES (uuidv7(), 2600000001, $1, '小店', 'TWD', 'logo', $2, 'cover', $3, now(), now()) RETURNING store_id`, accountID, logoAsset, coverAsset).Scan(&storeID); err != nil {
		t.Fatal(err)
	}
	jobs := &queue{}
	bus := events.NewBus()
	events.SubscribeNamed(bus, model.StoreClosedMeasureSubscriber, func(context.Context, model.StoreClosed) error { return nil })
	paid := &payments{}
	s := New(Deps{Preservation: preservation.New(preservation.Deps{DB: d, Now: time.Now}), DB: d, Events: bus, Jobs: jobs, Identity: accounts{}, Payment: paid, Now: time.Now})
	if _, err := s.CloseCurrent(ctx, accountID); err != nil {
		t.Fatal(err)
	}
	if err := d.InTx(ctx, func(ctx context.Context) error {
		_, err := s.CloseIfClosing(ctx, storeID)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if len(paid.closed) != 1 || paid.closed[0] != storeID {
		t.Fatalf("payment 收到的關店 = %v，預期 [%s]", paid.closed, storeID)
	}
	var closed struct {
		Status            string
		LogoKey, CoverKey *string
	}
	if err := d.Conn(ctx).QueryRow(ctx, "SELECT status, logo_key, cover_key FROM seller.stores WHERE store_id = $1", storeID).Scan(&closed.Status, &closed.LogoKey, &closed.CoverKey); err != nil {
		t.Fatal(err)
	}
	if closed.Status != "CLOSED" || closed.LogoKey == nil || closed.CoverKey == nil {
		t.Fatalf("關店之後 logo 與封面仍在：%+v", closed)
	}
	var gotLogo, gotCover *uuid.UUID
	if err := d.Conn(ctx).QueryRow(ctx, "SELECT logo_asset_id, cover_asset_id FROM seller.stores WHERE store_id = $1", storeID).Scan(&gotLogo, &gotCover); err != nil {
		t.Fatal(err)
	}
	if gotLogo == nil || *gotLogo != logoAsset || gotCover == nil || *gotCover != coverAsset {
		t.Fatalf("關店不該動圖片的資產：logo=%v cover=%v", gotLogo, gotCover)
	}
}
