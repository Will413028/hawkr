package voucher

import (
	"context"
	"errors"
	"time"
	"unicode/utf8"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Will413028/hawkr/backend/internal/modules/coupon/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/coupon/internal/qualify"
	"github.com/Will413028/hawkr/backend/internal/modules/coupon/internal/rows"
	"github.com/Will413028/hawkr/backend/internal/modules/coupon/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
)

type Buyers interface {
	Existing(ctx context.Context, ids []int64) ([]int64, error)
}

func (s *Service) buyerExists(ctx context.Context, buyerID int64) (bool, error) {
	got, err := s.d.Buyers.Existing(ctx, []int64{buyerID})
	if err != nil {
		return false, err
	}
	for _, id := range got {
		if id == buyerID {
			return true, nil
		}
	}
	return false, nil
}

func (s *Service) requireBuyer(ctx context.Context, buyerID int64) error {
	ok, err := s.buyerExists(ctx, buyerID)
	if err != nil {
		return err
	}
	if !ok {
		return model.Invalid(ctx, "BuyerID", model.InvalidBuyerIDInvalid)
	}
	return nil
}

type Deps struct {
	DB         *db.DB
	Qualify    *qualify.Service
	StoreFacts qualify.StoreFacts
	Buyers     Buyers
	NewID      func() uuid.UUID
	Now        func() time.Time
}

type Service struct{ d Deps }

func New(d Deps) *Service { return &Service{d: d} }

func (s *Service) q(ctx context.Context) *store.Queries { return store.New(s.d.DB.Conn(ctx)) }

func (s *Service) campaignForStoreFactGate(ctx context.Context, campaignID uuid.UUID) (model.Campaign, error) {
	crow, err := s.q(ctx).GetCampaign(ctx, campaignID)
	if errors.Is(err, pgx.ErrNoRows) {
		return model.Campaign{}, model.NotFound(ctx, model.ReasonCampaignNotFound)
	}
	if err != nil {
		return model.Campaign{}, err
	}
	return rows.Campaign(crow), nil
}

func uid(id uuid.UUID) pgtype.UUID { return pgtype.UUID{Bytes: id, Valid: true} }

func (s *Service) logOp(ctx context.Context, q *store.Queries, p store.InsertLogParams) error {
	p.Now = s.d.Now()
	return q.InsertLog(ctx, p)
}

func isOrderNoConflict(err error) bool {
	var pg *pgconn.PgError
	return errors.As(err, &pg) && pg.Code == "23505" && pg.ConstraintName == "vouchers_order_no_key"
}

func validOrderNo(ctx context.Context, orderNo string) error {
	if n := utf8.RuneCountInString(orderNo); n < 1 || n > model.MaxOrderNoLen {
		return model.Invalid(ctx, "OrderNo", model.InvalidOrderNoInvalid)
	}
	return nil
}

type ClaimResult struct {
	Voucher model.Voucher
	Created bool
}

func (s *Service) Claim(ctx context.Context, campaignID uuid.UUID, buyerID int64) (ClaimResult, error) {
	if buyerID <= 0 {
		return ClaimResult{}, model.Invalid(ctx, "BuyerID", model.InvalidBuyerIDInvalid)
	}
	cardCampaign, err := s.campaignForStoreFactGate(ctx, campaignID)
	if err != nil {
		return ClaimResult{}, err
	}
	qualifier := s.d.Qualify.PerRequest()
	if cardCampaign.StoreID != nil {
		if _, err := qualify.RequireCampaignStore(ctx, qualifier, *cardCampaign.StoreID, false); err != nil {
			return ClaimResult{}, err
		}
	}
	res := ClaimResult{}
	err = s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := s.q(ctx)
		crow, err := q.GetCampaignForUpdate(ctx, campaignID)
		if errors.Is(err, pgx.ErrNoRows) {
			return model.NotFound(ctx, model.ReasonCampaignNotFound)
		}
		if err != nil {
			return err
		}
		c := rows.Campaign(crow)
		held, err := q.GetVoucherByCampaignBuyer(ctx, store.GetVoucherByCampaignBuyerParams{CampaignID: campaignID, BuyerID: buyerID})
		if err == nil {
			if model.VoucherStatus(held.Status) == model.VoucherVoided {
				return model.Precondition(ctx, model.ReasonVoucherUnavailable)
			}
			res.Voucher = rows.Voucher(held)
			return nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		now := s.d.Now()
		if err := s.requireBuyer(ctx, buyerID); err != nil {
			return err
		}
		if err := qualifier.Check(ctx, c, buyerID, now); err != nil {
			return err
		}
		v, err := s.create(ctx, q, c.ID, buyerID, model.OriginClaim, nil, nil, now)
		if err != nil {
			return err
		}
		if err := s.logOp(ctx, q, store.InsertLogParams{CampaignID: c.ID, VoucherID: uid(v.ID), BuyerID: &buyerID, Action: "CLAIM"}); err != nil {
			return err
		}
		res.Voucher, res.Created = v, true
		return nil
	})
	return res, err
}

func (s *Service) create(ctx context.Context, q *store.Queries, campaignID uuid.UUID, buyerID int64, origin model.Origin, srcType, srcID *string, now time.Time) (model.Voucher, error) {
	n, err := q.IncrementIssued(ctx, store.IncrementIssuedParams{ID: campaignID, Count: 1, Now: now})
	if err != nil {
		return model.Voucher{}, err
	}
	if n != 1 {
		return model.Voucher{}, model.Precondition(ctx, model.ReasonIssueLimitReached)
	}
	id := s.d.NewID()
	n, err = q.InsertVoucher(ctx, store.InsertVoucherParams{
		ID: id, CampaignID: campaignID, BuyerID: buyerID, Origin: string(origin), SourceType: srcType, SourceID: srcID, Now: now})
	if err != nil {
		return model.Voucher{}, err
	}
	if n != 1 {
		return model.Voucher{}, errors.New("coupon：建立券沒有寫入任何列（呼叫方應已鎖住活動列並確認買家沒有這個活動的券）")
	}
	row, err := q.GetVoucher(ctx, id)
	if err != nil {
		return model.Voucher{}, err
	}
	return rows.Voucher(row), nil
}

type IssueInput struct {
	CampaignID uuid.UUID
	BuyerIDs   []int64
	AdminID    int64
}

type IssueResult struct {
	Issued      int
	AlreadyHeld int
}

func (s *Service) Issue(ctx context.Context, in IssueInput) (IssueResult, error) {
	if in.AdminID <= 0 {
		return IssueResult{}, model.Invalid(ctx, "AdminID", model.InvalidAdminIDInvalid)
	}
	if len(in.BuyerIDs) > model.MaxIssueRequestBuyers {
		return IssueResult{}, model.Invalid(ctx, "BuyerIDs", model.InvalidBuyerCountInvalid)
	}
	buyers, err := model.PositiveUnique(ctx, "BuyerIDs", in.BuyerIDs)
	if err != nil {
		return IssueResult{}, err
	}
	if len(buyers) == 0 || len(buyers) > model.MaxIssueBatch {
		return IssueResult{}, model.Invalid(ctx, "BuyerIDs", model.InvalidBuyerCountInvalid)
	}
	cardCampaign, err := s.campaignForStoreFactGate(ctx, in.CampaignID)
	if err != nil {
		return IssueResult{}, err
	}
	if cardCampaign.IssuerStoreID != nil || cardCampaign.TargetType == model.TargetCompensation {
		return IssueResult{}, model.NotFound(ctx, model.ReasonCampaignNotFound)
	}
	if cardCampaign.TargetType != model.TargetDesignated {
		return IssueResult{}, model.Precondition(ctx, model.ReasonNotDesignated)
	}
	res := IssueResult{}
	err = s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := s.q(ctx)
		crow, err := q.GetCampaignForUpdate(ctx, in.CampaignID)
		if errors.Is(err, pgx.ErrNoRows) {
			return model.NotFound(ctx, model.ReasonCampaignNotFound)
		}
		if err != nil {
			return err
		}
		c := rows.Campaign(crow)
		now := s.d.Now()
		if c.Status != model.StatusActive {
			return model.Precondition(ctx, model.ReasonCampaignNotActive)
		}
		if c.Expired(now) {
			return model.Precondition(ctx, model.ReasonOutsideWindow)
		}
		existing, err := s.d.Buyers.Existing(ctx, buyers)
		if err != nil {
			return err
		}
		if len(existing) != len(buyers) {
			return model.Invalid(ctx, "BuyerIDs", model.InvalidBuyerIDInvalid)
		}
		held, err := q.ListHeldBuyers(ctx, store.ListHeldBuyersParams{CampaignID: c.ID, BuyerIds: buyers})
		if err != nil {
			return err
		}
		isHeld := make(map[int64]struct{}, len(held))
		for _, b := range held {
			isHeld[b] = struct{}{}
		}
		fresh := make([]int64, 0, len(buyers))
		for _, b := range buyers {
			if _, ok := isHeld[b]; !ok {
				fresh = append(fresh, b)
			}
		}
		res.Issued, res.AlreadyHeld = len(fresh), len(held)
		if _, err := q.InsertTargetAccounts(ctx, store.InsertTargetAccountsParams{CampaignID: c.ID, BuyerIds: buyers, Now: now}); err != nil {
			return err
		}
		if len(fresh) == 0 {
			return nil
		}
		n, err := q.IncrementIssued(ctx, store.IncrementIssuedParams{ID: c.ID, Count: int32(len(fresh)), Now: now}) //nolint:gosec // len(fresh) <= MaxIssueBatch
		if err != nil {
			return err
		}
		if n != 1 {
			return model.Precondition(ctx, model.ReasonIssueLimitReached)
		}
		for _, b := range fresh {
			id := s.d.NewID()
			if n, err := q.InsertVoucher(ctx, store.InsertVoucherParams{ID: id, CampaignID: c.ID, BuyerID: b, Origin: string(model.OriginGrant), Now: now}); err != nil {
				return err
			} else if n != 1 {
				return errors.New("coupon：指定發放沒有寫入券（呼叫方應已鎖住活動列並濾掉已持有的買家）")
			}
			buyer := b
			admin := in.AdminID
			if err := s.logOp(ctx, q, store.InsertLogParams{CampaignID: c.ID, VoucherID: uid(id), BuyerID: &buyer, Action: "ISSUE", OperatorAdminID: &admin}); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return IssueResult{}, err
	}
	return res, nil
}

type CompensationInput struct {
	SourceType model.SourceType
	SourceID   string
	BuyerID    int64

	StoreID int64
	Amount  int64

	MinOrderAmount int64
	EndAt          time.Time
	Title          string
	Issuer         model.Issuer
}

type CompensationResult struct {
	Voucher  model.Voucher
	Campaign model.Campaign
	Created  bool
}

func (s *Service) IssueCompensation(ctx context.Context, in CompensationInput) (CompensationResult, error) {
	sourceID := in.SourceID
	if !in.SourceType.Valid() || utf8.RuneCountInString(sourceID) < 1 || utf8.RuneCountInString(sourceID) > model.MaxSourceIDLen {
		return CompensationResult{}, model.Invalid(ctx, "SourceID", model.InvalidSourceInvalid)
	}
	if in.BuyerID <= 0 || in.StoreID <= 0 || !in.Issuer.Valid() || (in.Issuer.StoreID > 0 && in.Issuer.StoreID != in.StoreID) {
		return CompensationResult{}, model.Invalid(ctx, "StoreID", model.InvalidBuyerStoreIssuerInvalid)
	}
	if in.Amount <= 0 || in.Amount > model.MaxOrderAmount/5 || in.MinOrderAmount < 0 || in.MinOrderAmount > model.MaxOrderAmount {
		return CompensationResult{}, model.Invalid(ctx, "Amount", model.InvalidAmountInvalid)
	}
	if in.MinOrderAmount > 0 && (in.MinOrderAmount < in.Amount*5 || in.MinOrderAmount-in.Amount < 100) {
		return CompensationResult{}, model.Invalid(ctx, "MinOrderAmount", model.InvalidCompensationRuleInvalid)
	}
	if in.Issuer.StoreID > 0 && in.MinOrderAmount == 0 {
		return CompensationResult{}, model.Invalid(ctx, "MinOrderAmount", model.InvalidSellerCompensationNeedsThreshold)
	}
	now := s.d.Now()
	spec := model.CampaignSpec{Title: in.Title, DiscountType: model.DiscountCash, DiscountAmount: in.Amount, ThresholdAmount: in.MinOrderAmount, StartAt: now, EndAt: in.EndAt}
	title, err := spec.Validate(ctx)
	if err != nil {
		return CompensationResult{}, err
	}
	if !in.EndAt.After(now) {
		return CompensationResult{}, model.Invalid(ctx, "EndAt", model.InvalidEndInPast)
	}
	fact, err := qualify.RequireCampaignStore(ctx, s.d.StoreFacts, in.StoreID, false)
	if err != nil {
		return CompensationResult{}, err
	}

	var res CompensationResult
	err = s.d.DB.InTx(ctx, func(ctx context.Context) error {
		if err := s.requireBuyer(ctx, in.BuyerID); err != nil {
			return err
		}
		q := s.q(ctx)
		srcType := string(in.SourceType)
		campaignID := s.d.NewID()
		one := int32(1)
		p := store.InsertCampaignParams{
			ID: campaignID, Title: title, DiscountType: string(model.DiscountCash), DiscountAmount: &in.Amount, ThresholdAmount: in.MinOrderAmount, Currency: fact.Currency,
			TargetType: string(model.TargetCompensation), StoreID: &in.StoreID, StartAt: now, EndAt: in.EndAt, TotalLimit: &one,
			Status: string(model.StatusActive), SourceType: &srcType, SourceID: &sourceID, Now: now,
		}
		if in.Issuer.StoreID > 0 {
			p.IssuerType, p.IssuerStoreID = "SELLER", &in.Issuer.StoreID
		} else {
			p.IssuerType, p.IssuerAdminID = "ADMIN", &in.Issuer.AdminID
		}
		n, err := q.InsertCampaign(ctx, p)
		if err != nil {
			return err
		}
		if n == 0 {
			return s.existingCompensation(ctx, q, in, &res)
		}
		if _, err := q.InsertTargetAccounts(ctx, store.InsertTargetAccountsParams{CampaignID: campaignID, BuyerIds: []int64{in.BuyerID}, Now: now}); err != nil {
			return err
		}
		v, err := s.create(ctx, q, campaignID, in.BuyerID, model.OriginCompensation, &srcType, &sourceID, now)
		if err != nil {
			return err
		}
		crow, err := q.GetCampaign(ctx, campaignID)
		if err != nil {
			return err
		}
		buyer := in.BuyerID
		log := store.InsertLogParams{CampaignID: campaignID, VoucherID: uid(v.ID), BuyerID: &buyer, Action: "ISSUE"}
		if in.Issuer.AdminID > 0 {
			log.OperatorAdminID = &in.Issuer.AdminID
		}
		if err := s.logOp(ctx, q, log); err != nil {
			return err
		}
		res = CompensationResult{Voucher: v, Campaign: rows.Campaign(crow), Created: true}
		return nil
	})
	return res, err
}

func (s *Service) existingCompensation(ctx context.Context, q *store.Queries, in CompensationInput, res *CompensationResult) error {
	srcType, srcID := string(in.SourceType), in.SourceID
	vrow, err := q.GetVoucherBySource(ctx, store.GetVoucherBySourceParams{SourceType: &srcType, SourceID: &srcID})
	if err != nil {
		return err
	}
	if vrow.BuyerID != in.BuyerID {
		return model.Invalid(ctx, "SourceID", model.InvalidSourceOtherBuyer)
	}
	crow, err := q.GetCampaign(ctx, vrow.CampaignID)
	if err != nil {
		return err
	}
	*res = CompensationResult{Voucher: rows.Voucher(vrow), Campaign: rows.Campaign(crow)}
	return nil
}

type LockInput struct {
	VoucherID     uuid.UUID
	BuyerID       int64
	OrderNo       string
	StoreID       int64
	OrderCurrency string
	OrderAmount   int64
}

type LockResult struct {
	Voucher  model.Voucher
	Discount int64
	Replayed bool
}

func heldBy(v store.CouponCouponVoucher, orderNo string) bool {
	st := model.VoucherStatus(v.Status)
	return (st == model.VoucherLocked || st == model.VoucherRedeemed) && v.OrderNo != nil && *v.OrderNo == orderNo
}

func (s *Service) Quote(ctx context.Context, in LockInput) (LockResult, error) {
	if in.OrderNo != "" {
		if err := validOrderNo(ctx, in.OrderNo); err != nil {
			return LockResult{}, err
		}
	}
	var res LockResult
	err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := s.q(ctx)
		vrow, c, err := s.load(ctx, q, in)
		if err != nil {
			return err
		}
		if !heldBy(vrow, in.OrderNo) {
			if err := availability(ctx, vrow); err != nil {
				return err
			}
			if err := s.d.Qualify.Check(ctx, c, in.BuyerID, s.d.Now()); err != nil {
				return err
			}
		}
		discount, err := qualify.Fit(ctx, c, in.StoreID, in.OrderCurrency, in.OrderAmount)
		if err != nil {
			return err
		}
		if !heldBy(vrow, in.OrderNo) {
			if err := qualify.RequireDiscount(ctx, discount); err != nil {
				return err
			}
		}
		res = LockResult{Voucher: rows.Voucher(vrow), Discount: discount, Replayed: heldBy(vrow, in.OrderNo)}
		return nil
	})
	return res, err
}

func availability(ctx context.Context, v store.CouponCouponVoucher) error {
	if st := model.VoucherStatus(v.Status); st == model.VoucherAvailable {
		return nil
	} else if st == model.VoucherLocked {
		return model.Precondition(ctx, model.ReasonVoucherLockedByOtherOrder)
	}
	return model.Precondition(ctx, model.ReasonVoucherUnavailable)
}

func (s *Service) load(ctx context.Context, q *store.Queries, in LockInput) (store.CouponCouponVoucher, model.Campaign, error) {
	if in.BuyerID <= 0 {
		return store.CouponCouponVoucher{}, model.Campaign{}, model.Invalid(ctx, "BuyerID", model.InvalidBuyerIDInvalid)
	}
	vrow, err := q.GetVoucher(ctx, in.VoucherID)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && vrow.BuyerID != in.BuyerID) {
		return store.CouponCouponVoucher{}, model.Campaign{}, model.NotFound(ctx, model.ReasonVoucherNotFound)
	}
	if err != nil {
		return store.CouponCouponVoucher{}, model.Campaign{}, err
	}
	crow, err := q.GetCampaignForShare(ctx, vrow.CampaignID)
	if err != nil {
		return store.CouponCouponVoucher{}, model.Campaign{}, err
	}
	return vrow, rows.Campaign(crow), nil
}

func (s *Service) Lock(ctx context.Context, in LockInput) (LockResult, error) {
	if err := validOrderNo(ctx, in.OrderNo); err != nil {
		return LockResult{}, err
	}
	var res LockResult
	err := s.d.DB.InTx(ctx, func(ctx context.Context) (err error) {
		res, err = s.lock(ctx, in)
		return err
	})
	return res, err
}

func (s *Service) lock(ctx context.Context, in LockInput) (LockResult, error) {
	q := s.q(ctx)
	vrow, c, err := s.load(ctx, q, in)
	if err != nil {
		return LockResult{}, err
	}
	if heldBy(vrow, in.OrderNo) {
		discount, err := qualify.Fit(ctx, c, in.StoreID, in.OrderCurrency, in.OrderAmount)
		if err != nil {
			return LockResult{}, err
		}
		return LockResult{Voucher: rows.Voucher(vrow), Discount: discount, Replayed: true}, nil
	}
	now := s.d.Now()
	if err := s.d.Qualify.Check(ctx, c, in.BuyerID, now); err != nil {
		return LockResult{}, err
	}
	discount, err := qualify.Fit(ctx, c, in.StoreID, in.OrderCurrency, in.OrderAmount)
	if err != nil {
		return LockResult{}, err
	}
	if err := qualify.RequireDiscount(ctx, discount); err != nil {
		return LockResult{}, err
	}
	if other, err := q.GetVoucherByOrderNo(ctx, &in.OrderNo); err == nil && other.ID != vrow.ID {
		return LockResult{}, model.Precondition(ctx, model.ReasonOrderHoldsAnotherVoucher)
	} else if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return LockResult{}, err
	}
	locked, err := s.lockVoucher(ctx, store.LockVoucherParams{ID: vrow.ID, BuyerID: in.BuyerID, OrderNo: &in.OrderNo, Now: rows.TimePtr(now)})
	if errors.Is(err, pgx.ErrNoRows) {
		return s.lostLock(ctx, q, vrow.ID, in, discount)
	}
	if isOrderNoConflict(err) {
		return LockResult{}, model.Precondition(ctx, model.ReasonOrderHoldsAnotherVoucher)
	}
	if err != nil {
		return LockResult{}, err
	}
	if err := s.logOp(ctx, q, store.InsertLogParams{CampaignID: locked.CampaignID, VoucherID: uid(locked.ID), BuyerID: &in.BuyerID, Action: "LOCK", OrderNo: &in.OrderNo}); err != nil {
		return LockResult{}, err
	}
	fresh, err := q.GetVoucher(ctx, locked.ID)
	if err != nil {
		return LockResult{}, err
	}
	return LockResult{Voucher: rows.Voucher(fresh), Discount: discount}, nil
}

func (s *Service) lockVoucher(ctx context.Context, p store.LockVoucherParams) (store.LockVoucherRow, error) {
	tx, ok := db.TxFrom(ctx)
	if !ok {
		return store.New(s.d.DB.Conn(ctx)).LockVoucher(ctx, p)
	}
	sp, err := tx.Begin(ctx)
	if err != nil {
		return store.LockVoucherRow{}, err
	}
	v, err := store.New(sp).LockVoucher(ctx, p)
	if err != nil {
		if rbErr := sp.Rollback(context.WithoutCancel(ctx)); rbErr != nil {
			return store.LockVoucherRow{}, errors.Join(err, rbErr)
		}
		return store.LockVoucherRow{}, err
	}
	if err := sp.Commit(ctx); err != nil {
		return store.LockVoucherRow{}, err
	}
	return v, nil
}

func (s *Service) lostLock(ctx context.Context, q *store.Queries, id uuid.UUID, in LockInput, discount int64) (LockResult, error) {
	cur, err := q.GetVoucher(ctx, id)
	if err != nil {
		return LockResult{}, err
	}
	if heldBy(cur, in.OrderNo) {
		return LockResult{Voucher: rows.Voucher(cur), Discount: discount, Replayed: true}, nil
	}
	if err := availability(ctx, cur); err != nil {
		return LockResult{}, err
	}
	return LockResult{}, errors.New("coupon：券仍是 AVAILABLE 但條件式鎖定沒有更新任何列")
}

type RedeemResult struct {
	VoucherID uuid.UUID
	Replayed  bool
}

func (s *Service) Redeem(ctx context.Context, orderNo string) (RedeemResult, error) {
	if err := validOrderNo(ctx, orderNo); err != nil {
		return RedeemResult{}, err
	}
	var res RedeemResult
	err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := s.q(ctx)
		now := s.d.Now()
		row, err := q.RedeemVoucher(ctx, store.RedeemVoucherParams{OrderNo: &orderNo, Now: rows.TimePtr(now)})
		if errors.Is(err, pgx.ErrNoRows) {
			cur, err := q.GetVoucherByOrderNo(ctx, &orderNo)
			if errors.Is(err, pgx.ErrNoRows) {
				return model.NotFound(ctx, model.ReasonNoVoucherForOrder)
			}
			if err != nil {
				return err
			}
			if model.VoucherStatus(cur.Status) != model.VoucherRedeemed {
				return errors.New("coupon：持有訂單的券不是 LOCKED 也不是 REDEEMED")
			}
			res = RedeemResult{VoucherID: cur.ID, Replayed: true}
			return nil
		}
		if err != nil {
			return err
		}
		res = RedeemResult{VoucherID: row.ID}
		buyer := row.BuyerID
		return s.logOp(ctx, q, store.InsertLogParams{CampaignID: row.CampaignID, VoucherID: uid(row.ID), BuyerID: &buyer, Action: "REDEEM", OrderNo: &orderNo})
	})
	return res, err
}

type ReleaseResult struct {
	Released bool
	Voided   bool
}

func (s *Service) Release(ctx context.Context, orderNo string) (ReleaseResult, error) {
	if err := validOrderNo(ctx, orderNo); err != nil {
		return ReleaseResult{}, err
	}
	var res ReleaseResult
	err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := s.q(ctx)
		cur, err := q.GetVoucherByOrderNo(ctx, &orderNo)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		crow, err := q.GetCampaignForShare(ctx, cur.CampaignID)
		if err != nil {
			return err
		}
		now := s.d.Now()
		p := store.ReleaseVoucherParams{ID: cur.ID, OrderNo: &orderNo, ToStatus: string(model.VoucherAvailable), Now: now}
		exists, err := s.buyerExists(ctx, cur.BuyerID)
		if err != nil {
			return err
		}
		if !exists || model.CampaignStatus(crow.Status) == model.StatusEnded {
			p.ToStatus, p.VoidedAt = string(model.VoucherVoided), rows.TimePtr(now)
		}
		row, err := q.ReleaseVoucher(ctx, p)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		res = ReleaseResult{Released: true, Voided: p.ToStatus == string(model.VoucherVoided)}
		buyer := row.BuyerID
		return s.logOp(ctx, q, store.InsertLogParams{CampaignID: row.CampaignID, VoucherID: uid(row.ID), BuyerID: &buyer, Action: "RELEASE", OrderNo: &orderNo})
	})
	return res, err
}

func (s *Service) ForCampaign(ctx context.Context, buyerID int64, campaignID uuid.UUID) (model.Voucher, error) {
	if buyerID <= 0 {
		return model.Voucher{}, model.Invalid(ctx, "BuyerID", model.InvalidBuyerIDInvalid)
	}
	row, err := s.q(ctx).GetVoucherByCampaignBuyer(ctx, store.GetVoucherByCampaignBuyerParams{CampaignID: campaignID, BuyerID: buyerID})
	if errors.Is(err, pgx.ErrNoRows) {
		return model.Voucher{}, model.NotFound(ctx, model.ReasonVoucherNotFound)
	}
	if err != nil {
		return model.Voucher{}, err
	}
	return rows.Voucher(row), nil
}

type VoidInput struct {
	VoucherID uuid.UUID
	AdminID   int64
	Reason    string
}

func (s *Service) Void(ctx context.Context, in VoidInput) error {
	if in.AdminID <= 0 {
		return model.Invalid(ctx, "AdminID", model.InvalidAdminIDInvalid)
	}
	reason, err := model.NormalizeReason(ctx, in.Reason)
	if err != nil {
		return err
	}
	return s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := s.q(ctx)
		now := s.d.Now()
		row, err := q.VoidVoucher(ctx, store.VoidVoucherParams{ID: in.VoucherID, Now: rows.TimePtr(now)})
		if errors.Is(err, pgx.ErrNoRows) {
			if _, err := q.GetVoucher(ctx, in.VoucherID); errors.Is(err, pgx.ErrNoRows) {
				return model.NotFound(ctx, model.ReasonVoucherNotFound)
			} else if err != nil {
				return err
			}
			return model.Precondition(ctx, model.ReasonInvalidStatus)
		}
		if err != nil {
			return err
		}
		buyer, admin := row.BuyerID, in.AdminID
		log := store.InsertLogParams{CampaignID: row.CampaignID, VoucherID: uid(row.ID), BuyerID: &buyer, Action: "VOID", OperatorAdminID: &admin}
		if reason != "" {
			log.Reason = &reason
		}
		return s.logOp(ctx, q, log)
	})
}
