package checkout

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"math/big"
	"slices"
	"strconv"
	"time"
	"unicode/utf8"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Will413028/hawkr/backend/internal/modules/cart"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/coupon"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering/internal/orderno"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering/internal/text"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/bizcalendar"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/idempotency"
	"github.com/Will413028/hawkr/backend/internal/platform/phone"
	"github.com/Will413028/hawkr/backend/internal/platform/postaladdr"
	"github.com/Will413028/hawkr/backend/internal/platform/trimtext"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

type Calendar interface {
	Load(ctx context.Context) (*bizcalendar.Calendar, error)
}

type Buyers interface {
	LockActive(ctx context.Context, buyerID int64) error
}

type Stores interface {
	StoreIDsByAccount(ctx context.Context, accountID int64) ([]int64, error)
	QuoteStoreShippingFee(ctx context.Context, storeID int64, lines []seller.ShippingQuoteLine, dest postaladdr.Address) (seller.ShippingQuote, error)
}

type Catalog interface {
	CheckoutSnapshot(ctx context.Context, skuIDs []uuid.UUID) (map[uuid.UUID]catalog.SkuSnapshot, error)
	DeductStock(ctx context.Context, key string, items []catalog.StockItem) error
}

type Cart interface {
	RemovePurchased(ctx context.Context, buyerID int64, purchased []cart.Purchased) error
}

type Coupon interface {
	Quote(ctx context.Context, in coupon.LockInput) (coupon.LockResult, error)
	Lock(ctx context.Context, in coupon.LockInput) (coupon.LockResult, error)
}

type Deps struct {
	DB       *db.DB
	Events   *events.Bus
	Calendar Calendar
	Buyers   Buyers
	Stores   Stores
	Catalog  Catalog
	Cart     Cart
	Coupon   Coupon
	NewID    func() uuid.UUID
	Now      func() time.Time
}

type repo interface {
	GetCheckoutByKey(ctx context.Context, arg store.GetCheckoutByKeyParams) (store.OrderingCheckout, error)
	ListOrdersByCheckoutID(ctx context.Context, checkoutID *uuid.UUID) ([]store.ListOrdersByCheckoutIDRow, error)
	InTx(ctx context.Context, fn func(context.Context) error) error
	InsertCheckout(ctx context.Context, arg store.InsertCheckoutParams) (int64, error)
	InsertOrderWithNo(ctx context.Context, insert func(ctx context.Context, candidateNo string) error) (string, error)
	InsertOrder(ctx context.Context, arg store.InsertOrderParams) error
	InsertOrderShippingProfile(ctx context.Context, arg store.InsertOrderShippingProfileParams) error
	InsertOrderItem(ctx context.Context, arg store.InsertOrderItemParams) error
	PublishOrderPlaced(ctx context.Context, evt model.OrderPlaced) error
}

type pgRepo struct {
	db     *db.DB
	events *events.Bus
}

func (r pgRepo) q(ctx context.Context) *store.Queries { return store.New(r.db.Conn(ctx)) }

func (r pgRepo) GetCheckoutByKey(ctx context.Context, arg store.GetCheckoutByKeyParams) (store.OrderingCheckout, error) {
	return r.q(ctx).GetCheckoutByKey(ctx, arg)
}

func (r pgRepo) ListOrdersByCheckoutID(ctx context.Context, checkoutID *uuid.UUID) ([]store.ListOrdersByCheckoutIDRow, error) {
	return r.q(ctx).ListOrdersByCheckoutID(ctx, checkoutID)
}

func (r pgRepo) InTx(ctx context.Context, fn func(context.Context) error) error {
	return r.db.InTx(ctx, fn)
}

func (r pgRepo) InsertCheckout(ctx context.Context, arg store.InsertCheckoutParams) (int64, error) {
	return r.q(ctx).InsertCheckout(ctx, arg)
}

func (r pgRepo) InsertOrderWithNo(ctx context.Context, insert func(ctx context.Context, candidateNo string) error) (string, error) {
	return orderno.InsertWithOrderNo(ctx, r.db, orderno.DefaultMaxAttempts, orderno.Generate, insert)
}

func (r pgRepo) InsertOrder(ctx context.Context, arg store.InsertOrderParams) error {
	return r.q(ctx).InsertOrder(ctx, arg)
}

func (r pgRepo) InsertOrderShippingProfile(ctx context.Context, arg store.InsertOrderShippingProfileParams) error {
	return r.q(ctx).InsertOrderShippingProfile(ctx, arg)
}

func (r pgRepo) InsertOrderItem(ctx context.Context, arg store.InsertOrderItemParams) error {
	return r.q(ctx).InsertOrderItem(ctx, arg)
}

func (r pgRepo) PublishOrderPlaced(ctx context.Context, evt model.OrderPlaced) error {
	if r.events == nil {
		return nil
	}
	return events.Publish(ctx, r.events, evt)
}

type Service struct {
	d    Deps
	repo repo
}

func New(d Deps) *Service {
	if d.DB == nil {
		panic("ordering/checkout: missing DB")
	}
	return newWithRepo(d, pgRepo{db: d.DB, events: d.Events})
}

func newWithRepo(d Deps, r repo) *Service {
	switch {
	case r == nil:
		panic("ordering/checkout: missing repo")
	case d.Calendar == nil:
		panic("ordering/checkout: missing Calendar")
	case d.Buyers == nil:
		panic("ordering/checkout: missing Buyers")
	case d.Stores == nil:
		panic("ordering/checkout: missing Stores")
	case d.Catalog == nil:
		panic("ordering/checkout: missing Catalog")
	case d.Cart == nil:
		panic("ordering/checkout: missing Cart")
	case d.Coupon == nil:
		panic("ordering/checkout: missing Coupon")
	case d.NewID == nil:
		panic("ordering/checkout: missing NewID")
	case d.Now == nil:
		panic("ordering/checkout: missing Now")
	}
	return &Service{d: d, repo: r}
}

type preparedStore struct {
	storeID       int64
	currency      string
	items         []model.CheckoutItemInput
	snaps         map[uuid.UUID]catalog.SkuSnapshot
	itemsSubtotal int64
	quoteLines    []seller.ShippingQuoteLine
}

func (s *Service) Preview(ctx context.Context, in model.PreviewCheckoutInput) (model.PreviewCheckoutResult, error) {
	l := uitext.LocaleFrom(ctx)
	if in.Owner.BuyerID <= 0 || in.Owner.AccountID <= 0 {
		return model.PreviewCheckoutResult{}, apperr.InvalidInput("buyer and account are required")
	}
	skuIDs, err := validateItems(l, in.Items, model.MaxPreviewCheckoutRequestItems)
	if err != nil {
		return model.PreviewCheckoutResult{}, err
	}
	normDest, err := postaladdr.Normalize(in.Destination, postaladdr.ForShipping(), "destination")
	if err != nil {
		return model.PreviewCheckoutResult{}, err
	}
	selByStore, err := validatePreviewSelections(l, in.StoreSelections)
	if err != nil {
		return model.PreviewCheckoutResult{}, err
	}
	ps, err := s.prepareStore(ctx, l, in.Owner.AccountID, in.Items, skuIDs)
	if err != nil {
		return model.PreviewCheckoutResult{}, err
	}
	for storeID := range selByStore {
		if storeID != ps.storeID {
			return model.PreviewCheckoutResult{}, apperr.InvalidInputOn([]string{"store_selections"}, "%s", text.OrderingStoreSelectionMismatch(l))
		}
	}
	quote, err := s.d.Stores.QuoteStoreShippingFee(ctx, ps.storeID, ps.quoteLines, normDest)
	if err != nil {
		return model.PreviewCheckoutResult{}, err
	}
	if quote.Currency != ps.currency {
		return model.PreviewCheckoutResult{}, apperr.FailedPrecondition("shipping quote currency changed").WithReason(apperr.ReasonCheckoutPriceChanged)
	}
	selectedHandle := selByStore[ps.storeID]
	selectedOpt, err := pickOption(quote.Options, selectedHandle, selectedHandle == "")
	if err != nil {
		return model.PreviewCheckoutResult{}, err
	}
	var discount int64
	if in.VoucherID != nil {
		res, err := s.d.Coupon.Quote(ctx, coupon.LockInput{
			VoucherID:     *in.VoucherID,
			BuyerID:       in.Owner.BuyerID,
			StoreID:       ps.storeID,
			OrderCurrency: ps.currency,
			OrderAmount:   ps.itemsSubtotal,
		})
		if err != nil {
			return model.PreviewCheckoutResult{}, mapCouponError(err)
		}
		discount = res.Discount
	}
	payable := max(0, ps.itemsSubtotal+selectedOpt.Fee-discount)
	itemPreviews := make([]model.CheckoutItemPreview, len(ps.items))
	for i, it := range ps.items {
		snap := ps.snaps[it.SkuID]
		itemPreviews[i] = model.CheckoutItemPreview{
			SkuID:        it.SkuID,
			ProductID:    snap.ProductID,
			ProductTitle: snap.ProductTitle,
			SkuName:      snap.SkuName,
			CoverKey:     snap.CoverKey,
			Quantity:     it.Quantity,
			UnitPrice:    snap.Price,
			LineTotal:    snap.Price * int64(it.Quantity),
		}
	}
	opts := make([]model.CheckoutShippingOption, len(quote.Options))
	for i, o := range quote.Options {
		minDays, maxDays := transitRange(o.Profiles)
		opts[i] = model.CheckoutShippingOption{
			Handle:         o.Handle,
			Name:           o.Name,
			Combined:       o.Combined,
			Fee:            o.Fee,
			TransitDaysMin: minDays,
			TransitDaysMax: maxDays,
		}
	}
	return model.PreviewCheckoutResult{
		Currency: ps.currency,
		Stores: []model.CheckoutStorePreview{{
			StoreID:                      ps.storeID,
			Currency:                     ps.currency,
			Items:                        itemPreviews,
			ItemsSubtotal:                ps.itemsSubtotal,
			ShippingOptions:              opts,
			SelectedShippingOptionHandle: selectedOpt.Handle,
			ShippingFee:                  selectedOpt.Fee,
			DiscountAmount:               discount,
			PayableAmount:                payable,
			HandlingDays:                 quote.HandlingDays,
		}},
		ItemsSubtotal:    ps.itemsSubtotal,
		ShippingFeeTotal: selectedOpt.Fee,
		DiscountTotal:    discount,
		PayableTotal:     payable,
	}, nil
}

func (s *Service) Confirm(ctx context.Context, in model.ConfirmCheckoutInput) (model.ConfirmCheckoutResult, error) {
	l := uitext.LocaleFrom(ctx)
	normIn, skuIDs, selMap, err := normalizeAndValidateConfirm(l, in)
	if err != nil {
		return model.ConfirmCheckoutResult{}, err
	}
	reqHash := hashConfirmRequest(normIn)

	if existing, err := s.repo.GetCheckoutByKey(ctx, store.GetCheckoutByKeyParams{
		BuyerID:        normIn.Owner.BuyerID,
		IdempotencyKey: normIn.IdempotencyKey,
	}); err == nil {
		return s.handleExistingCheckout(ctx, existing, reqHash)
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return model.ConfirmCheckoutResult{}, err
	}

	ps, err := s.prepareStore(ctx, l, normIn.Owner.AccountID, normIn.Items, skuIDs)
	if err != nil {
		return model.ConfirmCheckoutResult{}, err
	}
	sel, ok := selMap[ps.storeID]
	if !ok || len(selMap) != 1 {
		return model.ConfirmCheckoutResult{}, apperr.InvalidInputOn([]string{"store_selections"}, "%s", text.OrderingStoreSelectionMismatch(l))
	}
	quote, _, err := s.quoteAndMatch(ctx, ps, normIn.Destination, sel)
	if err != nil {
		return model.ConfirmCheckoutResult{}, err
	}
	now := s.d.Now().UTC()
	paymentDueAt := now.Add(model.PaymentWindow)
	cal, err := s.d.Calendar.Load(ctx)
	if err != nil {
		return model.ConfirmCheckoutResult{}, err
	}
	if !calendarCovers(cal, paymentDueAt, int(quote.HandlingDays)) {
		return model.ConfirmCheckoutResult{}, apperr.FailedPrecondition("calendar does not cover payment deadline plus handling days").WithReason(apperr.ReasonCheckoutCalendarNotCovered)
	}

	var out model.ConfirmCheckoutResult
	err = s.repo.InTx(ctx, func(ctx context.Context) error {
		checkoutID := s.d.NewID()
		inserted, err := s.repo.InsertCheckout(ctx, store.InsertCheckoutParams{
			ID:             checkoutID,
			BuyerID:        normIn.Owner.BuyerID,
			IdempotencyKey: normIn.IdempotencyKey,
			RequestHash:    reqHash,
			CreatedAt:      now,
		})
		if err != nil {
			return err
		}
		if inserted == 0 {
			existing, err := s.repo.GetCheckoutByKey(ctx, store.GetCheckoutByKeyParams{
				BuyerID:        normIn.Owner.BuyerID,
				IdempotencyKey: normIn.IdempotencyKey,
			})
			if err != nil {
				return err
			}
			out, err = s.handleExistingCheckout(ctx, existing, reqHash)
			return err
		}

		if err := s.d.Buyers.LockActive(ctx, normIn.Owner.BuyerID); err != nil {
			if kind := apperr.KindOf(err); kind == apperr.KindNotFound || kind == apperr.KindFailedPrecondition {
				return apperr.FailedPrecondition("%s", text.OrderingBuyerInactive(l))
			}
			return err
		}

		stockItems := make([]catalog.StockItem, len(ps.items))
		purchased := make([]cart.Purchased, len(ps.items))
		for i, it := range ps.items {
			stockItems[i] = catalog.StockItem{SkuID: it.SkuID, Quantity: it.Quantity}
			purchased[i] = cart.Purchased{SkuID: it.SkuID, Quantity: it.Quantity}
		}
		deductKey := fmt.Sprintf("checkout:%s:store:%d", checkoutID, ps.storeID)
		if err := s.d.Catalog.DeductStock(ctx, deductKey, stockItems); err != nil {
			return s.mapStockError(ctx, l, err)
		}

		psTx, err := s.reverifyStoreInTx(ctx, l, normIn.Items, skuIDs)
		if err != nil {
			return err
		}
		quoteTx, optTx, err := s.quoteAndMatch(ctx, psTx, normIn.Destination, sel)
		if err != nil {
			return err
		}
		if !calendarCovers(cal, paymentDueAt, int(quoteTx.HandlingDays)) {
			return apperr.FailedPrecondition("calendar does not cover payment deadline plus handling days").WithReason(apperr.ReasonCheckoutCalendarNotCovered)
		}

		if err := s.d.Cart.RemovePurchased(ctx, normIn.Owner.BuyerID, purchased); err != nil {
			return err
		}

		orderID := s.d.NewID()
		var created model.CreatedOrder
		orderNo, err := s.repo.InsertOrderWithNo(ctx, func(ctx context.Context, candidateNo string) error {
			var discount int64
			if normIn.VoucherID != nil {
				lockRes, err := s.d.Coupon.Lock(ctx, coupon.LockInput{
					VoucherID:     *normIn.VoucherID,
					BuyerID:       normIn.Owner.BuyerID,
					OrderNo:       candidateNo,
					StoreID:       psTx.storeID,
					OrderCurrency: psTx.currency,
					OrderAmount:   psTx.itemsSubtotal,
				})
				if err != nil {
					return mapCouponError(err)
				}
				discount = lockRes.Discount
			}
			payable := max(0, psTx.itemsSubtotal+optTx.Fee-discount)
			status := model.StatusPendingPayment
			var paidAt, handlingDueAt *time.Time
			if payable == 0 {
				status = model.StatusPaid
				paidAt = &now
				due, ok := handlingDue(cal, now, int(quoteTx.HandlingDays))
				if !ok {
					return apperr.FailedPrecondition("calendar does not cover handling days").WithReason(apperr.ReasonCheckoutCalendarNotCovered)
				}
				handlingDueAt = &due
			}
			created = model.CreatedOrder{
				OrderID:        orderID,
				OrderNo:        candidateNo,
				StoreID:        psTx.storeID,
				Status:         status,
				Currency:       psTx.currency,
				ItemsSubtotal:  psTx.itemsSubtotal,
				ShippingFee:    optTx.Fee,
				DiscountAmount: discount,
				PayableAmount:  payable,
				PaymentDueAt:   paymentDueAt,
			}
			return s.repo.InsertOrder(ctx, store.InsertOrderParams{
				ID:                     orderID,
				SourceKind:             string(model.SourceCatalog),
				CheckoutID:             &checkoutID,
				QuoteAcceptanceID:      nil,
				OrderNo:                candidateNo,
				BuyerID:                normIn.Owner.BuyerID,
				StoreID:                psTx.storeID,
				Status:                 string(status),
				Currency:               psTx.currency,
				ItemsSubtotal:          psTx.itemsSubtotal,
				ShippingFee:            optTx.Fee,
				DiscountAmount:         discount,
				PayableAmount:          payable,
				VoucherID:              normIn.VoucherID,
				ReceiverName:           normIn.ReceiverName,
				ReceiverPhone:          normIn.ReceiverPhone,
				RegionCode:             normIn.Destination.RegionCode,
				PostalCode:             normIn.Destination.PostalCode,
				AdministrativeArea:     normIn.Destination.AdministrativeArea,
				Locality:               normIn.Destination.Locality,
				AddressLine1:           normIn.Destination.Lines[0],
				AddressLine2:           lineTwo(normIn.Destination.Lines),
				BuyerNote:              sel.BuyerNote,
				ShippingOptionHandle:   &optTx.Handle,
				ShippingOptionName:     &optTx.Name,
				ShippingOptionCombined: &optTx.Combined,
				HandlingDays:           quoteTx.HandlingDays,
				PlacedAt:               now,
				PaymentDueAt:           paymentDueAt,
				PaidAt:                 paidAt,
				HandlingDueAt:          handlingDueAt,
			})
		})
		if err != nil {
			return err
		}
		created.OrderNo = orderNo

		for _, pq := range optTx.Profiles {
			freeApplied := pq.FreeShippingRemaining != nil && *pq.FreeShippingRemaining == 0
			if err := s.repo.InsertOrderShippingProfile(ctx, store.InsertOrderShippingProfileParams{
				ID:                  s.d.NewID(),
				OrderID:             orderID,
				ProfileID:           pq.ProfileID,
				ProfileVersion:      pq.ProfileVersion,
				ZoneName:            pq.ZoneName,
				IsRestOfWorld:       pq.IsRestOfWorld,
				OptionID:            pq.OptionID,
				OptionName:          pq.OptionName,
				RateKind:            string(pq.Kind),
				Fee:                 pq.Fee,
				FreeShippingApplied: freeApplied,
				HandlingDays:        pq.HandlingDays,
				TransitDaysMin:      pq.TransitDaysMin,
				TransitDaysMax:      pq.TransitDaysMax,
			}); err != nil {
				return err
			}
		}

		for _, it := range psTx.items {
			snap := psTx.snaps[it.SkuID]
			skuID := it.SkuID
			productID := snap.ProductID
			if err := s.repo.InsertOrderItem(ctx, store.InsertOrderItemParams{
				ID:           s.d.NewID(),
				OrderID:      orderID,
				SkuID:        &skuID,
				ProductID:    &productID,
				ProductTitle: snap.ProductTitle,
				SkuName:      snap.SkuName,
				UnitPrice:    snap.Price,
				Quantity:     pgtype.Numeric{Int: big.NewInt(int64(it.Quantity)), Valid: true},
				Unit:         nil,
				LineTotal:    snap.Price * int64(it.Quantity),
			}); err != nil {
				return err
			}
		}

		if err := s.repo.PublishOrderPlaced(ctx, model.OrderPlaced{
			OrderID:       orderID,
			OrderNo:       orderNo,
			CheckoutID:    &checkoutID,
			BuyerID:       normIn.Owner.BuyerID,
			StoreID:       psTx.storeID,
			Status:        created.Status,
			Currency:      created.Currency,
			PayableAmount: created.PayableAmount,
			PlacedAt:      now,
		}); err != nil {
			return err
		}

		out = model.ConfirmCheckoutResult{
			CheckoutID:   checkoutID,
			Currency:     psTx.currency,
			Orders:       []model.CreatedOrder{created},
			PayableTotal: created.PayableAmount,
		}
		return nil
	})
	if err != nil {
		return model.ConfirmCheckoutResult{}, err
	}
	return out, nil
}

func (s *Service) handleExistingCheckout(ctx context.Context, existing store.OrderingCheckout, reqHash []byte) (model.ConfirmCheckoutResult, error) {
	if !bytes.Equal(existing.RequestHash, reqHash) {
		return model.ConfirmCheckoutResult{}, apperr.FailedPrecondition("idempotency key reused with a different checkout request").WithReason(apperr.ReasonIdempotencyKeyReused)
	}
	checkoutID := existing.ID
	rows, err := s.repo.ListOrdersByCheckoutID(ctx, &checkoutID)
	if err != nil {
		return model.ConfirmCheckoutResult{}, err
	}
	if len(rows) == 0 {
		return model.ConfirmCheckoutResult{}, fmt.Errorf("ordering: checkout %s has no orders", checkoutID)
	}
	orders := make([]model.CreatedOrder, len(rows))
	var payableTotal int64
	currency := rows[0].Currency
	for i, r := range rows {
		orders[i] = model.CreatedOrder{
			OrderID:        r.ID,
			OrderNo:        r.OrderNo,
			StoreID:        r.StoreID,
			Status:         model.Status(r.Status),
			Currency:       r.Currency,
			ItemsSubtotal:  r.ItemsSubtotal,
			ShippingFee:    r.ShippingFee,
			DiscountAmount: r.DiscountAmount,
			PayableAmount:  r.PayableAmount,
			PaymentDueAt:   r.PaymentDueAt,
		}
		payableTotal += r.PayableAmount
	}
	return model.ConfirmCheckoutResult{
		CheckoutID:   checkoutID,
		Currency:     currency,
		Orders:       orders,
		PayableTotal: payableTotal,
	}, nil
}

func (s *Service) prepareStore(ctx context.Context, l uitext.Locale, accountID int64, items []model.CheckoutItemInput, skuIDs []uuid.UUID) (preparedStore, error) {
	ps, err := s.buildPreparedStore(ctx, l, items, skuIDs, true)
	if err != nil {
		return preparedStore{}, err
	}
	ownIDs, err := s.d.Stores.StoreIDsByAccount(ctx, accountID)
	if err != nil {
		return preparedStore{}, err
	}
	if slices.Contains(ownIDs, ps.storeID) {
		return preparedStore{}, apperr.FailedPrecondition("%s", text.OrderingOwnStoreItem(l))
	}
	return ps, nil
}

func (s *Service) reverifyStoreInTx(ctx context.Context, l uitext.Locale, items []model.CheckoutItemInput, skuIDs []uuid.UUID) (preparedStore, error) {
	return s.buildPreparedStore(ctx, l, items, skuIDs, false)
}

func (s *Service) buildPreparedStore(ctx context.Context, l uitext.Locale, items []model.CheckoutItemInput, skuIDs []uuid.UUID, checkStock bool) (preparedStore, error) {
	snaps, err := s.d.Catalog.CheckoutSnapshot(ctx, skuIDs)
	if err != nil {
		return preparedStore{}, err
	}
	var storeID int64
	var currency string
	var subtotal int64
	quoteLines := make([]seller.ShippingQuoteLine, 0, len(items))
	for _, it := range items {
		snap, ok := snaps[it.SkuID]
		if !ok {
			return preparedStore{}, apperr.NotFound("%s", text.OrderingSkuNotFound(l))
		}
		if checkStock {
			if err := checkPurchase(snap, it.Quantity); err != nil {
				return preparedStore{}, err
			}
		} else if snap.Deleted || !snap.Active || snap.Status != catalog.StatusActive {
			return preparedStore{}, apperr.FailedPrecondition("the product is not purchasable").WithReason(apperr.ReasonProductNotPurchasable)
		}
		if it.ExpectedUnitPrice != snap.Price || it.ExpectedCurrency != snap.Currency {
			return preparedStore{}, apperr.FailedPrecondition("checkout item price or currency changed").WithReason(apperr.ReasonCheckoutPriceChanged)
		}
		if storeID == 0 {
			storeID = snap.StoreID
			currency = snap.Currency
		} else {
			if snap.Currency != currency {
				return preparedStore{}, apperr.FailedPrecondition("%s", text.OrderingCurrencyMismatch(l))
			}
			if snap.StoreID != storeID {
				return preparedStore{}, apperr.FailedPrecondition("%s", text.OrderingMultiStoreNotSupported(l))
			}
		}
		lineTotal := snap.Price * int64(it.Quantity)
		subtotal += lineTotal
		quoteLines = append(quoteLines, seller.ShippingQuoteLine{
			ProductID:         snap.ProductID,
			ShippingProfileID: snap.ShippingProfileID,
			Quantity:          it.Quantity,
			Subtotal:          lineTotal,
		})
	}
	return preparedStore{
		storeID:       storeID,
		currency:      currency,
		items:         items,
		snaps:         snaps,
		itemsSubtotal: subtotal,
		quoteLines:    quoteLines,
	}, nil
}

func (s *Service) quoteAndMatch(ctx context.Context, ps preparedStore, dest postaladdr.Address, sel model.ConfirmStoreSelection) (seller.ShippingQuote, seller.ShippingOptionQuote, error) {
	quote, err := s.d.Stores.QuoteStoreShippingFee(ctx, ps.storeID, ps.quoteLines, dest)
	if err != nil {
		return seller.ShippingQuote{}, seller.ShippingOptionQuote{}, err
	}
	if quote.Currency != ps.currency {
		return seller.ShippingQuote{}, seller.ShippingOptionQuote{}, apperr.FailedPrecondition("shipping quote currency changed").WithReason(apperr.ReasonCheckoutPriceChanged)
	}
	opt, err := pickOption(quote.Options, sel.ShippingOptionHandle, false)
	if err != nil {
		return seller.ShippingQuote{}, seller.ShippingOptionQuote{}, err
	}
	if opt.Fee != sel.ExpectedShippingFee || quote.Currency != sel.ExpectedShippingCurrency {
		return seller.ShippingQuote{}, seller.ShippingOptionQuote{}, apperr.FailedPrecondition("shipping fee changed").WithReason(apperr.ReasonCheckoutPriceChanged)
	}
	return quote, opt, nil
}

func (s *Service) mapStockError(ctx context.Context, l uitext.Locale, err error) error {
	switch {
	case errors.Is(err, catalog.ErrSkuNotFound):
		return apperr.NotFound("%s", text.OrderingSkuNotFound(l))
	case errors.Is(err, catalog.ErrProductNotPurchasable):
		return apperr.FailedPrecondition("the product is not purchasable").WithReason(apperr.ReasonProductNotPurchasable)
	}
	var ins *catalog.InsufficientStockError
	if errors.As(err, &ins) {
		snaps, snapErr := s.d.Catalog.CheckoutSnapshot(ctx, []uuid.UUID{ins.SkuID})
		if snapErr == nil {
			if snap, ok := snaps[ins.SkuID]; ok && snap.StockQty <= 0 {
				return apperr.FailedPrecondition("the sku is out of stock").WithReason(apperr.ReasonOutOfStock)
			} else if ok {
				return apperr.FailedPrecondition("the requested quantity exceeds the available stock").
					WithReason(apperr.ReasonInsufficientStock).
					WithMetadata("availableQuantity", strconv.Itoa(int(snap.StockQty)))
			}
		}
		return apperr.FailedPrecondition("the sku is out of stock").WithReason(apperr.ReasonOutOfStock)
	}
	return err
}

func checkPurchase(snap catalog.SkuSnapshot, quantity int32) error {
	p := snap.Purchase(quantity)
	switch p.Status {
	case catalog.PurchaseOK:
		return nil
	case catalog.PurchaseOutOfStock:
		return apperr.FailedPrecondition("the sku is out of stock").WithReason(apperr.ReasonOutOfStock)
	case catalog.PurchaseInsufficientStock:
		return apperr.FailedPrecondition("the requested quantity exceeds the available stock").
			WithReason(apperr.ReasonInsufficientStock).
			WithMetadata("availableQuantity", strconv.Itoa(int(p.Available)))
	case catalog.PurchaseNotPurchasable:
		return apperr.FailedPrecondition("the product is not purchasable").WithReason(apperr.ReasonProductNotPurchasable)
	default:
		return apperr.FailedPrecondition("the product is not purchasable").WithReason(apperr.ReasonProductNotPurchasable)
	}
}

func pickOption(options []seller.ShippingOptionQuote, handle string, allowCheapest bool) (seller.ShippingOptionQuote, error) {
	if len(options) == 0 {
		return seller.ShippingOptionQuote{}, apperr.FailedPrecondition("no shipping options available").WithReason(apperr.ReasonCheckoutPriceChanged)
	}
	if handle == "" && allowCheapest {
		best := options[0]
		for _, o := range options[1:] {
			if o.Fee < best.Fee {
				best = o
			}
		}
		return best, nil
	}
	for _, o := range options {
		if o.Handle == handle {
			return o, nil
		}
	}
	return seller.ShippingOptionQuote{}, apperr.FailedPrecondition("selected shipping option is no longer available").WithReason(apperr.ReasonCheckoutPriceChanged)
}

func transitRange(profiles []seller.ShippingProfileQuote) (int32, int32) {
	if len(profiles) == 0 {
		return 0, 0
	}
	minDays, maxDays := profiles[0].TransitDaysMin, profiles[0].TransitDaysMax
	for _, p := range profiles[1:] {
		minDays = min(minDays, p.TransitDaysMin)
		maxDays = max(maxDays, p.TransitDaysMax)
	}
	return minDays, maxDays
}

func validateItems(l uitext.Locale, items []model.CheckoutItemInput, maxItems int) ([]uuid.UUID, error) {
	if len(items) == 0 || len(items) > maxItems {
		return nil, apperr.InvalidInputOn([]string{"items"}, "%s", text.OrderingItemsInvalid(l, text.OrderingItemsInvalidArgs{Max: maxItems}))
	}
	seen := make(map[uuid.UUID]bool, len(items))
	skuIDs := make([]uuid.UUID, len(items))
	for i, it := range items {
		prefix := apperr.IndexedField("items", i)
		if it.SkuID == uuid.Nil() {
			return nil, apperr.InvalidInputOn([]string{prefix + ".sku_id"}, "%s", text.OrderingSkuNotFound(l))
		}
		if seen[it.SkuID] {
			return nil, apperr.InvalidInputOn([]string{prefix + ".sku_id"}, "%s", text.OrderingItemDuplicate(l))
		}
		seen[it.SkuID] = true
		if it.Quantity < 1 || it.Quantity > model.MaxItemQuantity {
			return nil, apperr.InvalidInputOn([]string{prefix + ".quantity"}, "%s", text.OrderingQuantityInvalid(l, text.OrderingQuantityInvalidArgs{Max: model.MaxItemQuantity}))
		}
		if it.ExpectedUnitPrice < 0 || it.ExpectedCurrency == "" {
			return nil, apperr.InvalidInputOn([]string{prefix + ".expected_unit_price"}, "%s", text.OrderingUnitPriceNegative(l))
		}
		skuIDs[i] = it.SkuID
	}
	return skuIDs, nil
}

func validatePreviewSelections(l uitext.Locale, sels []model.PreviewStoreSelection) (map[int64]string, error) {
	if len(sels) > model.MaxPreviewCheckoutRequestStoreSelections {
		return nil, apperr.InvalidInputOn([]string{"store_selections"}, "%s", text.OrderingStoreSelectionMismatch(l))
	}
	out := make(map[int64]string, len(sels))
	for i, sel := range sels {
		prefix := apperr.IndexedField("store_selections", i)
		if sel.StoreID <= 0 {
			return nil, apperr.InvalidInputOn([]string{prefix + ".store_id"}, "%s", text.OrderingStoreSelectionMismatch(l))
		}
		if _, dup := out[sel.StoreID]; dup {
			return nil, apperr.InvalidInputOn([]string{prefix + ".store_id"}, "%s", text.OrderingStoreSelectionMismatch(l))
		}
		if sel.ShippingOptionHandle != "" && !validShippingHandle(sel.ShippingOptionHandle) {
			return nil, apperr.InvalidInputOn([]string{prefix + ".shipping_option_handle"}, "%s", text.OrderingShippingOptionHandleInvalid(l))
		}
		out[sel.StoreID] = sel.ShippingOptionHandle
	}
	return out, nil
}

func normalizeAndValidateConfirm(l uitext.Locale, in model.ConfirmCheckoutInput) (model.ConfirmCheckoutInput, []uuid.UUID, map[int64]model.ConfirmStoreSelection, error) {
	if in.Owner.BuyerID <= 0 || in.Owner.AccountID <= 0 {
		return model.ConfirmCheckoutInput{}, nil, nil, apperr.InvalidInput("buyer and account are required")
	}
	if n := utf8.RuneCountInString(in.IdempotencyKey); n < 1 || n > model.MaxIdempotencyKeyRunes || trimtext.Trim(in.IdempotencyKey) != in.IdempotencyKey {
		return model.ConfirmCheckoutInput{}, nil, nil, apperr.InvalidInputOn([]string{"idempotency_key"}, "%s", text.OrderingIdempotencyKeyInvalid(l))
	}
	skuIDs, err := validateItems(l, in.Items, model.MaxConfirmCheckoutRequestItems)
	if err != nil {
		return model.ConfirmCheckoutInput{}, nil, nil, err
	}
	in.ReceiverName = trimtext.Trim(in.ReceiverName)
	if n := utf8.RuneCountInString(in.ReceiverName); n < 1 || n > model.MaxReceiverNameRunes {
		return model.ConfirmCheckoutInput{}, nil, nil, apperr.InvalidInputOn([]string{"receiver_name"}, "%s", text.OrderingReceiverNameInvalid(l, text.OrderingReceiverNameInvalidArgs{Max: model.MaxReceiverNameRunes}))
	}
	in.ReceiverPhone = phone.NormalizeToLocal(in.ReceiverPhone)
	if !phone.Valid(in.ReceiverPhone) {
		return model.ConfirmCheckoutInput{}, nil, nil, apperr.InvalidInputOn([]string{"receiver_phone"}, "%s", text.OrderingReceiverPhoneInvalid(l))
	}
	normDest, err := postaladdr.Normalize(in.Destination, postaladdr.ForShipping(), "destination")
	if err != nil {
		return model.ConfirmCheckoutInput{}, nil, nil, err
	}
	in.Destination = normDest
	if len(in.StoreSelections) == 0 || len(in.StoreSelections) > model.MaxConfirmCheckoutRequestStoreSelections {
		return model.ConfirmCheckoutInput{}, nil, nil, apperr.InvalidInputOn([]string{"store_selections"}, "%s", text.OrderingStoreSelectionMismatch(l))
	}
	selMap := make(map[int64]model.ConfirmStoreSelection, len(in.StoreSelections))
	normSels := make([]model.ConfirmStoreSelection, len(in.StoreSelections))
	for i, sel := range in.StoreSelections {
		prefix := apperr.IndexedField("store_selections", i)
		if sel.StoreID <= 0 {
			return model.ConfirmCheckoutInput{}, nil, nil, apperr.InvalidInputOn([]string{prefix + ".store_id"}, "%s", text.OrderingStoreSelectionMismatch(l))
		}
		if _, dup := selMap[sel.StoreID]; dup {
			return model.ConfirmCheckoutInput{}, nil, nil, apperr.InvalidInputOn([]string{prefix + ".store_id"}, "%s", text.OrderingStoreSelectionMismatch(l))
		}
		if !validShippingHandle(sel.ShippingOptionHandle) {
			return model.ConfirmCheckoutInput{}, nil, nil, apperr.InvalidInputOn([]string{prefix + ".shipping_option_handle"}, "%s", text.OrderingShippingOptionHandleInvalid(l))
		}
		if sel.ExpectedShippingFee < 0 || sel.ExpectedShippingCurrency == "" {
			return model.ConfirmCheckoutInput{}, nil, nil, apperr.InvalidInputOn([]string{prefix + ".expected_shipping_fee"}, "%s", text.OrderingShippingFeeNegative(l))
		}
		sel.BuyerNote = trimtext.Trim(sel.BuyerNote)
		if utf8.RuneCountInString(sel.BuyerNote) > model.MaxBuyerNoteRunes {
			return model.ConfirmCheckoutInput{}, nil, nil, apperr.InvalidInputOn([]string{prefix + ".buyer_note"}, "%s", text.OrderingBuyerNoteTooLong(l, text.OrderingBuyerNoteTooLongArgs{Max: model.MaxBuyerNoteRunes}))
		}
		normSels[i] = sel
		selMap[sel.StoreID] = sel
	}
	in.StoreSelections = normSels
	return in, skuIDs, selMap, nil
}

func validShippingHandle(handle string) bool {
	if handle == seller.CombinedOptionHandle {
		return true
	}
	id, err := strconv.ParseInt(handle, 10, 64)
	return err == nil && id >= 1 && strconv.FormatInt(id, 10) == handle
}

func hashConfirmRequest(in model.ConfirmCheckoutInput) []byte {
	h := idempotency.New()
	items := slices.Clone(in.Items)
	slices.SortFunc(items, func(a, b model.CheckoutItemInput) int { return bytes.Compare(a.SkuID[:], b.SkuID[:]) })
	h.Put(strconv.Itoa(len(items)))
	for _, it := range items {
		h.Put(it.SkuID.String(), strconv.Itoa(int(it.Quantity)), strconv.FormatInt(it.ExpectedUnitPrice, 10), it.ExpectedCurrency)
	}
	voucher := ""
	if in.VoucherID != nil {
		voucher = in.VoucherID.String()
	}
	h.Put(voucher, in.ReceiverName, in.ReceiverPhone)
	h.Put(in.Destination.RegionCode, in.Destination.PostalCode, in.Destination.AdministrativeArea, in.Destination.Locality)
	h.Put(strconv.Itoa(len(in.Destination.Lines)))
	for _, line := range in.Destination.Lines {
		h.Put(line)
	}
	sels := slices.Clone(in.StoreSelections)
	slices.SortFunc(sels, func(a, b model.ConfirmStoreSelection) int { return cmp.Compare(a.StoreID, b.StoreID) })
	h.Put(strconv.Itoa(len(sels)))
	for _, sel := range sels {
		h.Put(strconv.FormatInt(sel.StoreID, 10), sel.ShippingOptionHandle, strconv.FormatInt(sel.ExpectedShippingFee, 10), sel.ExpectedShippingCurrency, sel.BuyerNote)
	}
	return h.Sum()
}

var contractCouponReasons = map[coupon.Reason]apperr.Reason{
	coupon.ReasonCampaignNotActive: apperr.ReasonCouponCampaignNotActive,
	coupon.ReasonOutsideWindow:     apperr.ReasonCouponOutsideWindow,
	coupon.ReasonNotEligible:       apperr.ReasonCouponNotEligible,
	coupon.ReasonStoreSuspended:    apperr.ReasonCouponStoreSuspended,
	coupon.ReasonIssueLimitReached: apperr.ReasonCouponIssueLimitReached,
	coupon.ReasonQuotaExceeded:     apperr.ReasonCouponQuotaExceeded,
	coupon.ReasonStoreNotFound:     apperr.ReasonCouponStoreNotFound,
	coupon.ReasonStoreNotPublic:    apperr.ReasonCouponStoreNotPublic,
}

func mapCouponError(err error) error {
	if r := coupon.ReasonOf(err); r != "" {
		return mapCouponReason(r)
	}
	if apperr.KindOf(err) != apperr.KindInternal {
		return apperr.FailedPrecondition("voucher cannot be applied to this checkout").WithReason(apperr.ReasonCheckoutVoucherUnavailable)
	}
	return err
}

func mapCouponReason(r coupon.Reason) error {
	if cr, ok := contractCouponReasons[r]; ok {
		if r == coupon.ReasonStoreNotFound {
			return apperr.NotFound("coupon store not found").WithReason(cr)
		}
		return apperr.FailedPrecondition("coupon cannot be used for this checkout").WithReason(cr)
	}
	return apperr.FailedPrecondition("voucher cannot be applied to this checkout").WithReason(apperr.ReasonCheckoutVoucherUnavailable)
}

func calendarCovers(cal *bizcalendar.Calendar, from time.Time, handlingDays int) bool {
	_, ok := handlingDue(cal, from, handlingDays)
	return ok
}

func handlingDue(cal *bizcalendar.Calendar, from time.Time, handlingDays int) (time.Time, bool) {
	if handlingDays <= 0 {
		_, ok := cal.IsBusinessDay(from)
		return from, ok
	}
	return cal.AddBusinessDays(from, handlingDays)
}

func lineTwo(lines []string) *string {
	if len(lines) < 2 {
		return nil
	}
	return &lines[1]
}
