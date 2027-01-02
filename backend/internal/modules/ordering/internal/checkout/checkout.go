package checkout

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"time"
	"unicode/utf8"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/cart"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/coupon"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering/internal/grouppaid"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering/internal/orderno"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering/internal/text"
	"github.com/Will413028/hawkr/backend/internal/modules/shipping"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/bizcalendar"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/idempotency"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/phone"
	"github.com/Will413028/hawkr/backend/internal/platform/postaladdr"
	"github.com/Will413028/hawkr/backend/internal/platform/trimtext"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

type Calendar interface {
	Load(ctx context.Context) (*bizcalendar.Calendar, error)
}

type Buyers interface {
	LockActive(ctx context.Context, buyerID ids.BuyerID) error
	RequireUnrestricted(ctx context.Context, buyerID ids.BuyerID) error
}

type Stores interface {
	LockOpen(ctx context.Context, storeIDs []ids.StoreID) error
	StoreIDsByAccount(ctx context.Context, accountID ids.AccountID) ([]ids.StoreID, error)
}

type Shipping interface {
	QuoteStoreShippingFee(ctx context.Context, storeID ids.StoreID, lines []shipping.ShippingQuoteLine, dest postaladdr.Address) (shipping.ShippingQuote, error)
}

type Catalog interface {
	CheckoutSnapshot(ctx context.Context, skuIDs []ids.SkuID) (map[ids.SkuID]catalog.SkuSnapshot, error)
	DeductStock(ctx context.Context, key string, items []catalog.StockItem) error
}

type Cart interface {
	RemovePurchased(ctx context.Context, buyerID ids.BuyerID, purchased []cart.Purchased) error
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
	Shipping Shipping
	Catalog  Catalog
	Cart     Cart
	Coupon   Coupon
	Spending Spending
	NewID    func() uuid.UUID
	Now      func() time.Time
}

type Spending interface {
	StoresWithSpending(ctx context.Context, buyerID ids.BuyerID) ([]ids.StoreID, error)
}

type repo interface {
	GetCheckoutByKey(ctx context.Context, arg store.GetCheckoutByKeyParams) (store.OrderingCheckout, error)
	ListOrdersByCheckoutID(ctx context.Context, checkoutID *ids.CheckoutID) ([]store.ListOrdersByCheckoutIDRow, error)
	InTx(ctx context.Context, fn func(context.Context) error) error
	InsertCheckout(ctx context.Context, arg store.InsertCheckoutParams) (int64, error)
	InsertOrdersWithNos(ctx context.Context, count int, insert func(ctx context.Context, candidateNos []string) error) ([]string, error)
	InsertOrder(ctx context.Context, arg store.InsertOrderParams) error
	InsertOrderShippingProfile(ctx context.Context, arg store.InsertOrderShippingProfileParams) error
	InsertOrderItem(ctx context.Context, arg store.InsertOrderItemParams) error
	PublishOrderPlaced(ctx context.Context, evt model.OrderPlaced) error
	PublishSellerOrdersChanged(ctx context.Context, storeID ids.StoreID) error
	PublishCheckoutPaid(ctx context.Context, checkoutID ids.CheckoutID, paidAt time.Time) error
}

type pgRepo struct {
	db     *db.DB
	events *events.Bus
}

func (r pgRepo) q(ctx context.Context) *store.Queries { return store.New(r.db.Conn(ctx)) }

func (r pgRepo) GetCheckoutByKey(ctx context.Context, arg store.GetCheckoutByKeyParams) (store.OrderingCheckout, error) {
	return r.q(ctx).GetCheckoutByKey(ctx, arg)
}

func (r pgRepo) ListOrdersByCheckoutID(ctx context.Context, checkoutID *ids.CheckoutID) ([]store.ListOrdersByCheckoutIDRow, error) {
	return r.q(ctx).ListOrdersByCheckoutID(ctx, checkoutID)
}

func (r pgRepo) InTx(ctx context.Context, fn func(context.Context) error) error {
	return r.db.InTx(ctx, fn)
}

func (r pgRepo) InsertCheckout(ctx context.Context, arg store.InsertCheckoutParams) (int64, error) {
	return r.q(ctx).InsertCheckout(ctx, arg)
}

func (r pgRepo) InsertOrdersWithNos(ctx context.Context, count int, insert func(ctx context.Context, candidateNos []string) error) ([]string, error) {
	return orderno.InsertWithOrderNos(ctx, r.db, orderno.DefaultMaxAttempts, count, orderno.Generate, insert)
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

func (r pgRepo) PublishCheckoutPaid(ctx context.Context, checkoutID ids.CheckoutID, paidAt time.Time) error {
	return grouppaid.Publish(ctx, r.db, r.events, checkoutID, paidAt)
}

func (r pgRepo) PublishSellerOrdersChanged(ctx context.Context, storeID ids.StoreID) error {
	return model.PublishSellerOrdersChanged(ctx, r.events, storeID)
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
	case d.Shipping == nil:
		panic("ordering/checkout: missing Shipping")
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
	storeID       ids.StoreID
	items         []model.CheckoutItemInput
	itemsSubtotal int64
	quoteLines    []shipping.ShippingQuoteLine
}

type preparedCheckout struct {
	currency string
	stores   []preparedStore
	snaps    map[ids.SkuID]catalog.SkuSnapshot
}

func (s *Service) Preview(ctx context.Context, in model.PreviewCheckoutInput) (model.PreviewCheckoutResult, error) {
	l := uitext.LocaleFrom(ctx)
	if in.Owner.BuyerID.IsZero() || in.Owner.AccountID.IsZero() {
		return model.PreviewCheckoutResult{}, apperr.DeveloperOnly(apperr.KindInvalidInput, "buyer and account are required")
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
	prepared, err := s.prepareCheckout(ctx, l, in.Owner.AccountID, in.Items, skuIDs)
	if err != nil {
		return model.PreviewCheckoutResult{}, err
	}
	if !allSelectionsInStores(selByStore, prepared.stores) {
		return model.PreviewCheckoutResult{}, apperr.ForUser(apperr.KindInvalidInput, text.OrderingStoreSelectionMismatch(l)).On("store_selections")
	}
	quotes := make([]shipping.ShippingQuote, len(prepared.stores))
	selectedOpts := make([]shipping.ShippingOptionQuote, len(prepared.stores))
	for i, ps := range prepared.stores {
		quote, err := s.quoteStore(ctx, ps, normDest)
		if err != nil {
			return model.PreviewCheckoutResult{}, err
		}
		if quote.Currency != prepared.currency {
			return model.PreviewCheckoutResult{}, apperr.DeveloperOnly(apperr.KindFailedPrecondition, "shipping quote currency changed").WithReason(apperr.ReasonCheckoutPriceChanged)
		}
		selectedHandle := selByStore[ps.storeID]
		opt, err := pickOption(quote.Options, selectedHandle, selectedHandle == "")
		if err != nil {
			return model.PreviewCheckoutResult{}, err
		}
		quotes[i] = quote
		selectedOpts[i] = opt
	}
	discountByStore := map[ids.StoreID]int64{}
	if in.VoucherID != nil {
		shares := make([]coupon.OrderShare, len(prepared.stores))
		for i, ps := range prepared.stores {
			shares[i] = coupon.OrderShare{
				OrderNo: fmt.Sprintf("preview-%s", ps.storeID),
				StoreID: ps.storeID,
				Amount:  ps.itemsSubtotal,
			}
		}
		var res coupon.LockResult
		err := s.repo.InTx(ctx, func(ctx context.Context) error {
			members, err := s.memberStores(ctx, in.Owner.BuyerID)
			if err != nil {
				return err
			}
			res, err = s.d.Coupon.Quote(ctx, coupon.LockInput{
				VoucherID:     *in.VoucherID,
				BuyerID:       in.Owner.BuyerID,
				LockKey:       "",
				OrderCurrency: prepared.currency,
				Orders:        shares,
				Members:       members,
			})
			return err
		})
		if err != nil {
			return model.PreviewCheckoutResult{}, mapCouponError(err)
		}
		for _, a := range res.Allocated {
			discountByStore[a.StoreID] = a.Discount
		}
	}
	return buildPreviewResult(prepared, quotes, selectedOpts, discountByStore), nil
}

func (s *Service) memberStores(ctx context.Context, buyerID ids.BuyerID) (coupon.MemberStores, error) {
	stores, err := s.d.Spending.StoresWithSpending(ctx, buyerID)
	if err != nil {
		return coupon.MemberStores{}, err
	}
	return coupon.NewMemberStores(buyerID, stores), nil
}

func buildPreviewResult(prepared preparedCheckout, quotes []shipping.ShippingQuote, selectedOpts []shipping.ShippingOptionQuote, discountByStore map[ids.StoreID]int64) model.PreviewCheckoutResult {
	stores := make([]model.CheckoutStorePreview, len(prepared.stores))
	var itemsSubtotal, shippingFeeTotal, discountTotal, payableTotal int64
	for i, ps := range prepared.stores {
		opt := selectedOpts[i]
		discount := discountByStore[ps.storeID]
		payable := max(0, ps.itemsSubtotal+opt.Fee-discount)
		itemPreviews := make([]model.CheckoutItemPreview, len(ps.items))
		for j, it := range ps.items {
			snap := prepared.snaps[it.SkuID]
			itemPreviews[j] = model.CheckoutItemPreview{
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
		opts := make([]model.CheckoutShippingOption, len(quotes[i].Options))
		for j, o := range quotes[i].Options {
			minDays, maxDays := transitRange(o.Profiles)
			opts[j] = model.CheckoutShippingOption{
				Handle:         o.Handle,
				Name:           o.Name,
				Combined:       o.Combined,
				Fee:            o.Fee,
				TransitDaysMin: minDays,
				TransitDaysMax: maxDays,
			}
		}
		stores[i] = model.CheckoutStorePreview{
			StoreID:                      ps.storeID,
			Currency:                     prepared.currency,
			Items:                        itemPreviews,
			ItemsSubtotal:                ps.itemsSubtotal,
			ShippingOptions:              opts,
			SelectedShippingOptionHandle: opt.Handle,
			ShippingFee:                  opt.Fee,
			DiscountAmount:               discount,
			PayableAmount:                payable,
			HandlingDays:                 quotes[i].HandlingDays,
		}
		itemsSubtotal += ps.itemsSubtotal
		shippingFeeTotal += opt.Fee
		discountTotal += discount
		payableTotal += payable
	}
	return model.PreviewCheckoutResult{
		Currency:         prepared.currency,
		Stores:           stores,
		ItemsSubtotal:    itemsSubtotal,
		ShippingFeeTotal: shippingFeeTotal,
		DiscountTotal:    discountTotal,
		PayableTotal:     payableTotal,
	}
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

	prepared, err := s.prepareCheckout(ctx, l, normIn.Owner.AccountID, normIn.Items, skuIDs)
	if err != nil {
		return model.ConfirmCheckoutResult{}, err
	}
	if !exactStoreSelectionMatch(prepared.stores, selMap) {
		return model.ConfirmCheckoutResult{}, apperr.ForUser(apperr.KindInvalidInput, text.OrderingStoreSelectionMismatch(l)).On("store_selections")
	}
	now := s.d.Now().UTC()
	paymentDueAt := now.Add(model.PaymentWindow)
	cal, err := s.d.Calendar.Load(ctx)
	if err != nil {
		return model.ConfirmCheckoutResult{}, err
	}
	var out model.ConfirmCheckoutResult
	err = s.repo.InTx(ctx, func(ctx context.Context) error {
		checkoutID := ids.New[ids.CheckoutID](s.d.NewID)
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
				return apperr.ForUser(apperr.KindFailedPrecondition, text.OrderingBuyerInactive(l))
			}
			return err
		}
		if err := s.d.Buyers.RequireUnrestricted(ctx, normIn.Owner.BuyerID); err != nil {
			return err
		}

		storeIDs := make([]ids.StoreID, len(prepared.stores))
		for i, ps := range prepared.stores {
			storeIDs[i] = ps.storeID
		}
		if err := s.d.Stores.LockOpen(ctx, storeIDs); err != nil {
			if kind := apperr.KindOf(err); kind == apperr.KindNotFound || kind == apperr.KindFailedPrecondition {
				return apperr.DeveloperOnly(apperr.KindFailedPrecondition, "the product is not purchasable").WithReason(apperr.ReasonProductNotPurchasable)
			}
			return err
		}

		purchased := make([]cart.Purchased, 0, len(normIn.Items))
		for _, ps := range prepared.stores {
			stockItems := make([]catalog.StockItem, len(ps.items))
			for i, it := range ps.items {
				stockItems[i] = catalog.StockItem{SkuID: it.SkuID, Quantity: it.Quantity}
				purchased = append(purchased, cart.Purchased{SkuID: it.SkuID, Quantity: it.Quantity})
			}
			deductKey := model.StockDeductionKey(checkoutID, ps.storeID)
			if err := s.d.Catalog.DeductStock(ctx, deductKey, stockItems); err != nil {
				return s.mapStockError(ctx, l, err)
			}
		}

		preparedTx, err := s.reverifyCheckoutInTx(ctx, l, normIn.Items, skuIDs)
		if err != nil {
			return err
		}
		if preparedTx.currency != prepared.currency || !exactStoreSelectionMatch(preparedTx.stores, selMap) {
			return apperr.DeveloperOnly(apperr.KindFailedPrecondition, "checkout store or currency changed").WithReason(apperr.ReasonCheckoutPriceChanged)
		}
		quotesTx, optsTx, maxHandlingDays, maxTransitDays, err := s.quoteAllAndMatch(ctx, preparedTx.currency, preparedTx.stores, normIn.Destination, selMap)
		if err != nil {
			return err
		}
		if !calendarCovers(cal, paymentDueAt, int(maxHandlingDays), int(maxTransitDays)) {
			return apperr.DeveloperOnly(apperr.KindFailedPrecondition, "calendar does not cover payment deadline plus handling days").WithReason(apperr.ReasonCheckoutCalendarNotCovered)
		}

		if err := s.d.Cart.RemovePurchased(ctx, normIn.Owner.BuyerID, purchased); err != nil {
			return err
		}

		orderIDs := make([]ids.OrderID, len(preparedTx.stores))
		for i := range orderIDs {
			orderIDs[i] = ids.New[ids.OrderID](s.d.NewID)
		}
		var createdOrders []model.CreatedOrder
		orderNos, err := s.repo.InsertOrdersWithNos(ctx, len(preparedTx.stores), func(ctx context.Context, candidateNos []string) error {
			discountByStore := map[ids.StoreID]int64{}
			allocatedStore := map[ids.StoreID]bool{}
			if normIn.VoucherID != nil {
				shares := make([]coupon.OrderShare, len(preparedTx.stores))
				for i, psTx := range preparedTx.stores {
					shares[i] = coupon.OrderShare{
						OrderNo: candidateNos[i],
						StoreID: psTx.storeID,
						Amount:  psTx.itemsSubtotal,
					}
				}
				members, err := s.memberStores(ctx, normIn.Owner.BuyerID)
				if err != nil {
					return err
				}
				lockRes, err := s.d.Coupon.Lock(ctx, coupon.LockInput{
					VoucherID:     *normIn.VoucherID,
					BuyerID:       normIn.Owner.BuyerID,
					LockKey:       "checkout:" + checkoutID.String(),
					OrderCurrency: preparedTx.currency,
					Orders:        shares,
					Members:       members,
				})
				if err != nil {
					return mapCouponError(err)
				}
				for _, a := range lockRes.Allocated {
					discountByStore[a.StoreID] = a.Discount
					allocatedStore[a.StoreID] = true
				}
			}

			createdOrders = make([]model.CreatedOrder, len(preparedTx.stores))
			for i, psTx := range preparedTx.stores {
				optTx := optsTx[i]
				quoteTx := quotesTx[i]
				sel := selMap[psTx.storeID]
				discount := discountByStore[psTx.storeID]
				var orderVoucherID *ids.VoucherID
				if allocatedStore[psTx.storeID] {
					orderVoucherID = normIn.VoucherID
				}
				payable := max(0, psTx.itemsSubtotal+optTx.Fee-discount)
				status, paidAt, handlingDueAt, err := initialState(cal, now, payable, quoteTx.HandlingDays)
				if err != nil {
					return err
				}
				created := model.CreatedOrder{
					OrderID:        orderIDs[i],
					OrderNo:        candidateNos[i],
					StoreID:        psTx.storeID,
					Status:         status,
					Currency:       preparedTx.currency,
					ItemsSubtotal:  psTx.itemsSubtotal,
					ShippingFee:    optTx.Fee,
					DiscountAmount: discount,
					PayableAmount:  payable,
					PaymentDueAt:   paymentDueAt,
				}
				if err := s.repo.InsertOrder(ctx, store.InsertOrderParams{
					ID:                     orderIDs[i],
					SourceKind:             string(model.SourceCatalog),
					CheckoutID:             &checkoutID,
					QuoteAcceptanceID:      nil,
					OrderNo:                candidateNos[i],
					BuyerID:                normIn.Owner.BuyerID,
					StoreID:                psTx.storeID,
					Status:                 string(status),
					Currency:               preparedTx.currency,
					ItemsSubtotal:          psTx.itemsSubtotal,
					ShippingFee:            optTx.Fee,
					DiscountAmount:         discount,
					PayableAmount:          payable,
					VoucherID:              orderVoucherID,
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
				}); err != nil {
					return err
				}
				createdOrders[i] = created
			}
			return nil
		})
		if err != nil {
			return err
		}

		var payableTotal int64
		for i, psTx := range preparedTx.stores {
			createdOrders[i].OrderNo = orderNos[i]
			if err := s.insertStoreOrderChildren(ctx, orderIDs[i], psTx.items, preparedTx.snaps, optsTx[i].Profiles); err != nil {
				return err
			}
			if err := s.repo.PublishOrderPlaced(ctx, model.OrderPlaced{
				OrderID:       orderIDs[i],
				OrderNo:       orderNos[i],
				CheckoutID:    &checkoutID,
				BuyerID:       normIn.Owner.BuyerID,
				StoreID:       psTx.storeID,
				Status:        createdOrders[i].Status,
				Currency:      createdOrders[i].Currency,
				PayableAmount: createdOrders[i].PayableAmount,
				PlacedAt:      now,
			}); err != nil {
				return err
			}
			payableTotal += createdOrders[i].PayableAmount
		}
		anyPaid := false
		for i, psTx := range preparedTx.stores {
			if createdOrders[i].Status != model.StatusPaid {
				continue
			}
			anyPaid = true
			if err := s.repo.PublishSellerOrdersChanged(ctx, psTx.storeID); err != nil {
				return err
			}
		}
		if anyPaid {
			if err := s.repo.PublishCheckoutPaid(ctx, checkoutID, now); err != nil {
				return err
			}
		}

		out = model.ConfirmCheckoutResult{
			CheckoutID:   checkoutID,
			Currency:     preparedTx.currency,
			Orders:       createdOrders,
			PayableTotal: payableTotal,
		}
		return nil
	})
	if err != nil {
		return model.ConfirmCheckoutResult{}, err
	}
	return out, nil
}

func (s *Service) insertStoreOrderChildren(ctx context.Context, orderID ids.OrderID, items []model.CheckoutItemInput, snaps map[ids.SkuID]catalog.SkuSnapshot, profiles []shipping.ShippingProfileQuote) error {
	for _, pq := range profiles {
		freeApplied := pq.FreeShippingRemaining != nil && *pq.FreeShippingRemaining == 0
		if err := s.repo.InsertOrderShippingProfile(ctx, store.InsertOrderShippingProfileParams{
			ID:                  ids.New[ids.OrderShippingProfileID](s.d.NewID),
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
	for _, it := range items {
		snap := snaps[it.SkuID]
		skuID := it.SkuID
		productID := snap.ProductID
		unitPrice := snap.Price
		if err := s.repo.InsertOrderItem(ctx, store.InsertOrderItemParams{
			ID:           ids.New[ids.OrderItemID](s.d.NewID),
			OrderID:      orderID,
			SkuID:        &skuID,
			ProductID:    &productID,
			ProductTitle: snap.ProductTitle,
			SkuName:      snap.SkuName,
			UnitPrice:    &unitPrice,
			Quantity:     it.Quantity,
			Unit:         nil,
			LineTotal:    snap.Price * int64(it.Quantity),
		}); err != nil {
			return err
		}
	}
	return nil
}

func allSelectionsInStores(selByStore map[ids.StoreID]string, stores []preparedStore) bool {
	set := make(map[ids.StoreID]bool, len(stores))
	for _, ps := range stores {
		set[ps.storeID] = true
	}
	for storeID := range selByStore {
		if !set[storeID] {
			return false
		}
	}
	return true
}

func exactStoreSelectionMatch(stores []preparedStore, selMap map[ids.StoreID]model.ConfirmStoreSelection) bool {
	if len(stores) != len(selMap) {
		return false
	}
	for _, ps := range stores {
		if _, ok := selMap[ps.storeID]; !ok {
			return false
		}
	}
	return true
}

func (s *Service) quoteAllAndMatch(ctx context.Context, currency string, stores []preparedStore, dest postaladdr.Address, selMap map[ids.StoreID]model.ConfirmStoreSelection) ([]shipping.ShippingQuote, []shipping.ShippingOptionQuote, int32, int32, error) {
	quotes := make([]shipping.ShippingQuote, len(stores))
	opts := make([]shipping.ShippingOptionQuote, len(stores))
	var maxHandlingDays, maxTransitDays int32
	for i, ps := range stores {
		q, opt, err := s.quoteAndMatch(ctx, currency, ps, dest, selMap[ps.storeID])
		if err != nil {
			return nil, nil, 0, 0, err
		}
		quotes[i] = q
		opts[i] = opt
		if q.HandlingDays > maxHandlingDays {
			maxHandlingDays = q.HandlingDays
		}
		_, transitMax := transitRange(opt.Profiles)
		maxTransitDays = max(maxTransitDays, transitMax)
	}
	return quotes, opts, maxHandlingDays, maxTransitDays, nil
}

func (s *Service) handleExistingCheckout(ctx context.Context, existing store.OrderingCheckout, reqHash []byte) (model.ConfirmCheckoutResult, error) {
	if !bytes.Equal(existing.RequestHash, reqHash) {
		return model.ConfirmCheckoutResult{}, apperr.DeveloperOnly(apperr.KindFailedPrecondition, "idempotency key reused with a different checkout request").WithReason(apperr.ReasonIdempotencyKeyReused)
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

func (s *Service) prepareCheckout(ctx context.Context, l uitext.Locale, accountID ids.AccountID, items []model.CheckoutItemInput, skuIDs []ids.SkuID) (preparedCheckout, error) {
	pc, err := s.buildPreparedCheckout(ctx, l, items, skuIDs, true)
	if err != nil {
		return preparedCheckout{}, err
	}
	ownIDs, err := s.d.Stores.StoreIDsByAccount(ctx, accountID)
	if err != nil {
		return preparedCheckout{}, err
	}
	for _, ps := range pc.stores {
		if slices.Contains(ownIDs, ps.storeID) {
			return preparedCheckout{}, apperr.ForUser(apperr.KindFailedPrecondition, text.OrderingOwnStoreItem(l))
		}
	}
	return pc, nil
}

func (s *Service) reverifyCheckoutInTx(ctx context.Context, l uitext.Locale, items []model.CheckoutItemInput, skuIDs []ids.SkuID) (preparedCheckout, error) {
	return s.buildPreparedCheckout(ctx, l, items, skuIDs, false)
}

func (s *Service) buildPreparedCheckout(ctx context.Context, l uitext.Locale, items []model.CheckoutItemInput, skuIDs []ids.SkuID, checkStock bool) (preparedCheckout, error) {
	snaps, err := s.d.Catalog.CheckoutSnapshot(ctx, skuIDs)
	if err != nil {
		return preparedCheckout{}, err
	}
	var currency string
	byStore := map[ids.StoreID]*preparedStore{}
	for _, it := range items {
		snap, ok := snaps[it.SkuID]
		if !ok {
			return preparedCheckout{}, apperr.ForUser(apperr.KindNotFound, text.OrderingSkuNotFound(l))
		}
		if checkStock {
			if err := checkPurchase(snap, it.Quantity); err != nil {
				return preparedCheckout{}, err
			}
		} else if snap.Deleted || !snap.Active || snap.Status != catalog.StatusActive {
			return preparedCheckout{}, apperr.DeveloperOnly(apperr.KindFailedPrecondition, "the product is not purchasable").WithReason(apperr.ReasonProductNotPurchasable)
		}
		if it.ExpectedUnitPrice != snap.Price || it.ExpectedCurrency != snap.Currency {
			return preparedCheckout{}, apperr.DeveloperOnly(apperr.KindFailedPrecondition, "checkout item price or currency changed").WithReason(apperr.ReasonCheckoutPriceChanged)
		}
		if currency == "" {
			currency = snap.Currency
		} else if snap.Currency != currency {
			return preparedCheckout{}, apperr.ForUser(apperr.KindFailedPrecondition, text.OrderingCurrencyMismatch(l))
		}
		ps, ok := byStore[snap.StoreID]
		if !ok {
			ps = &preparedStore{storeID: snap.StoreID}
			byStore[snap.StoreID] = ps
		}
		lineTotal := snap.Price * int64(it.Quantity)
		ps.items = append(ps.items, it)
		ps.itemsSubtotal += lineTotal
		ps.quoteLines = append(ps.quoteLines, shipping.ShippingQuoteLine{
			ProductID:         snap.ProductID,
			ShippingProfileID: snap.ShippingProfileID,
			Quantity:          it.Quantity,
			Subtotal:          lineTotal,
		})
	}
	stores := make([]preparedStore, 0, len(byStore))
	for _, ps := range byStore {
		stores = append(stores, *ps)
	}
	slices.SortFunc(stores, func(a, b preparedStore) int { return a.storeID.Compare(b.storeID) })
	return preparedCheckout{
		currency: currency,
		stores:   stores,
		snaps:    snaps,
	}, nil
}

func (s *Service) quoteStore(ctx context.Context, ps preparedStore, dest postaladdr.Address) (shipping.ShippingQuote, error) {
	quote, err := s.d.Shipping.QuoteStoreShippingFee(ctx, ps.storeID, ps.quoteLines, dest)
	var e *apperr.Error
	if errors.As(err, &e) && (e.Reason == apperr.ReasonDestinationNotServed || e.Reason == apperr.ReasonShippingFeeNotConfigured) {
		_ = e.WithMetadata("storeId", ps.storeID.String())
	}
	return quote, err
}

func (s *Service) quoteAndMatch(ctx context.Context, currency string, ps preparedStore, dest postaladdr.Address, sel model.ConfirmStoreSelection) (shipping.ShippingQuote, shipping.ShippingOptionQuote, error) {
	quote, err := s.quoteStore(ctx, ps, dest)
	if err != nil {
		return shipping.ShippingQuote{}, shipping.ShippingOptionQuote{}, err
	}
	if quote.Currency != currency {
		return shipping.ShippingQuote{}, shipping.ShippingOptionQuote{}, apperr.DeveloperOnly(apperr.KindFailedPrecondition, "shipping quote currency changed").WithReason(apperr.ReasonCheckoutPriceChanged)
	}
	opt, err := pickOption(quote.Options, sel.ShippingOptionHandle, false)
	if err != nil {
		return shipping.ShippingQuote{}, shipping.ShippingOptionQuote{}, err
	}
	if opt.Fee != sel.ExpectedShippingFee || quote.Currency != sel.ExpectedShippingCurrency {
		return shipping.ShippingQuote{}, shipping.ShippingOptionQuote{}, apperr.DeveloperOnly(apperr.KindFailedPrecondition, "shipping fee changed").WithReason(apperr.ReasonCheckoutPriceChanged)
	}
	return quote, opt, nil
}

func (s *Service) mapStockError(ctx context.Context, l uitext.Locale, err error) error {
	switch {
	case errors.Is(err, catalog.ErrSkuNotFound):
		return apperr.ForUser(apperr.KindNotFound, text.OrderingSkuNotFound(l))
	case errors.Is(err, catalog.ErrProductNotPurchasable):
		return apperr.DeveloperOnly(apperr.KindFailedPrecondition, "the product is not purchasable").WithReason(apperr.ReasonProductNotPurchasable)
	}
	var ins *catalog.InsufficientStockError
	if errors.As(err, &ins) {
		snaps, snapErr := s.d.Catalog.CheckoutSnapshot(ctx, []ids.SkuID{ins.SkuID})
		if snapErr == nil {
			if snap, ok := snaps[ins.SkuID]; ok && snap.StockQty <= 0 {
				return apperr.DeveloperOnly(apperr.KindFailedPrecondition, "the sku is out of stock").WithReason(apperr.ReasonOutOfStock)
			} else if ok {
				return apperr.DeveloperOnly(apperr.KindFailedPrecondition, "the requested quantity exceeds the available stock").
					WithReason(apperr.ReasonInsufficientStock).
					WithMetadata("availableQuantity", strconv.Itoa(int(snap.StockQty)))
			}
		}
		return apperr.DeveloperOnly(apperr.KindFailedPrecondition, "the sku is out of stock").WithReason(apperr.ReasonOutOfStock)
	}
	return err
}

func checkPurchase(snap catalog.SkuSnapshot, quantity int32) error {
	p := snap.Purchase(quantity)
	switch p.Status {
	case catalog.PurchaseOK:
		return nil
	case catalog.PurchaseOutOfStock:
		return apperr.DeveloperOnly(apperr.KindFailedPrecondition, "the sku is out of stock").WithReason(apperr.ReasonOutOfStock)
	case catalog.PurchaseInsufficientStock:
		return apperr.DeveloperOnly(apperr.KindFailedPrecondition, "the requested quantity exceeds the available stock").
			WithReason(apperr.ReasonInsufficientStock).
			WithMetadata("availableQuantity", strconv.Itoa(int(p.Available)))
	case catalog.PurchaseNotPurchasable:
		return apperr.DeveloperOnly(apperr.KindFailedPrecondition, "the product is not purchasable").WithReason(apperr.ReasonProductNotPurchasable)
	default:
		return apperr.DeveloperOnly(apperr.KindFailedPrecondition, "the product is not purchasable").WithReason(apperr.ReasonProductNotPurchasable)
	}
}

func pickOption(options []shipping.ShippingOptionQuote, handle string, allowCheapest bool) (shipping.ShippingOptionQuote, error) {
	if len(options) == 0 {
		return shipping.ShippingOptionQuote{}, apperr.DeveloperOnly(apperr.KindFailedPrecondition, "no shipping options available").WithReason(apperr.ReasonCheckoutPriceChanged)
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
	return shipping.ShippingOptionQuote{}, apperr.DeveloperOnly(apperr.KindFailedPrecondition, "selected shipping option is no longer available").WithReason(apperr.ReasonCheckoutPriceChanged)
}

func transitRange(profiles []shipping.ShippingProfileQuote) (int32, int32) {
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

func validateItems(l uitext.Locale, items []model.CheckoutItemInput, maxItems int) ([]ids.SkuID, error) {
	if len(items) == 0 || len(items) > maxItems {
		return nil, apperr.ForUser(apperr.KindInvalidInput, text.OrderingItemsInvalid(l, text.OrderingItemsInvalidArgs{Max: maxItems})).On("items")
	}
	seen := make(map[ids.SkuID]bool, len(items))
	skuIDs := make([]ids.SkuID, len(items))
	for i, it := range items {
		prefix := apperr.IndexedField("items", i)
		if it.SkuID.IsZero() {
			return nil, apperr.ForUser(apperr.KindInvalidInput, text.OrderingSkuNotFound(l)).On(prefix + ".sku_id")
		}
		if seen[it.SkuID] {
			return nil, apperr.ForUser(apperr.KindInvalidInput, text.OrderingItemDuplicate(l)).On(prefix + ".sku_id")
		}
		seen[it.SkuID] = true
		if it.Quantity < 1 || it.Quantity > model.MaxItemQuantity {
			return nil, apperr.ForUser(apperr.KindInvalidInput, text.OrderingQuantityInvalid(l, text.OrderingQuantityInvalidArgs{Max: model.MaxItemQuantity})).On(prefix + ".quantity")
		}
		if it.ExpectedUnitPrice < 0 || it.ExpectedCurrency == "" {
			return nil, apperr.ForUser(apperr.KindInvalidInput, text.OrderingUnitPriceNegative(l)).On(prefix + ".expected_unit_price")
		}
		skuIDs[i] = it.SkuID
	}
	return skuIDs, nil
}

func validatePreviewSelections(l uitext.Locale, sels []model.PreviewStoreSelection) (map[ids.StoreID]string, error) {
	if len(sels) > model.MaxPreviewCheckoutRequestStoreSelections {
		return nil, apperr.ForUser(apperr.KindInvalidInput, text.OrderingStoreSelectionMismatch(l)).On("store_selections")
	}
	out := make(map[ids.StoreID]string, len(sels))
	for i, sel := range sels {
		prefix := apperr.IndexedField("store_selections", i)
		if sel.StoreID.IsZero() {
			return nil, apperr.ForUser(apperr.KindInvalidInput, text.OrderingStoreSelectionMismatch(l)).On(prefix + ".store_id")
		}
		if _, dup := out[sel.StoreID]; dup {
			return nil, apperr.ForUser(apperr.KindInvalidInput, text.OrderingStoreSelectionMismatch(l)).On(prefix + ".store_id")
		}
		if sel.ShippingOptionHandle != "" && !validShippingHandle(sel.ShippingOptionHandle) {
			return nil, apperr.ForUser(apperr.KindInvalidInput, text.OrderingShippingOptionHandleInvalid(l)).On(prefix + ".shipping_option_handle")
		}
		out[sel.StoreID] = sel.ShippingOptionHandle
	}
	return out, nil
}

func NormalizeRecipient(l uitext.Locale, r model.ShippingRecipient) (model.ShippingRecipient, error) {
	r.ReceiverName = trimtext.Trim(r.ReceiverName)
	if n := utf8.RuneCountInString(r.ReceiverName); n < 1 || n > model.MaxReceiverNameRunes {
		return model.ShippingRecipient{}, apperr.ForUser(apperr.KindInvalidInput, text.OrderingReceiverNameInvalid(l, text.OrderingReceiverNameInvalidArgs{Max: model.MaxReceiverNameRunes})).On("receiver_name")
	}
	r.ReceiverPhone = phone.NormalizeToLocal(r.ReceiverPhone)
	if !phone.Valid(r.ReceiverPhone) {
		return model.ShippingRecipient{}, apperr.ForUser(apperr.KindInvalidInput, text.OrderingReceiverPhoneInvalid(l)).On("receiver_phone")
	}
	dest, err := postaladdr.Normalize(r.Destination, postaladdr.ForShipping(), "destination")
	if err != nil {
		return model.ShippingRecipient{}, err
	}
	r.Destination = dest
	return r, nil
}

func normalizeAndValidateConfirm(l uitext.Locale, in model.ConfirmCheckoutInput) (model.ConfirmCheckoutInput, []ids.SkuID, map[ids.StoreID]model.ConfirmStoreSelection, error) {
	if in.Owner.BuyerID.IsZero() || in.Owner.AccountID.IsZero() {
		return model.ConfirmCheckoutInput{}, nil, nil, apperr.DeveloperOnly(apperr.KindInvalidInput, "buyer and account are required")
	}
	if n := utf8.RuneCountInString(in.IdempotencyKey); n < 1 || n > model.MaxIdempotencyKeyRunes || trimtext.Trim(in.IdempotencyKey) != in.IdempotencyKey {
		return model.ConfirmCheckoutInput{}, nil, nil, apperr.ForUser(apperr.KindInvalidInput, text.OrderingIdempotencyKeyInvalid(l)).On("idempotency_key")
	}
	skuIDs, err := validateItems(l, in.Items, model.MaxConfirmCheckoutRequestItems)
	if err != nil {
		return model.ConfirmCheckoutInput{}, nil, nil, err
	}
	recipient, err := NormalizeRecipient(l, model.ShippingRecipient{ReceiverName: in.ReceiverName, ReceiverPhone: in.ReceiverPhone, Destination: in.Destination})
	if err != nil {
		return model.ConfirmCheckoutInput{}, nil, nil, err
	}
	in.ReceiverName, in.ReceiverPhone, in.Destination = recipient.ReceiverName, recipient.ReceiverPhone, recipient.Destination
	if len(in.StoreSelections) == 0 || len(in.StoreSelections) > model.MaxConfirmCheckoutRequestStoreSelections {
		return model.ConfirmCheckoutInput{}, nil, nil, apperr.ForUser(apperr.KindInvalidInput, text.OrderingStoreSelectionMismatch(l)).On("store_selections")
	}
	selMap := make(map[ids.StoreID]model.ConfirmStoreSelection, len(in.StoreSelections))
	normSels := make([]model.ConfirmStoreSelection, len(in.StoreSelections))
	for i, sel := range in.StoreSelections {
		prefix := apperr.IndexedField("store_selections", i)
		if sel.StoreID.IsZero() {
			return model.ConfirmCheckoutInput{}, nil, nil, apperr.ForUser(apperr.KindInvalidInput, text.OrderingStoreSelectionMismatch(l)).On(prefix + ".store_id")
		}
		if _, dup := selMap[sel.StoreID]; dup {
			return model.ConfirmCheckoutInput{}, nil, nil, apperr.ForUser(apperr.KindInvalidInput, text.OrderingStoreSelectionMismatch(l)).On(prefix + ".store_id")
		}
		if !validShippingHandle(sel.ShippingOptionHandle) {
			return model.ConfirmCheckoutInput{}, nil, nil, apperr.ForUser(apperr.KindInvalidInput, text.OrderingShippingOptionHandleInvalid(l)).On(prefix + ".shipping_option_handle")
		}
		if sel.ExpectedShippingFee < 0 || sel.ExpectedShippingCurrency == "" {
			return model.ConfirmCheckoutInput{}, nil, nil, apperr.ForUser(apperr.KindInvalidInput, text.OrderingShippingFeeNegative(l)).On(prefix + ".expected_shipping_fee")
		}
		sel.BuyerNote = trimtext.Trim(sel.BuyerNote)
		if utf8.RuneCountInString(sel.BuyerNote) > model.MaxBuyerNoteRunes {
			return model.ConfirmCheckoutInput{}, nil, nil, apperr.ForUser(apperr.KindInvalidInput, text.OrderingBuyerNoteTooLong(l, text.OrderingBuyerNoteTooLongArgs{Max: model.MaxBuyerNoteRunes})).On(prefix + ".buyer_note")
		}
		normSels[i] = sel
		selMap[sel.StoreID] = sel
	}
	in.StoreSelections = normSels
	return in, skuIDs, selMap, nil
}

func validShippingHandle(handle string) bool {
	if handle == shipping.CombinedOptionHandle {
		return true
	}
	id, err := uuid.Parse(handle)
	return err == nil && id != uuid.Nil() && id.String() == handle
}

func hashConfirmRequest(in model.ConfirmCheckoutInput) []byte {
	h := idempotency.New()
	items := slices.Clone(in.Items)
	slices.SortFunc(items, func(a, b model.CheckoutItemInput) int { return a.SkuID.Compare(b.SkuID) })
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
	slices.SortFunc(sels, func(a, b model.ConfirmStoreSelection) int { return a.StoreID.Compare(b.StoreID) })
	h.Put(strconv.Itoa(len(sels)))
	for _, sel := range sels {
		h.Put(sel.StoreID.String(), sel.ShippingOptionHandle, strconv.FormatInt(sel.ExpectedShippingFee, 10), sel.ExpectedShippingCurrency, sel.BuyerNote)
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
		return apperr.DeveloperOnly(apperr.KindFailedPrecondition, "voucher cannot be applied to this checkout").WithReason(apperr.ReasonCheckoutVoucherUnavailable)
	}
	return err
}

func mapCouponReason(r coupon.Reason) error {
	if cr, ok := contractCouponReasons[r]; ok {
		if r == coupon.ReasonStoreNotFound {
			return apperr.DeveloperOnly(apperr.KindNotFound, "coupon store not found").WithReason(cr)
		}
		return apperr.DeveloperOnly(apperr.KindFailedPrecondition, "coupon cannot be used for this checkout").WithReason(cr)
	}
	return apperr.DeveloperOnly(apperr.KindFailedPrecondition, "voucher cannot be applied to this checkout").WithReason(apperr.ReasonCheckoutVoucherUnavailable)
}

func initialState(cal *bizcalendar.Calendar, now time.Time, payable int64, handlingDays int32) (model.Status, *time.Time, *time.Time, error) {
	if payable != 0 {
		return model.StatusPendingPayment, nil, nil, nil
	}
	due, ok := model.BusinessDayEnd(cal, now, int(handlingDays))
	if !ok {
		return "", nil, nil, apperr.DeveloperOnly(apperr.KindFailedPrecondition, "calendar does not cover handling days").WithReason(apperr.ReasonCheckoutCalendarNotCovered)
	}
	return model.StatusPaid, &now, &due, nil
}

func calendarCovers(cal *bizcalendar.Calendar, from time.Time, handlingDays, transitDaysMax int) bool {
	return model.CompletionCovered(cal, from, handlingDays, transitDaysMax)
}

func lineTwo(lines []string) *string {
	if len(lines) < 2 {
		return nil
	}
	return &lines[1]
}
