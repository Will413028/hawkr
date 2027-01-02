package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"time"

	"github.com/Will413028/hawkr/backend/internal/assembly"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"

	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation"
	"github.com/Will413028/hawkr/backend/internal/modules/offboarding"
	"github.com/Will413028/hawkr/backend/internal/modules/payment"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/shipping"
	"github.com/Will413028/hawkr/backend/internal/platform/config"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
)

type sellerCommand struct {
	DB       *db.DB
	Bus      *events.Bus
	Jobs     jobs.Enqueuer
	Identity *identity.Module
	Seller   *seller.Module
	Shipping *shipping.Module
	Logger   *slog.Logger

	Resources assembly.CoreResources
}

func openSeller(ctx context.Context, prepare func(*config.Env) error, openStore func(media.StoreConfig) (*media.ObjectStore, error)) (*sellerCommand, error) {
	e := config.NewEnv()
	if prepare != nil {
		if err := prepare(e); err != nil {
			return nil, err
		}
	}
	dbc := dbConfig(e)
	log := newLogger("dev-seed")
	kycMAC := readKYCHashKeys(e)
	paymentProvider := readPayment(e, log)
	registry := readGCIS(e)
	mediaCfg := readMedia(e)
	if err := e.Err(); err != nil {
		return nil, err
	}
	d, err := db.Open(ctx, dbc)
	if err != nil {
		return nil, err
	}
	jc, err := jobs.NewInsertOnly(d, log)
	if err != nil {
		d.Close()
		return nil, err
	}
	mediaStore, keyring, err := openMedia(mediaCfg, openStore)
	if err != nil {
		d.Close()
		return nil, err
	}
	bus := events.NewBus()
	resources := assembly.CoreResources{
		DB: d, Bus: bus, Jobs: jc, Logger: log, Now: time.Now, IdentityNow: time.Now,
		MediaStore: mediaStore, MediaKeyring: keyring, KYCMAC: kycMAC, Registry: registry, Payment: paymentProvider,
	}
	core := assembly.NewCore(resources)
	subscribeRepostQueue(bus, core.RepostQueue)
	subscribeCatalogShippingProfiles(bus, core.Catalog)
	subscribeShippingStoreOpened(bus, core.Shipping)
	subscribeSellerPayout(bus, core.Seller)
	subscribeAppealHolds(bus, moderation.NewAppealHolds(moderation.AppealHoldDeps{Logger: log, Preservation: assembly.NewPreservation(d, time.Now), DB: d, Seller: core.Seller, Now: time.Now}))
	return &sellerCommand{DB: d, Bus: bus, Jobs: jc, Identity: core.Identity, Seller: core.Seller, Shipping: core.Shipping, Logger: log, Resources: resources}, nil
}

func (c *sellerCommand) Close() { c.DB.Close() }

const devSeedUsage = "用法：dev-seed [-check]（只給本機開發；-check 只檢查前提、不寫資料，在 01-account.sql 之前執行）"

func runDevSeed(ctx context.Context, args []string, out io.Writer, openStore func(media.StoreConfig) (*media.ObjectStore, error)) error {
	checkOnly := false
	switch {
	case len(args) == 0:
	case len(args) == 1 && args[0] == "-check":
		checkOnly = true
	default:
		return errors.New(devSeedUsage)
	}
	c, err := openSeller(ctx, requireDevEnvironment, openStore)
	if err != nil {
		return err
	}
	defer c.Close()
	module := c.Seller
	devSeed := moderation.NewDevSeed(c.DB)
	stores := devSeedStores()
	storeIDs := make([]ids.StoreID, 0, len(stores))
	for _, st := range stores {
		storeIDs = append(storeIDs, st.StoreID)
	}
	readSanctions := func(ctx context.Context) (seller.DevSeedSanctions, error) {
		mixed, err := devSeed.MixedAuthorityOrders(ctx, storeIDs)
		if err != nil {
			return seller.DevSeedSanctions{}, err
		}
		measureIDs, err := devSeed.MeasureIDs(ctx, storeIDs)
		return seller.DevSeedSanctions{MixedAuthorityOrders: mixed, MeasureIDs: measureIDs}, err
	}
	checkAll := func() error {
		sanctions, err := readSanctions(ctx)
		if err != nil {
			return err
		}
		err = module.CheckDevSeed(ctx, stores, devSeedAccountIDs, sanctions)
		open, derr := offboarding.NewReader(c.DB).AccountsWithOpenRequest(ctx, devSeedAccountIDs)
		if derr != nil {
			return errors.Join(err, derr)
		}
		if len(open) > 0 {
			derr = fmt.Errorf("01-account.sql 的種子帳號 %v 有還沒完成的刪帳申請（offboarding）：種子不繞過它去還原帳號，也沒有取消申請的 API；請重建本機資料庫", open)
		}
		return errors.Join(err, derr)
	}
	if checkOnly {
		if err := checkAll(); err != nil {
			return err
		}
		_, err = fmt.Fprintln(out, "種子的前提成立：種子帳號名下沒有種子以外的未關閉店家，種子帳號沒有進行中的停權、關閉、等待刪除，也沒有刪帳申請")
		return err
	}
	if err := checkAll(); err != nil {
		return err
	}
	if err := c.DB.InTx(ctx, func(ctx context.Context) error {
		if err := module.LockDevSeedStores(ctx, stores); err != nil {
			return err
		}
		sanctions, err := readSanctions(ctx)
		if err != nil {
			return err
		}
		if err := module.SeedDevStores(ctx, stores, devSeedAccountIDs, sanctions); err != nil {
			return err
		}
		return devSeed.Clear(ctx, storeIDs)
	}); err != nil {
		return err
	}
	ids := make([]ids.StoreID, 0, len(stores))
	for _, st := range stores {
		ids = append(ids, st.StoreID)
	}
	if err := c.Shipping.SeedDevStores(ctx, ids); err != nil {
		return err
	}
	seedFake := payment.NewAutoActiveFake()
	if err := seedPaymentAccounts(ctx, c, seedFake, ids, out); err != nil {
		return err
	}
	if err := seedDevReports(ctx, c, out); err != nil {
		return err
	}
	_, err = fmt.Fprintf(out, "已寫入 %d 家種子店家\n", len(stores))
	return err
}
